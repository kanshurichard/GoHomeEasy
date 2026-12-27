package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Only procd launches the privileged reconciler. There is no command or
// network socket. Its input is the fixed, validated configuration on disk.
const (
	routerConfig = "/etc/gohomeeasy/config.json"
	fwFile       = "/etc/config/firewall"
	fwSecret     = "/etc/gohomeeasy-fw.key"
	fwReport     = "/var/run/gohomeeasy-fw.json"
)

type firewallStatus struct {
	Available bool            `json:"available"`
	Ready     map[string]bool `json:"ready,omitempty"`
	Note      string          `json:"note,omitempty"`
}

func (n Node) fwKey() string {
	return ruleID(fmt.Sprintf("%s:%s:%d:%d", n.ID, n.Mode, n.Bind, n.Target))
}
func (s firewallStatus) allows(n Node) bool {
	return n.Forward != "openwrt" || s.Available && s.Ready[n.fwKey()]
}

func readFWStatus() firewallStatus {
	var s firewallStatus
	f, e := os.Open(fwReport)
	if e != nil {
		return s
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || time.Since(st.ModTime()) > 45*time.Second ||
		json.NewDecoder(io.LimitReader(f, 32768)).Decode(&s) != nil {
		return firewallStatus{}
	}
	return s
}

func (a *App) monitorFirewall() {
	if a.path != routerConfig {
		return
	}
	var last string
	for {
		s := readFWStatus()
		data, _ := json.Marshal(s)
		if string(data) != last {
			last = string(data)
			a.Lock()
			a.firewall = s
			a.signal()
			a.Unlock()
		}
		if !pause(a.ctx, 2*time.Second) {
			return
		}
	}
}

// Management cannot write the key. Sign the complete UCI stanza, including
// its section ID. A renamed or otherwise edited stanza belongs to the user.
func markRule(raw string, key []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(raw))
	return fmt.Sprintf("GoHomeEasy-%x", mac.Sum(nil)[:16])
}
func firewallBlock(n Node, key []byte) string {
	var b strings.Builder
	fmt.Fprintf(&b, "config redirect '%s'\n", ruleID(n.ID))
	for _, arg := range n.ruleOptions()[1:] {
		k, v, _ := strings.Cut(arg, "=")
		fmt.Fprintf(&b, "\toption %s '%s'\n", k, v)
	}
	raw := b.String()
	return raw + "\toption name '" + markRule(raw, key) + "'\n"
}

var fwHeader = regexp.MustCompile(`(?m)^[ \t]*config[ \t]+`)
var fwOwn = regexp.MustCompile(`^config redirect '(ghe_[a-f0-9]{16})'\n`)
var fwTag = regexp.MustCompile(`\toption name '(GoHomeEasy-[a-f0-9]{32})'\n$`)

func ownedBlock(block string, key []byte) string {
	h := fwOwn.FindStringSubmatch(block)
	tag := fwTag.FindStringSubmatch(block)
	if len(h) == 0 || len(tag) == 0 || len(key) != 64 {
		return ""
	}
	if !hmac.Equal([]byte(tag[1]), []byte(markRule(strings.TrimSuffix(block, tag[0]), key))) {
		return ""
	}
	return h[1]
}

// Keep every byte outside verified managed sections, including comments,
// unknown options, arbitrary user ordering and anonymous redirects.
func separateRules(src string, key []byte) (string, map[string]string, bool) {
	own := map[string]string{}
	var b strings.Builder
	changed := false
	pos := 0
	starts := fwHeader.FindAllStringIndex(src, -1)
	for i, start := range starts {
		end := len(src)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		block := strings.TrimRight(src[start[0]:end], "\n") + "\n"
		if !fwOwn.MatchString(block) {
			continue
		}
		name := ownedBlock(block, key)
		if name == "" || start[0]+len(block) > end {
			changed = true
			continue
		}
		own[name] = block
		b.WriteString(src[pos:start[0]])
		pos = start[0] + len(block)
	}
	b.WriteString(src[pos:])
	return b.String(), own, changed
}

