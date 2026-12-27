package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDirectOnlyAfterSave(t *testing.T) {
	n := Node{ID: "ss", Managed: true, Mode: "tcp", Bind: 10000, Target: 8000, STUN: "127.0.0.1:3478", Type: "ss"}
	credentials(&n)
	c := defaults()
	c.Nodes = []Node{n}
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	n = c.Nodes[0]
	if !n.pendingDirect() || !bytes.Contains(boxConfig(c.Nodes, "."), []byte(`"listen":"127.0.0.1"`)) {
		t.Fatal("old configuration silently exposed a proxy")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := App{ctx: ctx, cfg: c, path: filepath.Join(t.TempDir(), "config.json")}
	if !strings.Contains(a.status()["nodes"].(map[string]string)["ss"], "旧版") {
		t.Fatal("migration prompt missing")
	}
	prepareNode(&n)
	if n.pendingDirect() || !bytes.Contains(boxConfig([]Node{n}, "."), []byte(`"listen":"0.0.0.0"`)) {
		t.Fatal("no direct proxy")
	}
	if !strings.Contains(n.forwardHint(""), "10000 → 本机代理 8000") {
		t.Fatal("wrong redirect")
	}
	o := n.openWrtPreview()
	if !strings.Contains(o, "option src_dport '10000'") || !strings.Contains(o, "option dest_port '8000'") || !strings.Contains(o, "option src 'wan'") || strings.Contains(o, "dest_ip") {
		t.Fatal(o)
	}
	if _, e := n.nftRule("eth0;flush"); e == nil {
		t.Fatal("unsafe interface")
	}
	if r, e := n.nftRule("pppoe-wan"); e != nil || !strings.Contains(r, `iifname "pppoe-wan" fib daddr type local tcp dport 10000 counter redirect to :8000`) {
		t.Fatal(r, e)
	}
	n.Forward = "manual"
	if !strings.Contains(n.forwardHint("192.168.50.20"), "10000 → 192.168.50.20:8000") {
		t.Fatal("wrong NAS rule")
	}
	c.Nodes = []Node{n}
	if redirectCLI(c, []string{"ss"}) == nil {
		t.Fatal("NAS rule on router")
	}
	if err := withForward(ctx, n, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	n.Bind = n.Target
	if n.validate() == nil {
		t.Fatal("allowed STUN on SS port")
	}
}

func TestOccupiedSource(t *testing.T) {
	for _, mode := range []string{"tcp", "udp"} {
		n := Node{Mode: mode}
		if mode == "tcp" {
			dst := tcpListener(t)
			n.STUN = dst.Addr().String()
			holder, e := net.Listen("tcp4", ":0")
			if e != nil {
				t.Fatal(e)
			}
			defer holder.Close()
			n.Bind = Port(holder.Addr().(*net.TCPAddr).Port)
		} else {
			n.STUN = udpListener(t).LocalAddr().String()
			holder, e := net.ListenUDP("udp4", &net.UDPAddr{})
			if e != nil {
				t.Fatal(e)
			}
			defer holder.Close()
			n.Bind = Port(holder.LocalAddr().(*net.UDPAddr).Port)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		var got mapping
		traverse(ctx, n, func(m mapping) { got = m; cancel() })
		cancel()
		if got.IP != "" || !strings.Contains(got.Error, "已占用") {
			t.Fatal(mode, got)
		}
	}
}

func TestDirectAPIMigration(t *testing.T) {
	m, a, _ := menuFixture(t)
	if e := m.refresh(); e != nil {
		t.Fatal(e)
	}
	n := Node{ID: "home", Type: "ss", Mode: "tcp", Bind: 18014, Target: 8000, STUN: "127.0.0.1:1", Password: "test"}
	if e := m.call("PUT", "node", n, nil); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(a.path)
	var cfg Config
	if e != nil || json.Unmarshal(b, &cfg) != nil || len(cfg.Nodes) != 1 || !cfg.Nodes[0].Direct {
		t.Fatal("save confirmation missing")
	}
}
