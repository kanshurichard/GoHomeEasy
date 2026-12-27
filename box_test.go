package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBoxRelease(t *testing.T) {
	var r release
	if e := json.Unmarshal(pinned, &r); e != nil {
		t.Fatal(e)
	}
	for _, target := range []string{"linux-amd64", "linux-arm64", "linux-armv5", "linux-armv6", "linux-armv7", "linux-mips-softfloat", "linux-mipsle-softfloat", "linux-mips64-softfloat", "linux-mips64le-softfloat", "linux-386", "linux-loong64", "linux-riscv64"} {
		a, e := r.match(target)
		if e != nil {
			t.Fatal(e)
		}
		direct, mirror := archiveURL(r.Tag, a, "github"), archiveURL(r.Tag, a, "cn")
		if !strings.HasPrefix(direct, "https://github.com/SagerNet/sing-box/releases/download/") || mirror != "https://ghproxy.net/"+direct {
			t.Fatal(direct, mirror)
		}
	}
	if newer("v1.9.9", "v1.10.1") || !newer("v1.14.2", "v1.14.1") {
		t.Fatal("version comparison")
	}
	r.Pre = true
	if _, e := r.match("linux-amd64"); e == nil {
		t.Fatal("prerelease accepted")
	}
}
func TestExtraction(t *testing.T) {
	for _, name := range []string{"../sing-box", "box/sing-box"} {
		dir := t.TempDir()
		buf := new(bytes.Buffer)
		zip := gzip.NewWriter(buf)
		tw := tar.NewWriter(zip)
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: 3})
		tw.Write([]byte("abc"))
		tw.Close()
		zip.Close()
		path, e := extract(buf, dir, "box.tar.gz")
		if name == "../sing-box" {
			if e == nil {
				t.Fatal("unexpected path")
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		installed, e := installBox(dir, path, "v1.2.3")
		if e != nil {
			t.Fatal(e)
		}
		if got, _ := cached(dir); got != installed {
			t.Fatal("cache invalid")
		}
		os.WriteFile(installed, []byte("corrupt"), 0700)
		if got, _ := cached(dir); got != "" {
			t.Fatal("accepted tampered cache")
		}
	}
}
func TestBoxPermissions(t *testing.T) {
	c := defaults()
	n := Node{ID: "main", Mode: "lucky", Type: "ss", Managed: true, Target: 18000}
	credentials(&n)
	c.Nodes = []Node{n}
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	if e := c.lucky(Node{ID: "other", IP: "example.com", Port: 80, Managed: true}); e == nil {
		t.Fatal("webhook created managed inbound")
	}
	if e := c.lucky(Node{ID: "main", IP: "example.com", Port: 80, Password: "replacement"}); e != nil || c.Nodes[0].Password != n.Password {
		t.Fatal("credentials changed")
	}
	c.Nodes[0].Method = "none"
	if c.validate() == nil {
		t.Fatal("unauthenticated inbound")
	}
}

