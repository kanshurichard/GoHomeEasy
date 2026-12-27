package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type BoxSettings struct {
	Source string `json:"source"`
	Manual bool   `json:"manual"`
}

func prepareNode(n *Node) {
	n.Direct = n.Mode == "tcp" || n.Mode == "udp"
	credentials(n)
}
func credentials(n *Node) {
	if !n.Managed {
		return
	}
	if n.Type == "vless" || n.Type == "vmess" {
		if n.UUID == "" {
			b := make([]byte, 16)
			rand.Read(b)
			b[6] = b[6]&15 | 64
			b[8] = b[8]&63 | 128
			n.UUID = fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
		}
	} else if n.Password == "" {
		size := 32
		if n.Method == "2022-blake3-aes-128-gcm" {
			size = 16
		}
		b := make([]byte, size)
		rand.Read(b)
		n.Password = base64.StdEncoding.EncodeToString(b)
	}
}
func boxConfig(nodes []Node, dir string) []byte {
	var in []map[string]any
	for _, n := range nodes {
		if !n.Managed {
			continue
		}
		addr := "127.0.0.1"
		if n.Bind == 0 || n.Direct {
			addr = "0.0.0.0"
		}
		p := map[string]any{"type": n.Type, "tag": "home-" + n.ID, "listen": addr, "listen_port": n.Target}
		switch n.Type {
		case "ss":
			p["type"] = "shadowsocks"
			p["method"] = n.Method
			p["password"] = n.Password
			if n.Bind != 0 {
				p["network"] = n.Mode
			}
		case "vmess", "vless":
			p["users"] = []map[string]string{{"uuid": n.UUID}}
		case "trojan", "hysteria2":
			p["users"] = []map[string]string{{"password": n.Password}}
		}
		if n.TLS {
			p["tls"] = map[string]any{"enabled": true, "certificate_path": filepath.Join(dir, n.ID+".crt"), "key_path": filepath.Join(dir, n.ID+".key")}
		}
		in = append(in, p)
	}
	if len(in) == 0 {
		return nil
	}
	cfg := map[string]any{
		"log": map[string]any{"disabled": true}, "inbounds": in, "outbounds": []map[string]string{{"type": "direct"}},
		"route": map[string]any{"rules": []map[string]any{
			{"ip_cidr": []string{"127.0.0.0/8", "::1/128", "169.254.0.0/16", "fe80::/10"}, "action": "reject"},
		}},
	}
	b, _ := json.Marshal(cfg)
	return b
}

type process struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func (p *process) stop() {
	if p == nil {
		return
	}
	p.cmd.Process.Signal(os.Interrupt)
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		p.cmd.Process.Kill()
		<-p.done
	}
}
func boxCmd(ctx context.Context, bin, action string, b []byte) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, action, "-c", "stdin")
	cmd.Stdin = bytes.NewReader(b)
	cmd.Dir = filepath.Dir(bin)
	return cmd
}
func startBox(ctx context.Context, bin string, b []byte) (*process, error) {
	p := &process{cmd: boxCmd(ctx, bin, "run", b), done: make(chan struct{})}
	if e := p.cmd.Start(); e != nil {
		return nil, e
	}
	go func() { p.cmd.Wait(); close(p.done) }()
	select {
	case <-p.done:
		return nil, errors.New("启动失败，请检查端口和证书")
	case <-time.After(1200 * time.Millisecond):
		return p, nil
	}
}
func (a *App) boxState(status string, b []byte) {
	a.Lock()
	defer a.Unlock()
	a.boxStatus = status
	hash := sha256.Sum256(b)
	if a.running != hash {
		a.running = hash
		a.reconcileProbes()
		a.signal()
	}
}

type downloaded struct {
	path, tag string
	online    bool
	err       error
}

// Only documented system locations are allowed. Never execute a path supplied by the web UI.
func systemBox() string {
	for _, path := range []string{"/usr/bin/sing-box", "/usr/local/bin/sing-box"} {
		if info, e := os.Stat(path); e == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 && info.Mode().Perm()&0022 == 0 {
			return path
		}
	}
	return ""
}