type fwSections map[string]map[string]string

func parseSections(show string) fwSections {
	sections := fwSections{}
	for _, line := range strings.Split(show, "\n") {
		if !strings.HasPrefix(line, "firewall.") {
			continue
		}
		left, v, ok := strings.Cut(strings.TrimPrefix(line, "firewall."), "=")
		if !ok {
			continue
		}
		id, k, _ := strings.Cut(left, ".")
		if sections[id] == nil {
			sections[id] = map[string]string{}
		}
		sections[id][k] = strings.Trim(v, "'")
	}
	return sections
}
func overlaps(port Port, v string) bool {
	if v == "" {
		return true
	}
	for _, item := range strings.Fields(strings.ReplaceAll(strings.ReplaceAll(v, "'", ""), ",", " ")) {
		l, h, rng := strings.Cut(strings.ReplaceAll(item, ":", "-"), "-")
		low, e := strconv.Atoi(l)
		if e != nil {
			return true
		}
		high := low
		if rng {
			high, e = strconv.Atoi(h)
			if e != nil {
				return true
			}
		}
		if int(port) >= low && int(port) <= high {
			return true
		}
	}
	return false
}

func (s fwSections) conflict(n Node) bool {
	for id, v := range s {
		if id == ruleID(n.ID) {
			return true
		}
		if v["enabled"] == "0" || v["family"] == "ipv6" || (v["src"] != "" && v["src"] != "wan" && v["src"] != "*") {
			continue
		}
		if p := v["proto"]; p != "" && p != "all" && p != "*" && !strings.Contains(p, n.Mode) && !strings.Contains(p, "tcpudp") && !(p == "6" && n.Mode == "tcp") && !(p == "17" && n.Mode == "udp") {
			continue
		}
		switch v[""] {
		case "redirect":
			if !strings.EqualFold(v["target"], "SNAT") && overlaps(n.Bind, v["src_dport"]) {
				return true
			}
		case "rule":
			if v["dest_port"] != "" && v["dest"] == "" && overlaps(n.Bind, v["dest_port"]) {
				return true
			}
		}
	}
	return false
}

func planRules(src, show string, nodes []Node, key []byte) (string, firewallStatus) {
	base, own, edited := separateRules(src, key)
	sections := parseSections(show)
	wan := false
	for id, v := range sections {
		if v[""] == "zone" && v["name"] == "wan" {
			wan = true
		}
		if own[id] != "" {
			delete(sections, id)
		}
	}
	s := firewallStatus{Available: true, Ready: map[string]bool{}}
	if edited {
		s.Note = "已保留无法确认归属或被手动改过的规则，请核对路由器防火墙。"
	}
	desired := map[string]string{}
	var additions strings.Builder
	for _, n := range nodes {
		if n.Forward != "openwrt" || !n.Direct {
			continue
		}
		if !wan || sections.conflict(n) {
			s.Note = "未找到 wan 区域或与现有规则冲突，已保留原规则。请检查端口或选择手动管理。"
			continue
		}
		desired[ruleID(n.ID)] = firewallBlock(n, key)
		additions.WriteString(desired[ruleID(n.ID)])
		s.Ready[n.fwKey()] = true
	}
	// UCI can insert blank lines or reorder sections on commit. Avoid rewriting flash.
	if maps.Equal(own, desired) {
		return src, s
	}
	if additions.Len() != 0 && !strings.HasSuffix(base, "\n") {
		base += "\n"
	}
	return base + additions.String(), s
}

func runFW(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root"}
	cmd.WaitDelay = time.Second
	b, e := cmd.Output()
	return string(b), e
}
func checkClean() error {
	if pending, e := runFW(uciPath, "changes", "firewall"); e != nil || strings.TrimSpace(pending) != "" {
		return errors.New("防火墙有待提交的修改或 UCI 不可用，稍后自动重试")
	}
	return nil
}
func reloadFW() error {
	if _, e := os.Stat("/sbin/fw4"); e == nil {
		if _, e = runFW("/sbin/fw4", "check"); e != nil {
			return errors.New("fw4 配置检查失败")
		}
	}
	if _, e := runFW(fwPath, "reload"); e != nil {
		return errors.New("防火墙重新加载失败")
	}
	return nil
}

