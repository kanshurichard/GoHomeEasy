package main

import (
	"bufio"
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Exercise the real management API without starting STUN, UPnP or a proxy.
func networkFixture(t *testing.T, cfg Config) (*App, *menu) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := &App{cfg: cfg, path: filepath.Join(t.TempDir(), "config"), ctx: ctx, rev: token(), firewall: firewallStatus{Available: true}}
	m := &menu{cfg: cfg, client: &http.Client{Transport: menuHandler{a}}, rev: a.rev}
	return a, m
}

func TestNetworkInheritance(t *testing.T) {
	a, m := networkFixture(t, defaults())
	first := autoNode("one", 10001)
	first.Forward = ""
	if e := m.call("PUT", "setup", setupRequest{Network: "openwrt", Node: &first}, nil); e != nil {
		t.Fatal(e)
	}
	if a.cfg.Network != "openwrt" || a.cfg.Nodes[0].Forward != "openwrt" {
		t.Fatal("setup not applied")
	}
	if m.call("PUT", "network", networkRequest{"manual"}, nil) == nil {
		t.Fatal("accepted stale form")
	}
	update := func(path string, obj any) {
		t.Helper()
		m.rev = a.rev
		if e := m.call("PUT", path, obj, nil); e != nil {
			t.Fatal(e)
		}
	}
	second := autoNode("two", 10002)
	second.Mode = "udp"
	second.Forward = ""
	update("node", second)
	if a.cfg.Nodes[1].Forward != "openwrt" {
		t.Fatal("new node ignored global setting")
	}
	update("node", Node{ID: "lucky", Mode: "lucky", Password: "test"})
	update("node", Node{ID: "static", Mode: "static", IP: "example.org", Port: 10023, Password: "test"})
	unchanged := slices.Clone(a.cfg.Nodes[2:])
	for _, loc := range []string{"manual", "upnp", "router", "openwrt"} {
		update("network", networkRequest{loc})
		c, e := load(a.path)
		if e != nil || c.Network != loc || !slices.Equal(unchanged, c.Nodes[2:]) {
			t.Fatal(loc, e)
		}
		for _, n := range c.Nodes[:2] {
			if n.Forward != networkForward(loc) {
				t.Fatal("missed traversal node", n.ID)
			}
		}
	}
	first.Forward = "router"
	update("node", first)
	first.Forward = ""
	first.Name = "renamed"
	update("node", first)
	if a.cfg.Nodes[0].Forward != "" || a.cfg.Nodes[1].Forward != "openwrt" {
		t.Fatal("single node override lost")
	}
}
func TestNetworkGuards(t *testing.T) {
	c := defaults()
	n1, n2 := autoNode("a", 10001), autoNode("b", 10002)
	n1.Forward = ""
	n1.Target = 5000
	n2.Forward = "manual"
	c.Nodes = []Node{n1, n2}
	a, m := networkFixture(t, c)
	for _, name := range []string{"", "other", "upnp"} {
		if m.call("PUT", "network", networkRequest{name}, nil) == nil || a.cfg.Network != "" || !slices.Equal(c.Nodes, a.cfg.Nodes) {
			t.Fatal("invalid change mutated legacy rules", name)
		}
	}
	a.firewall.Available = false
	if m.call("PUT", "network", networkRequest{"openwrt"}, nil) == nil {
		t.Fatal("accepted unsupported firewall")
	}
	m.rev = ""
	if m.call("PUT", "network", networkRequest{"router"}, nil) == nil {
		t.Fatal("missing revision")
	}
	a, m = networkFixture(t, defaults())
	if e := m.call("PUT", "network", networkRequest{"manual"}, nil); e != nil {
		t.Fatal(e)
	}
	if saved, e := load(a.path); e != nil || saved.Network != "manual" {
		t.Fatal("empty device lost settings")
	}
}
func TestDeviceMenu(t *testing.T) {
	m, _, out := menuFixture(t)
	play(t, m, "3\n1\n2\n2\nn\n\n0\n")
	if m.cfg.Network != "" {
		t.Fatal("cancel changed device settings")
	}
	play(t, m, "3\n1\n2\n2\ny\n\n0\n")
	if m.cfg.Network != "manual" {
		t.Fatal("did not save global setting")
	}
	out.Reset()
	m.cancel = false
	m.input = bufio.NewReader(strings.NewReader("\n\n\nn\n"))
	if err := m.node(Node{}, true); err != nil || strings.Contains(out.String(), "装在哪里") || !strings.Contains(out.String(), "转发") {
		t.Fatal("node prompt", err, out.String())
	}
}
