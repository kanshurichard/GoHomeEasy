package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type webInfo struct {
	URL         string `json:"url,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Note        string `json:"note,omitempty"`
}

func privateLAN(p netip.Prefix) bool {
	if !p.IsValid() || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() > 30 {
		return false
	}
	switch p.Addr().As4()[0] {
	case 10:
		return p.Bits() >= 8
	case 172:
		return p.Bits() >= 12
	case 192:
		return p.Bits() >= 16
	}
	return false
}

func lanNetworks() map[string]netip.Prefix {
	result := map[string]netip.Prefix{}
	interfaces, _ := net.Interfaces()
	for _, device := range interfaces {
		if device.Flags&net.FlagUp == 0 || device.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		name := strings.ToLower(device.Name)
		if strings.Contains(name, "wan") || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "tailscale") {
			continue
		}
		addrs, _ := device.Addrs()
		for _, a := range addrs {
			p, e := netip.ParsePrefix(a.String())
			if e == nil && privateLAN(p) {
				result[device.Name+"@"+p.Addr().String()] = p
			}
		}
	}
	return result
}

func pickLAN(networks map[string]netip.Prefix, choice, ssh string) netip.Prefix {
	parts := strings.Fields(ssh)
	var lan, only netip.Prefix
	for name, p := range networks {
		if !privateLAN(p) {
			continue
		}
		if choice == p.Addr().String() {
			return p
		}
		if choice != "auto" {
			continue
		}
		if len(parts) == 4 && parts[2] == p.Addr().String() {
			peer, _ := netip.ParseAddr(parts[0])
			if peer.IsPrivate() && p.Contains(peer) {
				return p
			}
		}
		if strings.HasPrefix(name, "br-lan@") {
			lan = p
		}
		only = p
	}
	if lan.IsValid() {
		return lan
	}
	// Never infer a WAN address from the default route. On a single-NIC
	// Linux host, a local interactive installation may use its sole private LAN.
	if choice == "auto" && len(parts) == 0 && len(networks) == 1 {
		return only
	}
	return netip.Prefix{}
}

func configureWeb(config, choice string) error {
	target := config + ".lan"
	if choice == "setup" {
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			return err
		}
		choice = "auto"
	}
	if choice != "off" {
		p := pickLAN(lanNetworks(), choice, os.Getenv("SSH_CONNECTION"))
		if !p.IsValid() {
			return errors.New("无法确认家庭局域网地址，保留本机管理。请从家庭网络连接路由器")
		}
		choice = p.Addr().String()
	}
	if err := writePrivate(target, []byte(choice)); err != nil {
		return err
	}
	// The low-privilege daemon must be able to read this non-secret IP set by the installer.
	if err := os.Chmod(target, 0644); err != nil {
		return err
	}
	fmt.Println("局域网管理设置", choice, "· 服务下次启动生效")
	return nil
}

func writePrivate(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".web-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}

func webCertificate(path string, ip netip.Addr) (tls.Certificate, string, error) {
	var pair tls.Certificate
	var e error
	if data, err := os.ReadFile(path); err == nil {
		pair, e = tls.X509KeyPair(data, data)
		if e == nil {
			if cert, err := x509.ParseCertificate(pair.Certificate[0]); err == nil && cert.VerifyHostname(ip.String()) == nil && time.Until(cert.NotAfter) > 24*time.Hour {
				return pair, fmt.Sprintf("%X", sha256.Sum256(pair.Certificate[0])), nil
			}
		}
	} else if !os.IsNotExist(err) {
		return pair, "", err
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return pair, "", e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return pair, "", e
	}
	now := time.Now()
	cert := &x509.Certificate{SerialNumber: serial, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(365 * 24 * time.Hour), IPAddresses: []net.IP{ip.AsSlice()}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		return pair, "", e
	}
	priv, e := x509.MarshalECPrivateKey(key)
	if e != nil {
		return pair, "", e
	}
	data := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: priv})...)
	if e = writePrivate(path, data); e != nil {
		return pair, "", e
	}
	pair, e = tls.X509KeyPair(data, data)
	return pair, fmt.Sprintf("%X", sha256.Sum256(der)), e
}

func (c Config) adminAddr() string {
	if c.AdminPort == 0 {
		return adminAddr
	}
	return fmt.Sprintf("127.0.0.1:%d", c.AdminPort)
}
func (c Config) publicAddr() string {
	if c.SubPort == 0 {
		return publicAddr
	}
	return fmt.Sprintf("127.0.0.1:%d", c.SubPort)
}

// Reserve the actual sockets. Never probe then close and hope the port stays free.
func reserve(c Config, admin bool, lan netip.Prefix) (net.Listener, net.Listener, Port, error) {
	preferred, base := c.SubPort, 8787
	if admin {
		preferred, base = c.AdminPort, 8788
	}
	if preferred == 0 {
		preferred = Port(base)
	}
	for i := -1; i < 20; i++ {
		port := preferred
		if i >= 0 {
			port = Port(base + 10000 + i*2)
		}
		candidate := c
		if admin {
			candidate.AdminPort = port
		} else {
			candidate.SubPort = port
		}
		if candidate.validate() != nil {
			continue
		}
		l, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if e != nil {
			continue
		}
		var other net.Listener
		if lan.IsValid() {
			other, e = net.Listen("tcp4", fmt.Sprintf("%s:%d", lan.Addr(), port))
			if e != nil {
				l.Close()
				continue
			}
		}
		return l, other, port, nil
	}
	return nil, nil, 0, fmt.Errorf("端口 %d 和备用端口均不可用", base)
}

func (a *App) serveLAN(ctx context.Context, l net.Listener, p netip.Prefix) *http.Server {
	cert, fp, err := webCertificate(a.path+".https.pem", p.Addr())
	if err != nil {
		l.Close()
		a.web.Note = "无法生成 HTTPS 证书，局域网管理未启用"
		return nil
	}
	addr := l.Addr().String()
	a.web = webInfo{URL: "https://" + addr, Fingerprint: fp}
	s := server(a.adminHandler(addr, p))
	s.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	go func() {
		if err := s.ServeTLS(l, "", ""); err != nil && ctx.Err() == nil && !errors.Is(err, http.ErrServerClosed) {
			a.Lock()
			a.web = webInfo{Note: "局域网 HTTPS 服务已停止"}
			a.Unlock()
		}
	}()
	return s
}

func allowedAdmin(r *http.Request, addr string, p netip.Prefix) bool {
	scheme := "http"
	if p.IsValid() {
		scheme = "https"
		remote, err := netip.ParseAddrPort(r.RemoteAddr)
		if !privateLAN(p) || err != nil || !p.Contains(remote.Addr()) || !remote.Addr().IsPrivate() || r.TLS == nil || r.Host != addr {
			return false
		}
		if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" {
			return false
		}
	} else if r.Host != addr && r.Host != "localhost"+strings.TrimPrefix(addr, "127.0.0.1") {
		return false
	}
	origin := r.Header.Get("Origin")
	return origin == "" || origin == scheme+"://"+r.Host
}
