package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/netip"
	"strings"
)

//go:embed web
var assets embed.FS

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		next.ServeHTTP(w, r)
	})
}
func equal(x, y string) bool { return x != "" && subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1 }
func bearer(r *http.Request, key string) bool {
	return equal(r.Header.Get("Authorization"), "Bearer "+key)
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func denied(w http.ResponseWriter) { http.Error(w, "无权访问", 403) }
func (a *App) public() http.Handler {
	return secure(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		a.Lock()
		read, write := a.cfg.Read, a.cfg.Write
		a.Unlock()
		switch r.Method {
		case "GET":
			if !bearer(r, read) && !equal(r.URL.Query().Get("api_key"), read) {
				denied(w)
				return
			}
			f := r.URL.Query().Get("format")
			if f != "" && f != "base64" && f != "clash" && f != "raw" {
				http.Error(w, "invalid format", 400)
				return
			}
			a.Lock()
			nodes := a.active()
			a.Unlock()
			if len(nodes) == 0 {
				w.WriteHeader(204)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			fmt.Fprint(w, render(nodes, f))
		case "POST":
			if !bearer(r, write) {
				denied(w)
				return
			}
			var n Node
			e := decode(r.Body, &n)
			if e == nil {
				e = a.change("", func(c *Config) error { return c.lucky(n) })
			}
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			reply(w, map[string]bool{"ok": true})
		default:
			w.WriteHeader(405)
		}
	}))
}
func lanClient() string {
	if ip := currentRoute().client; ip.IsValid() {
		return ip.String()
	}
	return ""
}

func (n Node) forwardHint(ip string) string {
	if n.Bind == 0 {
		return ""
	}
	if n.Forward == "openwrt" {
		return fmt.Sprintf("OpenWrt %s WAN %d → 本机代理 %d", strings.ToUpper(n.Mode), n.Bind, n.Target)
	}
	if n.Forward == "" {
		return fmt.Sprintf("请在主路由器配置 %s WAN %d → 本机代理 %d（OpenWrt 预览：gohomeeasy redirect %s）", strings.ToUpper(n.Mode), n.Bind, n.Target, n.ID)
	}
	if ip == "" {
		ip = "本机局域网 IP"
	}
	action := "请在路由器手动转发"
	if n.Forward == "upnp" {
		action = "UPnP 自动申请并续期"
	}
	return fmt.Sprintf("%s %s 外部 %d → %s:%d", action, strings.ToUpper(n.Mode), n.Bind, ip, n.Target)
}