// Stage in the same filesystem, fsync, and refuse to replace a file that
// changed after the snapshot. All writers in this package take the same lock.
func replaceFW(path string, old, next []byte, mode os.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".ghe-fw-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(next); e == nil {
		e = f.Chmod(mode)
	}
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	locked, e := os.Open(path)
	if e != nil {
		return e
	}
	defer locked.Close()
	if unix.Flock(int(locked.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		return errors.New("防火墙忙，稍后重试")
	}
	now, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(old, now) {
		return errors.New("防火墙配置已变化，未覆盖其他修改")
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

func applyFW(path string, before, after []byte, mode os.FileMode, clean, reload func() error) error {
	pending := path + ".ghe-pending"
	if bytes.Equal(before, after) {
		if _, e := os.Stat(pending); errors.Is(e, os.ErrNotExist) {
			return nil
		}
	} else {
		if e := clean(); e != nil {
			return e
		}
		if e := writePrivate(pending, []byte("reload\n")); e != nil {
			return e
		}
		if e := replaceFW(path, before, after, mode); e != nil {
			return e
		}
	}
	if e := reload(); e != nil {
		if !bytes.Equal(before, after) && replaceFW(path, after, before, mode) == nil && reload() == nil {
			os.Remove(pending)
			return fmt.Errorf("%w，已回滚，稍后重试", e)
		}
		return fmt.Errorf("%w，请核对防火墙，稍后重试", e)
	}
	return os.Remove(pending)
}

func syncFW(nodes []Node) (firewallStatus, error) {
	var empty firewallStatus
	st, e := os.Lstat(fwFile)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 {
		return empty, errors.New("无法读取常规防火墙文件")
	}
	f, e := os.Open(fwFile)
	if e != nil {
		return empty, e
	}
	defer f.Close()
	before, e := io.ReadAll(f)
	if e != nil {
		return empty, e
	}
	key, e := os.ReadFile(fwSecret)
	if errors.Is(e, os.ErrNotExist) {
		if len(nodes) == 0 && !bytes.Contains(before, []byte("config redirect 'ghe_")) {
			return firewallStatus{Available: true}, nil
		}
		key = []byte(token())
		if e = writePrivate(fwSecret, key); e != nil {
			return empty, e
		}
	} else if e != nil || len(key) != 64 {
		return empty, errors.New("无法读取规则归属标记，原规则已保留")
	}
	if e = checkClean(); e != nil {
		return empty, e
	}
	show, e := runFW(uciPath, "show", "firewall")
	if e != nil {
		return empty, errors.New("无法核对 UCI 防火墙规则")
	}
	after, status := planRules(string(before), show, nodes, key)
	if e = applyFW(fwFile, before, []byte(after), st.Mode().Perm(), checkClean, reloadFW); e != nil {
		return empty, e
	}
	return status, nil
}

// Never follow a symlink or wait on a FIFO in the app-owned configuration
// directory. Decode a bounded snapshot and validate all IDs and ports again.
func firewallNodes(path string) ([]Node, error) {
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("配置文件不可用")
	}
	var c Config
	if decode(io.LimitReader(f, 1<<20), &c) != nil || c.validate() != nil {
		return nil, errors.New("配置无法验证")
	}
	var nodes []Node
	for _, n := range c.Nodes {
		if n.Forward == "openwrt" && n.Direct {
			nodes = append(nodes, n)
		}
	}
	return nodes, nil
}

// The managed inbound runs under the same dedicated account as the config
// owner. Do not install a redirect to a failed start or a different service.
type listenerKey struct {
	mode string
	port Port
}
type listenerState struct{ managed, busy bool }

func readListeners(table io.Reader, mode, uid string, ports map[listenerKey]listenerState) error {
	sc := bufio.NewScanner(table)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 8 || !(mode == "tcp" && f[3] == "0A" || mode == "udp" && f[3] == "07") {
			continue
		}
		ip, raw, ok := strings.Cut(f[1], ":")
		port, e := strconv.ParseUint(raw, 16, 16)
		if !ok || e != nil {
			continue
		}
		k := listenerKey{mode, Port(port)}
		desired, needed := ports[k]
		if !needed {
			continue
		}
		desired.managed = desired.managed || (ip == "00000000" || ip == "00000000000000000000000000000000") && uid == f[7] && uid != "0"
		desired.busy = true
		ports[k] = desired
	}
	return sc.Err()
}

