package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

type menuHandler struct{ app *App }

func (h menuHandler) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	if req.URL.Host == adminAddr {
		h.app.admin().ServeHTTP(w, req)
	} else {
		h.app.public().ServeHTTP(w, req)
	}
	return w.Result(), nil
}
func menuFixture(t *testing.T) (*menu, *App, *bytes.Buffer) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := defaults()
	if err := save(path, cfg); err != nil {
		t.Fatal(err)
	}
	a := newApp(ctx, path, cfg)
	t.Cleanup(func() { cancel(); <-a.boxDone })
	out := new(bytes.Buffer)
	m := &menu{path: path, output: out, client: &http.Client{Transport: menuHandler{a}}}
	return m, a, out
}
func play(t *testing.T, m *menu, s string) {
	t.Helper()
	m.input = bufio.NewReader(strings.NewReader(s))
	m.quit = false
	if e := m.loop(); e != nil {
		t.Fatal(e)
	}
}
func TestMenuOperations(t *testing.T) {
	m, a, b := menuFixture(t)
	play(t, m, "z\n1\n\n0\n1\n\n\nn\n\n1\n/q\n0\n")
	if len(m.cfg.Nodes) > 0 {
		t.Fatal("cancelled wizard wrote config")
	}
	play(t, m, "2\n1\n\n2\n1\n客厅\n3\nexample.org\n443\n\nprivate-credential\ny\n\n6\n1\n\n0\n")
	if len(m.cfg.Nodes) != 1 || m.cfg.Nodes[0].IP != "example.org" || !strings.Contains(b.String(), "订阅可读") {
		t.Fatal("add and diagnostics failed", b.String())
	}
	if strings.Contains(b.String(), "private-credential") || strings.Contains(b.String(), m.cfg.Read) {
		t.Fatal("secret leak")
	}
	play(t, m, "2\n2\n1\n\n\n书房\n\n\n444\n\n\ny\n\n0\n")
	if m.cfg.Nodes[0].Port != 444 || m.cfg.Nodes[0].Password != "private-credential" {
		t.Fatal("edit failed")
	}
	play(t, m, "3\n2\n2\n\n3\n2\n3\n\n4\n1\nhttps://home.example.org/\n0123456789abcdef\ny\n\n4\n3\ny\n\n0\n")
	if !m.cfg.Box.Manual || m.cfg.Box.Source != "cn" || m.cfg.Cloud.URL != "" || strings.Contains(b.String(), "0123456789abcdef") {
		t.Fatal("settings failed")
	}
	play(t, m, "2\n3\n1\nn\n\n0\n")
	if len(m.cfg.Nodes) != 1 {
		t.Fatal("unconfirmed delete")
	}
	if err := m.refresh(); err != nil {
		t.Fatal(err)
	}
	if err := a.change("", func(c *Config) error { c.Read = token(); return nil }); err != nil {
		t.Fatal(err)
	}
	if m.call("DELETE", "node/home1", nil, nil) == nil {
		t.Fatal("stale edit allowed")
	}
	play(t, m, "2\n3\n1\ny\n\n0\n")
	if len(m.cfg.Nodes) != 0 {
		t.Fatal("delete failed")
	}
}
func TestMenuQuickAndEOF(t *testing.T) {
	m, _, _ := menuFixture(t)
	play(t, m, "1\n\n\ny")
	if len(m.cfg.Nodes) != 0 {
		t.Fatal("unterminated confirmation persisted")
	}
	m.cancel = false
	m.input = bufio.NewReader(strings.NewReader("\n\n"))
	if n := m.choose("test", 1, "first"); n != 1 {
		t.Fatal(n)
	}
}

type fakeAdmin func(*http.Request) (*http.Response, error)

func (f fakeAdmin) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestQuickWizard(t *testing.T) {
	m, _, out := menuFixture(t)
	m.input = bufio.NewReader(strings.NewReader("\n\n\ny\n"))
	m.cfg = defaults()
	var n Node
	m.client.Transport = fakeAdmin(func(r *http.Request) (*http.Response, error) {
		if err := decode(r.Body, &n); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	if err := m.node(Node{}, true); err != nil {
		t.Fatal(err)
	}
	if n.ID != "home1" || !n.Managed || n.Type != "ss" || n.Mode != "tcp" || len(n.Password) < 16 || strings.Contains(out.String(), n.Password) {
		t.Fatal("invalid quick setup")
	}
}