// Opt in to a live official release download and a loopback-only integration test.
func TestOfficialBox(t *testing.T) {
	if os.Getenv("GHE_TEST_OFFICIAL") != "1" {
		t.Skip("opt-in live test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	dir := t.TempDir()
	path, version, online, e := download(ctx, dir, "github", "")
	if e != nil || !online {
		t.Fatal(e, online)
	}
	t.Log("verified", version)
	crt, key := filepath.Join(dir, "test.crt"), filepath.Join(dir, "test.key")
	cmd := exec.Command("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=home.example", "-keyout", key, "-out", crt, "-days", "1")
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
	var nodes []Node
	for i, proto := range []string{"ss", "vmess", "vless", "trojan", "hysteria2"} {
		l := tcpListener(t)
		port := l.Addr().(*net.TCPAddr).Port
		l.Close()
		n := Node{ID: proto, Type: proto, Managed: true, TLS: true, Mode: "tcp", Bind: Port(10000 + i), Target: Port(port), STUN: "test.example:3478"}
		if proto == "hysteria2" {
			n.Mode = "udp"
		}
		credentials(&n)
		if e = n.validate(); e != nil {
			t.Fatal(e)
		}
		os.Symlink(crt, filepath.Join(dir, proto+".crt"))
		os.Symlink(key, filepath.Join(dir, proto+".key"))
		nodes = append(nodes, n)
	}
	cfg := boxConfig(nodes, dir)
	if out, err := boxCmd(ctx, path, "check", cfg).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	p, e := startBox(ctx, path, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer p.stop()
	for _, n := range nodes[:4] {
		c, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(int(n.Target)), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
}

func TestNativeTarget(t *testing.T) {
	var r release
	if err := json.Unmarshal(pinned, &r); err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][4]string{
		{"x86_64", "amd64", "", "amd64"}, {"x86_64", "386", "", "amd64"}, {"i686", "386", "", "386"},
		{"aarch64", "arm64", "", "arm64"}, {"aarch64", "arm", "7", "arm64"},
		{"armv7l", "arm", "6,softfloat", "armv7"}, {"armv6l", "arm", "6", "armv6"}, {"armv5tel", "arm", "5", "armv5"}, {"", "arm", "7,softfloat", "armv7"},
		{"mips", "mipsle", "", "mipsle-softfloat"}, {"mips", "mips", "", "mips-softfloat"},
		{"mips64", "mips64le", "", "mips64le-softfloat"}, {"mips64", "mips64", "", "mips64-softfloat"}, {"mips64", "mipsle", "", "mipsle-softfloat"},
		{"riscv64", "riscv64", "", "riscv64"}, {"loongarch64", "loong64", "", "loong64"},
	} {
		got := nativeTarget("linux", tc[0], tc[1], tc[2])
		if got != "linux-"+tc[3] {
			t.Fatalf("case %v got %s", tc, got)
		}
		if _, e := r.match(got); e != nil {
			t.Fatal(got, e)
		}
	}
}

type boxTransport func(*http.Request) (*http.Response, error)

func (f boxTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestManagedRollback(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "sing-box")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "initial")
	if e := os.WriteFile(path, []byte("#!/bin/sh\nif [ \"$1\" = check ]; then exit 0; fi\nexec sleep 20\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := installBox(dir, path, "v1.0.0"); e != nil {
		t.Fatal(e)
	}
	// Simulated next version passes config validation and fails on launch.
	data := []byte("#!/bin/sh\nif [ \"$1\" = check ]; then exit 0; fi\nexit 1\n")
	buf := new(bytes.Buffer)
	zip := gzip.NewWriter(buf)
	tw := tar.NewWriter(zip)
	name := "sing-box-1.0.1-" + platform()
	tw.WriteHeader(&tar.Header{Name: name + "/sing-box", Mode: 0755, Size: int64(len(data))})
	tw.Write(data)
	tw.Close()
	zip.Close()
	meta, _ := json.Marshal(release{Tag: "v1.0.1", Assets: []asset{{Name: name + ".tar.gz", Size: int64(buf.Len()), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(buf.Bytes()))}}})
	prev := http.DefaultTransport
	http.DefaultTransport = boxTransport(func(req *http.Request) (*http.Response, error) {
		b := meta
		if req.URL.Host == "ghproxy.net" {
			b = buf.Bytes()
		} else if req.URL.String() != releasesAPI {
			t.Error(req.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})
	defer func() { http.DefaultTransport = prev }()
	cfg := defaults()
	cfg.Box.Source = "cn"
	cfg.Nodes = []Node{{ID: "managed", Managed: true, Mode: "static", Target: 18000, IP: "example.org", Port: 8000, Password: token()}}
	if e := cfg.validate(); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := newApp(ctx, filepath.Join(base, "config.json"), cfg)
	defer func() { cancel(); <-a.boxDone }()
	until := time.Now().Add(9 * time.Second)
	for {
		status := a.status()["singbox"].(string)
		if strings.Contains(status, "运行中 v1.0.0") && strings.Contains(status, "失败") {
			break
		}
		if time.Now().After(until) {
			t.Fatal(status)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, tag := cached(dir); tag != "v1.0.0" {
		t.Fatal("lost last working version")
	}
	a.Lock()
	nodes := a.active()
	a.Unlock()
	if len(nodes) != 1 || nodes[0].Managed || nodes[0].Target != 0 {
		t.Fatal("unexpected subscription")
	}
	if e := a.change("", func(c *Config) error { c.Nodes = nil; return nil }); e != nil {
		t.Fatal(e)
	}
}

func TestStreamingInstall(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	payload := bytes.Repeat([]byte("binary"), 1024)
	if err := tw.WriteHeader(&tar.Header{Name: "demo/sing-box", Mode: 0755, Size: int64(len(payload))}); err != nil {
		t.Fatal(err)
	}
	tw.Write(payload)
	tw.Close()
	gz.Close()
	dir := t.TempDir()
	a := asset{Name: "demo.tar.gz", Size: int64(buf.Len()), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(buf.Bytes()))}
	for _, invalid := range [][]byte{buf.Bytes()[:buf.Len()-2], append(bytes.Clone(buf.Bytes()), '!')} {
		if _, e := unpackVerified(bytes.NewReader(invalid), dir, a); e == nil {
			t.Fatal("accepted invalid archive")
		}
	}
	bad := a
	bad.Digest = "sha256:" + strings.Repeat("0", 64)
	if _, e := unpackVerified(bytes.NewReader(buf.Bytes()), dir, bad); e == nil {
		t.Fatal("wrong digest")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal("partial files left behind")
	}
	path, e := unpackVerified(bytes.NewReader(buf.Bytes()), dir, a)
	if e != nil {
		t.Fatal(e)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatal("extra files")
	}
	if stat, e := os.Stat(path); e != nil || stat.Mode().Perm() != 0700 || stat.Size() != int64(len(payload)) {
		t.Fatal("wrong mode or size")
	}
}
