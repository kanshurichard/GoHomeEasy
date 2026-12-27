package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func request(h http.Handler, method, path, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = adminAddr
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestAPI(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "config.json")
	c := defaults()
	a := newApp(ctx, path, c)
	sub, admin := a.public(), a.admin()
	check := func(h http.Handler, method, path, key, body string, status int) string {
		t.Helper()
		w := request(h, method, path, key, body)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	check(admin, "GET", "/api/config", c.Write, "", 403)
	check(admin, "GET", "/api/config?api_key="+c.Admin, "", "", 403)
	for _, host := range []string{"untrusted.example", adminAddr} {
		r := httptest.NewRequest("GET", "/api/config", nil)
		r.Host = host
		r.Header.Set("Authorization", "Bearer "+c.Admin)
		if host == adminAddr {
			r.Header.Set("Origin", "https://untrusted.example")
		}
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("unsafe origin accepted")
		}
	}
	check(sub, "GET", "/api/config", c.Admin, "", 404)
	check(sub, "GET", "/", c.Write, "", 403)
	check(sub, "GET", "/", c.Read, "", 204)
	legacy := `{"ip":"203.0.113.2","port":"4567","method":"aes-256-gcm","password":"汉字@#/%"}`
	check(sub, "POST", "/", c.Read, legacy, 403)
	check(sub, "POST", "/", c.Write, legacy, 200)
	check(sub, "POST", "/", c.Write, `{"ip":"test.example","port":8888}`, 200)
	check(sub, "POST", "/", c.Write, `{"ip":"test.example","port":65536}`, 400)
	check(sub, "POST", "/", c.Write, `{"ip":"test.example","port":42}{}`, 400)
	check(admin, "PUT", "/api/node", c.Admin, `{"id":"alt","type":"trojan","password":"p@ss","ip":"2001:db8::1","port":443}`, 204)
	check(sub, "POST", "/", c.Write, `{"id":"alt","ip":"wrong.example","port":443}`, 400)
	check(admin, "PUT", "/api/cloud", c.Admin, `{"url":"http://example.org","key":"1234567812345678"}`, 400)
	check(admin, "PUT", "/api/node", c.Admin, `{"mode":"tcp","bind":18000,"target":8788,"stun":"stun.example:3478","password":"x"}`, 400)
	check(admin, "PUT", "/api/node", c.Admin, `{"id":"x","mode":"lucky","password":"x"}`, 204)
	check(sub, "POST", "/", c.Write, `{"id":"x","ip":"203.0.113.1","port":"9999"}`, 200)
	raw := check(sub, "GET", "/?api_key="+c.Read+"&format=raw", "", "", 200)
	if !strings.Contains(raw, "[2001:db8::1]:443") || !strings.Contains(raw, "test.example:8888") || strings.Count(raw, "\n") != 2 {
		t.Fatal(raw)
	}
	if check(sub, "GET", "/?format=base64", c.Read, "", 200) != b64(raw) {
		t.Fatal("mismatch")
	}
	yaml := check(sub, "GET", "/?format=clash", c.Read, "", 200)
	if check(sub, "GET", "/", c.Read, "", 200) != yaml || !strings.HasPrefix(yaml, "proxies:\n") {
		t.Fatal("default must be Clash")
	}
	if !strings.Contains(yaml, "汉字@#/%") || !strings.Contains(yaml, "aes-256-gcm") {
		t.Fatal(yaml)
	}
	check(admin, "DELETE", "/api/node/alt", c.Admin, "", 204)
	check(admin, "POST", "/api/rotate/read", c.Admin, "", 204)
	check(sub, "GET", "/", c.Read, "", 403)
	now, e := load(path)
	if e != nil || len(now.Nodes) != 2 || now.Read == c.Read {
		t.Fatal(e)
	}
	if s, e := os.Stat(path); e != nil || s.Mode().Perm() != 0600 {
		t.Fatal("permissions")
	}
}
func TestProtocols(t *testing.T) {
	for _, protocol := range []string{"ss", "trojan", "hysteria2", "vmess", "vless"} {
		n := Node{Type: protocol, IP: "2001:db8::1", Port: 8000, Password: "@/#%+汉字", Name: "家庭 #1", UUID: "12345678-1234-1234-1234-123456789abc", TLS: true, SNI: "home.example"}
		if e := n.validate(); e != nil {
			t.Fatal(e)
		}
		if !strings.HasPrefix(n.link(), protocol+"://") || n.clash()["type"] != protocol {
			t.Fatal(n.link())
		}
		if protocol == "vmess" {
			b, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(n.link(), "vmess://"))
			if e != nil {
				t.Fatal(e)
			}
			var data map[string]string
			if json.Unmarshal(b, &data) != nil || data["ps"] != n.Name || data["tls"] != "tls" {
				t.Fatal(string(b))
			}
		}
	}
}
func TestUploader(t *testing.T) {
	calls := make(chan []byte, 3)
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("z", 32) {
			t.Error("missing token")
		}
		b, _ := io.ReadAll(r.Body)
		calls <- b
		io.WriteString(w, `{"count":1}`)
	}))
	defer remote.Close()
	prev := http.DefaultTransport
	http.DefaultTransport = remote.Client().Transport
	defer func() { http.DefaultTransport = prev }()
	c := defaults()
	c.Cloud = Cloud{URL: remote.URL, Key: strings.Repeat("z", 32)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := newApp(ctx, filepath.Join(t.TempDir(), "config"), c)
	if e := a.change("", func(c *Config) error { return c.lucky(Node{IP: "203.0.113.4", Port: 9090, Password: "test"}) }); e != nil {
		t.Fatal(e)
	}
	select {
	case b := <-calls:
		if !strings.Contains(string(b), "203.0.113.4") || strings.Contains(string(b), c.Admin) || strings.Contains(string(b), c.Read) {
			t.Fatal("incorrect snapshot")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no upload")
	}
}