func (a *App) status() map[string]any {
	ip := lanClient()
	a.Lock()
	defer a.Unlock()
	states := map[string]string{}
	ready := a.boxReady()
	for _, n := range a.cfg.Nodes {
		s := "等待 Lucky"
		if n.IP != "" {
			s = fmt.Sprintf("%s:%d", n.IP, n.Port)
		}
		if w := a.jobs[n.ID]; w != nil {
			s = "正在获取映射"
			if w.state.Error != "" {
				s = w.state.Error
			} else if w.state.IP != "" {
				s = fmt.Sprintf("已映射 %s:%d", w.state.IP, w.state.Port)
				if n.Forward == "upnp" {
					s = "UPnP 已确认 · " + s
				}
			}
		}
		if n.Managed && !ready {
			s = "等待 sing-box 就绪"
		}
		if n.pendingDirect() {
			s = "旧版转发已停用，请核对代理监听和路由器规则后编辑并保存节点"
		}
		if hint := n.forwardHint(ip); !n.pendingDirect() && hint != "" {
			s += " · " + hint
		}
		if n.Forward == "openwrt" {
			if a.firewall.allows(n) {
				s += " · 防火墙已同步"
			} else if !a.firewall.Available {
				s = "OpenWrt 防火墙服务未就绪，暂不上报"
			} else {
				s = "等待 OpenWrt 规则生效，暂不上报 · " + n.forwardHint(ip)
			}
		}
		states[n.ID] = s
	}
	return map[string]any{"firewall": a.firewall, "lan_ip": ip, "nodes": states, "singbox": a.boxStatus, "platform": platform(), "source": a.cfg.Box.Source, "cloud": a.syncStatus, "rev": a.rev, "deployment": a.deployment, "web": a.web}
}
func (a *App) admin() http.Handler {
	a.Lock()
	addr := a.cfg.adminAddr()
	a.Unlock()
	return a.adminHandler(addr, netip.Prefix{})
}
func (a *App) adminHandler(addr string, p netip.Prefix) http.Handler {
	files, _ := fs.Sub(assets, "web")
	static := http.FileServer(http.FS(files))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/provision", a.startDeployment)
	mux.HandleFunc("PUT /api/setup", a.setup)
	mux.HandleFunc("PUT /api/network", func(w http.ResponseWriter, r *http.Request) {
		var req networkRequest
		if r.Header.Get("If-Match") == "" || decode(r.Body, &req) != nil {
			http.Error(w, "请刷新设备设置后重试", 400)
			return
		}
		a.edit(w, r, func(c *Config) error { return c.setNetwork(req.Network, a.firewall.Available) })
	})
	mux.HandleFunc("POST /api/qr", qrHandler)
	mux.HandleFunc("POST /api/nat", natHandler())
	mux.HandleFunc("PUT /api/box", func(w http.ResponseWriter, r *http.Request) {
		var settings BoxSettings
		if e := decode(r.Body, &settings); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		a.edit(w, r, func(c *Config) error { c.Box = settings; return nil })
	})
	mux.HandleFunc("POST /api/box/update", func(w http.ResponseWriter, r *http.Request) {
		select {
		case a.boxUpdate <- struct{}{}:
		default:
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		a.Lock()
		defer a.Unlock()
		c := a.cfg
		c.Admin = ""
		w.Header().Set("ETag", a.rev)
		reply(w, c)
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) { reply(w, a.status()) })
	mux.HandleFunc("POST /api/sync", func(w http.ResponseWriter, r *http.Request) { a.signal(); w.WriteHeader(204) })
	mux.HandleFunc("PUT /api/node", func(w http.ResponseWriter, r *http.Request) {
		var n Node
		if e := decode(r.Body, &n); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		a.edit(w, r, func(c *Config) error {
			if n.ID == "" {
				n.ID = "default"
			}
			if i := c.index(n.ID); i >= 0 && c.Nodes[i].Mode == "lucky" && n.Mode == "lucky" && n.IP == "" {
				n.IP = c.Nodes[i].IP
				n.Port = c.Nodes[i].Port
			}
			if n.usesTraversal() {
				if n.Forward == "" {
					n.Forward = c.forwardFor(n.ID)
				} else if n.Forward == "router" {
					n.Forward = ""
				}
			}
			prepareNode(&n)
			c.upsert(n)
			return nil
		})
	})
	mux.HandleFunc("DELETE /api/node/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.edit(w, r, func(c *Config) error {
			i := c.index(r.PathValue("id"))
			if i < 0 {
				return fmt.Errorf("未找到节点")
			}
			c.Nodes = append(c.Nodes[:i], c.Nodes[i+1:]...)
			return nil
		})
	})
	mux.HandleFunc("PUT /api/cloud", func(w http.ResponseWriter, r *http.Request) {
		var cloud Cloud
		if e := decode(r.Body, &cloud); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		a.edit(w, r, func(c *Config) error { c.Cloud = cloud; return nil })
	})
	mux.HandleFunc("POST /api/rotate/{key}", func(w http.ResponseWriter, r *http.Request) {
		a.edit(w, r, func(c *Config) error {
			switch r.PathValue("key") {
			case "admin":
				c.Admin = token()
			case "read":
				c.Read = token()
			case "write":
				c.Write = token()
			default:
				return fmt.Errorf("无效密钥类型")
			}
			return nil
		})
	})
	return secure(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedAdmin(r, addr, p) {
			denied(w)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			if r.URL.Path == "/GoHomeEasy-AWS.json" {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, stackJSON)
				return
			}
			static.ServeHTTP(w, r)
			return
		}
		a.Lock()
		ok := bearer(r, a.cfg.Admin)
		a.Unlock()
		if !ok {
			denied(w)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}
func (a *App) edit(w http.ResponseWriter, r *http.Request, f func(*Config) error) {
	if e := a.change(r.Header.Get("If-Match"), f); e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	w.WriteHeader(204)
}
