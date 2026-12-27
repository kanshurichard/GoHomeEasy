package main

import (
	"context"
	"crypto/tls"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func TestLANRestrictions(t *testing.T) {
	p := netip.MustParsePrefix("192.168.5.1/24")
	networks := map[string]netip.Prefix{"br-lan@192.168.5.1": p, "eth1": netip.MustParsePrefix("10.0.0.2/24")}
	if pickLAN(networks, "auto", "") != p || pickLAN(networks, "auto", "10.0.0.5 2323 10.0.0.2 22") != networks["eth1"] {
		t.Fatal("incorrect interface")
	}
	if pickLAN(networks, "192.168.88.1", "").IsValid() {
		t.Fatal("nonlocal selection")
	}
	for _, cidr := range []string{"100.64.1.1/24", "127.0.0.1/8", "8.8.8.8/24", "0.0.0.0/0", "172.17.1.1/8", "10.2.3.4/0", "::1/128"} {
		if privateLAN(netip.MustParsePrefix(cidr)) {
			t.Fatal(cidr)
		}
	}
	addr := "192.168.5.1:8788"
	cfg := defaults()
	ctx, cancel := context.WithCancel(context.Background())
	a := newApp(ctx, filepath.Join(t.TempDir(), "config.json"), cfg)
	defer func() { cancel(); <-a.boxDone }()
	h := a.adminHandler(addr, p)
	for _, item := range []struct {
		host, peer, origin, auth string
		plain, proxy, ok         bool
	}{
		{addr, "192.168.5.2:61234", "https://" + addr, cfg.Admin, false, false, true},
		{addr, "192.168.5.2:61234", "", cfg.Read, false, false, false},
		{addr, "192.168.5.2:61234", "", cfg.Admin, true, false, false},
		{addr, "192.168.5.2:61234", "", cfg.Admin, false, true, false},
		{addr, "192.168.6.4:61234", "", cfg.Admin, false, false, false},
		{addr, "203.0.113.50:61234", "", cfg.Admin, false, false, false},
		{addr, "192.168.5.2:61234", "http://" + addr, cfg.Admin, false, false, false},
		{"other.example:8788", "192.168.5.2:61234", "", cfg.Admin, false, false, false},
	} {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.Host = item.host
		r.RemoteAddr = item.peer
		if !item.plain {
			r.TLS = &tls.ConnectionState{}
		}
		if item.proxy {
			r.Header.Set("X-Forwarded-For", "1.1.1.1")
		}
		r.Header.Set("Origin", item.origin)
		r.Header.Set("Authorization", "Bearer "+item.auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (w.Code == 200) != item.ok {
			t.Fatal(item.peer, w.Code)
		}
	}
}
func TestWebCertificate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cert.pem")
	ip := netip.MustParseAddr("192.168.5.1")
	_, fp, e := webCertificate(path, ip)
	if e != nil || len(fp) != 64 {
		t.Fatal(e)
	}
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unsafe permissions")
	}
	if _, next, e := webCertificate(path, ip); e != nil || next != fp {
		t.Fatal("unstable fingerprint")
	}
	if _, next, e := webCertificate(path, netip.MustParseAddr("192.168.6.1")); e != nil || next == fp {
		t.Fatal("missing certificate rotation")
	}
}
func TestFallbackPorts(t *testing.T) {
	for _, admin := range []bool{true, false} {
		c := defaults()
		addr := c.publicAddr()
		if admin {
			addr = c.adminAddr()
		}
		busy, e := net.Listen("tcp4", addr)
		if e == nil {
			defer busy.Close()
		}
		l, _, port, e := reserve(c, admin, netip.Prefix{})
		if e != nil {
			t.Fatal(e)
		}
		if port < 18787 || l.Addr().String() == addr {
			t.Fatal("no alternate port")
		}
		l.Close()
	}
}
