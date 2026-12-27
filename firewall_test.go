package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const wanShow = "firewall.@zone[0]=zone\nfirewall.@zone[0].name='wan'\n"
const fixtureFW = "# Keep comments\nconfig zone\n\toption name 'wan'\nconfig redirect 'customer'\n\toption src_dport '12345'\n"

func autoNode(id string, port Port) Node {
	return Node{Mode: "tcp", ID: id, Type: "ss", Password: "fixture", Forward: "openwrt", Bind: port, Target: 8000, STUN: "127.0.0.1:3478", Direct: true}
}

func TestFWLifecycle(t *testing.T) {
	key := []byte(token())
	a, b := autoNode("a", 10000), autoNode("b", 10001)
	created, s := planRules(fixtureFW, wanShow, []Node{a, b}, key)
	if !strings.HasPrefix(created, fixtureFW) || !s.allows(a) || !s.allows(b) {
		t.Fatal(s)
	}
	again, _ := planRules(created, wanShow, []Node{a, b}, key)
	if again != created {
		t.Fatal("non-idempotent")
	}
	reformatted := fixtureFW + firewallBlock(b, key) + "\n" + firewallBlock(a, key) + "\n"
	if got, _ := planRules(reformatted, wanShow, []Node{a, b}, key); got != reformatted {
		t.Fatal("unnecessary flash write")
	}
	old := a
	a.Mode = "udp"
	a.Bind = 12001
	a.Target = 8500
	modified, s := planRules(created, wanShow, []Node{a, b}, key)
	if strings.Contains(modified, "'10000'") || !strings.Contains(modified, "'8500'") || s.allows(old) || !s.allows(a) || !strings.Contains(modified, firewallBlock(b, key)) {
		t.Fatal("bad modification")
	}
	a.Forward = "manual"
	disabled, _ := planRules(modified, wanShow, []Node{a, b}, key)
	if disabled != fixtureFW+firewallBlock(b, key) {
		t.Fatal("mode change failed")
	}
	restored, _ := planRules(disabled, wanShow, nil, key)
	if restored != fixtureFW {
		t.Fatal("uninstall changed other rules")
	}
	for _, foreign := range []string{strings.Replace(created, "'10000'", "'10005'", 1), strings.Replace(created, "option src 'wan'", "option src 'lan'", 1), strings.Replace(created, "option target", "option custom '1'\n\toption target", 1)} {
		if got, s := planRules(foreign, wanShow+"firewall."+ruleID(old.ID)+"=redirect\nfirewall."+ruleID(old.ID)+".src_dport=10000\n", []Node{old, b}, key); got != foreign || s.allows(old) || !s.allows(b) {
			t.Fatal("replaced modified rule")
		}
		got, s := planRules(foreign, wanShow, nil, key)
		if got != strings.TrimSuffix(foreign, firewallBlock(b, key)) || s.Note == "" {
			t.Fatal("touched modified rule")
		}
	}
	if got, _ := planRules(created, wanShow, nil, []byte(token())); got != created {
		t.Fatal("wrong installation removed a rule")
	}
	legacy := fixtureFW + old.openWrtPreview()
	if got, _ := planRules(legacy, wanShow, nil, key); got != legacy {
		t.Fatal("removed unmarked rule")
	}
}

func TestFWConflicts(t *testing.T) {
	n := autoNode("x", 10000)
	key := []byte(token())
	for _, v := range []string{"10000", "9999-10001", "10000:11000", "'22' '10000'"} {
		show := wanShow + "firewall.@redirect[0]=redirect\nfirewall.@redirect[0].src='wan'\nfirewall.@redirect[0].proto='tcp'\nfirewall.@redirect[0].src_dport='" + v + "'\n"
		if got, s := planRules(fixtureFW, show, []Node{n}, key); got != fixtureFW || s.allows(n) || s.Note == "" {
			t.Fatal("conflict", v)
		}
	}
	for _, show := range []string{"", wanShow + "firewall." + ruleID(n.ID) + "=rule", wanShow + "firewall.ssh=rule\nfirewall.ssh.dest_port='10000'\n"} {
		if got, s := planRules(fixtureFW, show, []Node{n}, key); got != fixtureFW || s.allows(n) {
			t.Fatal("missing wan or conflicting id")
		}
	}
}