func (a *App) manageBox() {
	defer close(a.boxDone)
	base, _ := filepath.Abs(filepath.Dir(a.path))
	dir := filepath.Join(base, "sing-box")
	var bin, version string
	var p *process
	var current []byte
	var retry, check <-chan time.Time
	var exited <-chan struct{}
	var pending <-chan downloaded
	var cancel context.CancelFunc
	var last BoxSettings
	var note string
	first := true
	reload := false
	defer func() {
		p.stop()
		if cancel != nil {
			cancel()
			if pending != nil {
				d := <-pending
				if d.path != "" {
					os.Remove(d.path)
				}
			}
		}
	}()
	for {
		var candidate downloaded
		force, refresh := false, false
		select {
		case <-a.ctx.Done():
			return
		case <-a.boxWake:
		case <-a.boxUpdate:
			force = true
			reload = true
		case <-retry:
			retry = nil
		case <-check:
			check = nil
			refresh = true
		case <-exited:
			p = nil
			exited = nil
			current = nil
			a.boxState("sing-box 意外退出，10 秒后重试", nil)
			retry = time.After(10 * time.Second)
			continue
		case candidate = <-pending:
			pending = nil
			cancel()
			cancel = nil
		}
		a.Lock()
		settings := a.cfg.Box
		desired := boxConfig(a.cfg.Nodes, base)
		a.Unlock()
		if len(desired) == 0 || settings.Source != last.Source {
			if cancel != nil {
				cancel()
				d := <-pending
				if d.path != "" {
					os.Remove(d.path)
				}
				pending = nil
				cancel = nil
			}
			if candidate.path != "" {
				os.Remove(candidate.path)
			}
			candidate = downloaded{}
		}
		if len(desired) == 0 {
			p.stop()
			p = nil
			current = nil
			exited = nil
			check = nil
			retry = nil
			first = true
			last = settings
			note = ""
			a.boxState("未启用", nil)
			continue
		}
		if e := os.MkdirAll(dir, 0700); e != nil {
			a.boxState("无法创建 sing-box 目录", nil)
			continue
		}
		usingSystem := settings.Source == "system"
		if first || (last.Source == "system") != usingSystem {
			if usingSystem {
				bin, version = systemBox(), "系统版"
			} else {
				bin, version = cached(dir)
			}
			reload = true
			check = nil
		}
		if usingSystem && bin == "" {
			bin = systemBox()
			if bin == "" {
				p.stop()
				p = nil
				current = nil
				exited = nil
				a.boxState("未找到可执行的 /usr/bin/sing-box 或 /usr/local/bin/sing-box，请先安装或改用官方下载", nil)
				retry = time.After(time.Minute)
				last = settings
				first = false
				continue
			}
		}
		if first || settings != last {
			note = ""
			refresh = true
			if settings.Manual {
				check = nil
			}
		}
		first = false
		last = settings
		if usingSystem {
			note = " · 由系统更新"
		}
		if candidate.err != nil {
			reload = false
			note = " · " + candidate.err.Error()
			if !settings.Manual || bin == "" {
				check = time.After(15 * time.Minute)
			}
		} else if candidate.tag != "" {
			if !candidate.online {
				note = " · GitHub API 不可用，使用内置清单，未确认最新版"
			} else {
				note = " · 已检查更新"
			}
			if !settings.Manual {
				check = time.After(24 * time.Hour)
			}
		}
		if !usingSystem && pending == nil && (force || refresh && !settings.Manual || bin == "" && candidate.err == nil && candidate.path == "") {
			ctx, stop := context.WithCancel(a.ctx)
			cancel = stop
			result := make(chan downloaded, 1)
			pending = result
			go func(prior, source string) {
				path, tag, online, err := download(ctx, dir, source, prior)
				result <- downloaded{path, tag, online, err}
			}(version, settings.Source)
			note = " · 正在检查或下载官方稳定版"
		}
		next := bin
		if candidate.path != "" {
			next = candidate.path
		}
		if next == "" {
			p.stop()
			p = nil
			current = nil
			exited = nil
			a.boxState("尚未安装"+note, nil)
			continue
		}
		if p == nil || !bytes.Equal(desired, current) || candidate.path != "" || reload && (usingSystem || candidate.tag != "" || refresh) {
			reload = false
			ctx, stop := context.WithTimeout(a.ctx, 20*time.Second)
			err := boxCmd(ctx, next, "check", desired).Run()
			stop()
			if err == nil {
				a.boxState("正在启动", nil)
				p.stop()
				p = nil
				exited = nil
				p, err = startBox(a.ctx, next, desired)
				if err == nil && candidate.path != "" {
					var installed string
					installed, err = installBox(dir, next, candidate.tag)
					if err == nil {
						if bin != "" && bin != installed && filepath.Dir(bin) == dir {
							os.Remove(bin)
						}
						bin, version = installed, candidate.tag
					} else {
						p.stop()
						p = nil
					}
				}
			}
			if candidate.path != "" {
				os.Remove(candidate.path)
			}
			if err != nil {
				note = " · 配置或启动失败，请检查证书、加密方式、端口及存储空间"
				if candidate.path != "" && bin != "" && p == nil {
					p, _ = startBox(a.ctx, bin, desired)
					if p != nil {
						current = desired
					}
				}
				if p == nil || !bytes.Equal(desired, current) {
					p.stop()
					p = nil
					current = nil
					exited = nil
					a.boxState("未运行"+note, nil)
					retry = time.After(time.Minute)
					continue
				}
			} else {
				current = desired
			}
			if p != nil {
				exited = p.done
			}
		}
		if p != nil {
			a.boxState("运行中 "+version+note, current)
		}
	}
}