func readyRules(nodes []Node, uid string) ([]Node, string, error) {
	if len(nodes) == 0 {
		return nil, "", nil
	}
	ports := map[listenerKey]listenerState{}
	modes := map[string]bool{}
	for _, n := range nodes {
		ports[listenerKey{n.Mode, n.Bind}] = listenerState{}
		ports[listenerKey{n.Mode, n.Target}] = listenerState{}
		modes[n.Mode] = true
	}
	for mode := range modes {
		for _, suffix := range []string{"", "6"} {
			f, e := os.Open("/proc/net/" + mode + suffix)
			if suffix == "6" && os.IsNotExist(e) {
				continue
			}
			if e != nil {
				return nil, "", e
			}
			e = readListeners(f, mode, uid, ports)
			f.Close()
			if e != nil {
				return nil, "", e
			}
		}
	}
	ready, note := filterReady(nodes, ports)
	return ready, note, nil
}
func filterReady(nodes []Node, ports map[listenerKey]listenerState) ([]Node, string) {
	var out []Node
	var note string
	for _, n := range nodes {
		if ports[listenerKey{n.Mode, n.Bind}].busy {
			note = "打洞端口已被其他服务占用，未自动转发。"
			continue
		}
		if n.Managed && !ports[listenerKey{n.Mode, n.Target}].managed {
			note = "等待托管代理在目标端口启动，暂不开放该端口。"
			continue
		}
		out = append(out, n)
	}
	return out, note
}

func firewallWorker(cleanup bool) error {
	if !canRedirect() {
		return errors.New("仅支持 OpenWrt 本机防火墙")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	guard, e := lock(fwReport)
	for i := 0; cleanup && e != nil && i < 35; i++ {
		if !pause(ctx, time.Second) {
			return ctx.Err()
		}
		guard, e = lock(fwReport)
	}
	if e != nil {
		return e
	}
	defer guard.Close()
	defer os.Remove(fwReport)
	if cleanup {
		s, e := syncFW(nil)
		if s.Note != "" {
			fmt.Println(s.Note)
		}
		return e
	}
	var cfg, fw os.FileInfo
	var next time.Time
	for ctx.Err() == nil {
		a, _ := os.Lstat(routerConfig)
		b, _ := os.Lstat(fwFile)
		if a == nil || b == nil || cfg == nil || fw == nil || !os.SameFile(cfg, a) || !os.SameFile(fw, b) || cfg.ModTime() != a.ModTime() || fw.ModTime() != b.ModTime() || time.Now().After(next) {
			nodes, err := firewallNodes(routerConfig)
			s := firewallStatus{Available: true}
			note := ""
			if err == nil {
				if a == nil {
					err = errors.New("配置正在更新")
				} else {
					nodes, note, err = readyRules(nodes, fmt.Sprint(a.Sys().(*syscall.Stat_t).Uid))
				}
			}
			if err == nil {
				s, err = syncFW(nodes)
				s.Note += note
			}
			if err != nil {
				s = firewallStatus{Available: true, Note: "防火墙未同步，稍后重试。" + err.Error()}
			}
			data, _ := json.Marshal(s)
			if writePrivate(fwReport, data) == nil {
				os.Chmod(fwReport, 0644)
			}
			cfg, fw = a, b
			next = time.Now().Add(15 * time.Second)
			if note != "" {
				next = time.Now().Add(4 * time.Second)
			}
		}
		pause(ctx, 2*time.Second)
	}
	return nil
}
