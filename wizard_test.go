package main

import (
	"bufio"
	"strings"
	"testing"
)

func TestFirstRunAndResume(t *testing.T) {
	m, _, out := menuFixture(t)
	m.first = true
	play(t, m, "1\n1\n2\n\n\n\nn\n0\n")
	if !strings.Contains(out.String(), "回家配置向导") || len(m.cfg.Nodes) != 0 || m.cfg.Box.Source != "github" {
		t.Fatal("cancel must not change configuration")
	}
	m.first = true
	play(t, m, "1\n2\n\n2\n1\n家里\n3\nhome.example.org\n443\n\nexample-password\ny\n/q\n0\n")
	if len(m.cfg.Nodes) != 1 || !m.cfg.needsSetup() || strings.Contains(out.String(), "example-password") {
		t.Fatal("paused setup did not save exactly one node")
	}
	n := m.cfg.Nodes[0]
	if m.call("PUT", "setup", setupRequest{Node: &n}, nil) == nil {
		t.Fatal("setup replaced an existing node")
	}
	m.first = true
	play(t, m, "\n5\n0\n")
	if m.cfg.needsSetup() || m.cfg.Setup != "done" || len(m.cfg.Nodes) != 1 || m.cfg.Nodes[0] != n {
		t.Fatal("resume mutated a node or left setup pending")
	}
	out.Reset()
	m.first = true
	play(t, m, "0\n")
	if strings.Contains(out.String(), "回家配置向导") {
		t.Fatal("setup reopened after completion")
	}
	m.cfg.Setup = ""
	if m.cfg.needsSetup() {
		t.Fatal("legacy configuration hijacked")
	}
}

func TestClashFirstInCLI(t *testing.T) {
	m, _, out := menuFixture(t)
	m.cfg = defaults()
	m.input = bufio.NewReader(strings.NewReader("\ny\n"))
	if err := m.link(2); err != nil || !strings.Contains(out.String(), "format=clash") {
		t.Fatal("CLI should default to Clash")
	}
}

func TestDeploymentGuards(t *testing.T) {
	m, a, _ := menuFixture(t)
	if err := m.refresh(); err != nil {
		t.Fatal(err)
	}
	submit := func(d deploymentRequest) {
		t.Helper()
		if m.call("POST", "provision", d, nil) == nil {
			t.Fatal("invalid request accepted")
		}
	}
	d := deploymentRequest{"cf", providerAuth{Token: "fake"}, false}
	submit(d)
	d.Confirm = true
	old := m.rev
	m.rev = ""
	submit(d)
	m.rev = old
	submit(deploymentRequest{"aws", providerAuth{Region: "ap-southeast-1", Access: "ASIA123", Secret: "fake"}, true})
	submit(deploymentRequest{"cf", providerAuth{}, true})
	submit(deploymentRequest{"aws", providerAuth{Region: "ap-southeast-1"}, true})
	a.Lock()
	a.deployment.Running = true
	a.Unlock()
	submit(d)
}

func TestSubscriptionQR(t *testing.T) {
	m, a, _ := menuFixture(t)
	if err := m.refresh(); err != nil {
		t.Fatal(err)
	}
	link := "https://home.example.org/?api_key=" + m.cfg.Read + "&format=clash"
	payload := map[string]string{"link": link}
	var rows [][]bool
	if err := m.call("POST", "qr", payload, &rows); err != nil || len(rows) < 21 || len(rows[0]) != len(rows) || !rows[4][4] || rows[0][0] {
		t.Fatal("invalid QR bitmap")
	}
	if request(a.admin(), "POST", "/api/qr", m.cfg.Read, "{}").Code != 403 {
		t.Fatal("QR should require admin")
	}
	if m.call("POST", "qr", map[string]string{"link": "https://example.invalid/"}, nil) == nil {
		t.Fatal("missing read key")
	}
	if !strings.Contains(workerScript, `const DEFAULT_FORMAT = "clash"`) || !strings.Contains(stackTemplate(), `const DEFAULT_FORMAT = \"clash\"`) {
		t.Fatal("automatic deployment must use Clash")
	}
}