func TestFWTransaction(t *testing.T) {
	before, after := []byte(fixtureFW), []byte(fixtureFW+"# new\n")
	path := filepath.Join(t.TempDir(), "firewall")
	write := func(b []byte) {
		if e := os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	check := func(want []byte) {
		if b, e := os.ReadFile(path); e != nil || string(b) != string(want) {
			t.Fatal("bad snapshot", e)
		}
	}
	write(before)
	ok := func() error { return nil }
	fail := func() error { return errors.New("busy") }
	if applyFW(path, before, after, 0600, fail, ok) == nil {
		t.Fatal("ignored staged changes")
	}
	check(before)
	calls := 0
	if applyFW(path, before, after, 0600, ok, func() error {
		calls++
		if calls == 1 {
			check(after)
			return fail()
		}
		return nil
	}) == nil || calls != 2 {
		t.Fatal("no rollback")
	}
	check(before)
	foreign := []byte("# concurrent\n")
	if applyFW(path, before, after, 0600, ok, func() error { write(foreign); return fail() }) == nil {
		t.Fatal("ignored external changes")
	}
	check(foreign)
	if applyFW(path, before, after, 0600, ok, ok) == nil {
		t.Fatal("stale write")
	}
	check(foreign)
	calls = 0
	reload := func() error { calls++; return nil }
	if e := applyFW(path, foreign, foreign, 0600, ok, reload); e != nil || calls != 1 {
		t.Fatal("incomplete reload not retried")
	}
	if e := applyFW(path, foreign, foreign, 0600, ok, reload); e != nil || calls != 1 {
		t.Fatal("unnecessary reload")
	}
}

func TestFWConfigAndPublish(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg")
	n := autoNode("home", 10000)
	c := defaults()
	c.Nodes = []Node{n}
	if e := save(path, c); e != nil {
		t.Fatal(e)
	}
	if nodes, e := firewallNodes(path); e != nil || len(nodes) != 1 {
		t.Fatal(e)
	}
	if e := os.Symlink(path, path+".link"); e != nil {
		t.Fatal(e)
	}
	if _, e := firewallNodes(path + ".link"); e == nil {
		t.Fatal("followed symlink")
	}
	a := App{cfg: c, path: path, jobs: map[string]*worker{n.ID: {state: mapping{IP: "203.0.113.1", Port: 51000}}}}
	if len(a.active()) != 0 {
		t.Fatal("published too early")
	}
	a.firewall = firewallStatus{Available: true, Ready: map[string]bool{n.fwKey(): true}}
	if got := a.active(); len(got) != 1 || got[0].Forward != "" || got[0].Direct {
		t.Fatal("published private rule")
	}
	for _, p := range []Port{22, 443, 5000, 5001, 8787, 8788} {
		c.Nodes[0].Target = p
		if e := save(path, c); e != nil {
			t.Fatal(e)
		}
		if _, e := firewallNodes(path); e == nil {
			t.Fatal("accepted administrative port", p)
		}
	}
}

func TestFWReadyListeners(t *testing.T) {
	n := autoNode("ready", 10000)
	n.Managed = true
	for _, entry := range []struct {
		addr, state, uid string
		expect           bool
	}{
		{"00000000:1F40", "0A", "3000", true},
		{"00000000000000000000000000000000:1F40", "0A", "3000", true},
		{"0100007F:1F40", "0A", "3000", false},
		{"00000000:1F40", "0A", "0", false},
		{"00000000:1F40", "01", "3000", false},
	} {
		ports := map[listenerKey]listenerState{{"tcp", 8000}: {}}
		if e := readListeners(strings.NewReader("1: "+entry.addr+" 0 "+entry.state+" 0 0 0 "+entry.uid), "tcp", "3000", ports); e != nil {
			t.Fatal(e)
		}
		ready, _ := filterReady([]Node{n}, ports)
		if (len(ready) == 1) != entry.expect {
			t.Fatal(entry)
		}
		ports[listenerKey{"tcp", 10000}] = listenerState{busy: true}
		if ready, _ := filterReady([]Node{n}, ports); len(ready) != 0 {
			t.Fatal("busy port")
		}
	}
}
