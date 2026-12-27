package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type Port int

func (p *Port) UnmarshalJSON(b []byte) error {
	var n json.Number
	if json.Unmarshal(b, &n) != nil {
		return errors.New("invalid port")
	}
	v, e := strconv.Atoi(n.String())
	if e != nil || v < 0 || v > 65535 {
		return errors.New("invalid port")
	}
	*p = Port(v)
	return nil
}

type Node struct {
	// Older installations used a loopback-only proxy. Require a new save
	// before switching these nodes to a directly reachable inbound.
	Direct   bool   `json:"direct,omitempty"`
	Managed  bool   `json:"managed,omitempty"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	IP       string `json:"ip,omitempty"`
	Port     Port   `json:"port,omitempty"`
	Method   string `json:"method,omitempty"`
	Password string `json:"password,omitempty"`
	UUID     string `json:"uuid,omitempty"`
	TLS      bool   `json:"tls,omitempty"`
	SNI      string `json:"sni,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Bind     Port   `json:"bind,omitempty"`
	Target   Port   `json:"target,omitempty"`
	Forward  string `json:"forward,omitempty"`
	STUN     string `json:"stun,omitempty"`
}

var idPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{1,40}$")
var uuidPattern = regexp.MustCompile("(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")
var labelPattern = regexp.MustCompile("(?i)^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var methodPattern = regexp.MustCompile("^[a-z0-9-]{1,64}$")

func hostOK(s string) bool {
	if net.ParseIP(s) != nil {
		return true
	}
	if len(s) > 253 {
		return false
	}
	for _, l := range strings.Split(s, ".") {
		if !labelPattern.MatchString(l) {
			return false
		}
	}
	return true
}
func clean(s string, max int) bool {
	return len(s) <= max && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (n Node) pendingDirect() bool { return n.Bind != 0 && !n.Direct }
func (n *Node) validate() error {
	if n.ID == "" {
		n.ID = "default"
	}
	if n.Name == "" {
		n.Name = n.ID
		if n.ID == "default" {
			n.Name = "GoHomeEasy"
		}
	}
	if n.Type == "" {
		n.Type = "ss"
	}
	if n.Mode == "" {
		n.Mode = "static"
	}
	if !idPattern.MatchString(n.ID) || !clean(n.Name, 128) || strings.TrimSpace(n.Name) == "" {
		return errors.New("节点 ID 或名称无效")
	}
	if !clean(n.Password, 1024) || n.SNI != "" && !hostOK(n.SNI) {
		return errors.New("密码或 SNI 无效")
	}
	if n.Managed {
		if n.Target < 1024 {
			return errors.New("托管服务端口需 ≥ 1024")
		}
		if n.Type != "vless" && n.Type != "vmess" && len(n.Password) < 16 {
			return errors.New("托管密码至少 16 字节，留空可自动生成")
		}
		if n.Type == "vless" && !n.TLS {
			return errors.New("托管 VLESS 需启用 TLS")
		}
	}
	switch n.Type {
	case "ss":
		if n.Method == "" {
			n.Method = "chacha20-ietf-poly1305"
		}
		if n.Managed {
			switch n.Method {
			case "aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
			default:
				return errors.New("托管 SS 需要 AEAD 加密方式")
			}
		}
		if !methodPattern.MatchString(n.Method) {
			return errors.New("SS 加密方式无效")
		}
		n.SNI = ""
		n.TLS = false
	case "trojan", "hysteria2":
		n.TLS = true
	case "vless", "vmess":
		if !uuidPattern.MatchString(n.UUID) {
			return errors.New("请填写标准 UUID")
		}
		n.Password = ""
	default:
		return errors.New("不支持的协议")
	}
	if n.Type != "ss" {
		n.Method = ""
	}
	if n.Type != "vless" && n.Type != "vmess" {
		n.UUID = ""
		if n.Password == "" {
			return errors.New("请填写密码")
		}
	}
	if !n.TLS {
		n.SNI = ""
	}
	if n.Forward != "" {
		if (n.Forward != "manual" && n.Forward != "upnp" && n.Forward != "openwrt") || (n.Mode != "tcp" && n.Mode != "udp") {
			return errors.New("端口转发仅适用于内置 TCP 或 UDP 穿透")
		}
		if n.Target < 1024 || n.Target == 5000 || n.Target == 5001 || n.Bind == 5000 || n.Bind == 5001 {
			return errors.New("请使用独立的高位端口，避开 NAS 管理端口 5000/5001")
		}
	}
	switch n.Mode {
	case "tcp", "udp":
		if (n.Type == "hysteria2") != (n.Mode == "udp") && n.Type != "ss" {
			return errors.New("Hysteria2 需要 UDP，其他 TCP 协议请使用 TCP")
		}
		h, p, e := net.SplitHostPort(n.STUN)
		v, err := strconv.ParseUint(p, 10, 16)
		if e != nil || err != nil || v == 0 || !hostOK(h) {
			return errors.New("请填写 STUN 服务器 host:port")
		}
		if n.Bind < 1024 || n.Target < 1 || n.Bind == n.Target {
			return errors.New("打洞端口须 ≥ 1024，且不能与 SS 等代理服务共用端口")
		}
		n.IP = ""
		n.Port = 0
	case "static", "lucky":
		n.Direct = false
		n.Bind = 0
		if !n.Managed {
			n.Target = 0
		}
		n.STUN = ""
		if n.Mode == "lucky" && n.IP == "" && n.Port == 0 {
			return nil
		}
		if !hostOK(n.IP) || n.Port < 1 {
			return errors.New("地址或端口无效")
		}
	default:
		return errors.New("更新方式无效")
	}
	return nil
}
func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
func (n Node) link() string {
	addr := net.JoinHostPort(n.IP, strconv.Itoa(int(n.Port)))
	suffix := "#" + url.PathEscape(n.Name)
	if n.Type == "ss" {
		auth := base64.RawURLEncoding.EncodeToString([]byte(n.Method + ":" + n.Password))
		if strings.HasPrefix(n.Method, "2022-") {
			auth = url.UserPassword(n.Method, n.Password).String()
		}
		return "ss://" + auth + "@" + addr + suffix
	}
	if n.Type == "vmess" {
		tls := ""
		if n.TLS {
			tls = "tls"
		}
		b, _ := json.Marshal(map[string]string{"v": "2", "ps": n.Name, "add": n.IP, "port": fmt.Sprint(n.Port), "id": n.UUID, "aid": "0", "scy": "auto", "net": "tcp", "type": "none", "host": "", "path": "", "tls": tls, "sni": n.SNI})
		return "vmess://" + b64(string(b))
	}
	u := url.URL{Scheme: n.Type, Host: addr, User: url.User(n.Password)}
	q := url.Values{}
	if n.Type == "vless" {
		u.User = url.User(n.UUID)
		q.Set("encryption", "none")
		q.Set("type", "tcp")
		q.Set("security", "none")
		if n.TLS {
			q.Set("security", "tls")
		}
	}
	if n.SNI != "" {
		q.Set("sni", n.SNI)
	}
	u.RawQuery = q.Encode()
	return u.String() + suffix
}
func (n Node) clash() map[string]any {
	c := map[string]any{"name": n.Name, "type": n.Type, "server": n.IP, "port": n.Port}
	if n.Password != "" {
		c["password"] = n.Password
	}
	if n.Type == "ss" {
		c["cipher"] = n.Method
		c["udp"] = n.Mode != "tcp"
	}
	if n.UUID != "" {
		c["uuid"] = n.UUID
		c["tls"] = n.TLS
		if n.Type == "vmess" {
			c["alterId"] = 0
			c["cipher"] = "auto"
		}
	}
	if n.SNI != "" {
		key := "sni"
		if n.UUID != "" {
			key = "servername"
		}
		c[key] = n.SNI
	}
	return c
}
func render(nodes []Node, format string) string {
	if format == "" {
		format = "clash"
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	var lines []string
	for _, n := range nodes {
		if format == "clash" {
			b, _ := json.Marshal(n.clash())
			lines = append(lines, "  - "+string(b))
		} else {
			lines = append(lines, n.link())
		}
	}
	if format == "clash" {
		return "proxies:\n" + strings.Join(lines, "\n") + "\n"
	}
	s := strings.Join(lines, "\n")
	if format == "raw" {
		return s
	}
	return b64(s)
}
