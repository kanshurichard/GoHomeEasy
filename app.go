package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type Cloud struct {
	ReadKey string `json:"read_key,omitempty"`
	URL     string `json:"url"`
	Key     string `json:"key"`
}
type Config struct {
	Network   string      `json:"network,omitempty"`
	AdminPort Port        `json:"admin_port,omitempty"`
	SubPort   Port        `json:"sub_port,omitempty"`
	Setup     string      `json:"setup,omitempty"`
	Box       BoxSettings `json:"box"`
	Admin     string      `json:"admin,omitempty"`
	Read      string      `json:"read"`
	Write     string      `json:"write"`
	Cloud     Cloud       `json:"cloud"`
	Nodes     []Node      `json:"nodes"`
}

func token() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func defaults() Config {
	return Config{Box: BoxSettings{Source: "github"}, Admin: token(), Read: token(), Write: token(), Nodes: []Node{}}
}
func (c *Config) validate() error {
	if c.Network != "" && !validNetwork(c.Network) {
		return errors.New("设备转发设置无效")
	}
	if c.Box.Source == "" {
		c.Box.Source = "github"
	}
	if c.Box.Source != "github" && c.Box.Source != "cn" && c.Box.Source != "system" {
		return errors.New("请选择 github、cn 或 system")
	}
	if len(c.Admin) < 32 || len(c.Read) < 32 || len(c.Write) < 32 || c.Read == c.Write || c.Admin == c.Read || c.Admin == c.Write {
		return errors.New("需要三个独立的随机密钥")
	}
	if c.Cloud.ReadKey != "" && (c.Cloud.URL == "" || !clean(c.Cloud.ReadKey, 512) || c.Cloud.Key == c.Cloud.ReadKey) {
		return errors.New("云端读取密钥无效")
	}
	if c.Cloud.URL != "" || c.Cloud.Key != "" {
		u, e := url.Parse(c.Cloud.URL)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(c.Cloud.URL) > 2048 || len(c.Cloud.Key) < 16 || len(c.Cloud.Key) > 512 || !clean(c.Cloud.Key, 512) {
			return errors.New("请填写 HTTPS 上报地址和至少 16 位的云端写入密钥")
		}
	}
	if len(c.Nodes) > 64 {
		return errors.New("最多 64 个节点")
	}
	if (c.AdminPort != 0 && c.AdminPort != 8788 && (c.AdminPort < 18788 || c.AdminPort > 18826 || c.AdminPort%2 != 0)) || (c.SubPort != 0 && c.SubPort != 8787 && (c.SubPort < 18787 || c.SubPort > 18825 || c.SubPort%2 != 1)) {
		return errors.New("管理或订阅端口无效")
	}
	ids, names, ports := map[string]bool{}, map[string]bool{}, map[Port]bool{8787: true, 8788: true}
	if c.AdminPort != 0 {
		ports[c.AdminPort] = true
	}
	if c.SubPort != 0 {
		ports[c.SubPort] = true
	}
	for i := range c.Nodes {
		n := &c.Nodes[i]
		if e := n.validate(); e != nil {
			return e
		}
		if ids[n.ID] || names[n.Name] {
			return errors.New("节点 ID 或名称重复")
		}
		ids[n.ID] = true
		names[n.Name] = true
		if n.Bind != 0 {
			if ports[n.Bind] {
				return errors.New("转发端口冲突")
			}
			ports[n.Bind] = true
		}
	}
	managed := map[Port]bool{}
	for _, n := range c.Nodes {
		if n.Managed {
			if managed[n.Target] {
				return errors.New("托管服务端口重复")
			}
			managed[n.Target] = true
		}
	}
	for _, n := range c.Nodes {
		if !n.Managed && managed[n.Target] {
			return errors.New("该端口由托管服务使用")
		}
		if ports[n.Target] {
			return errors.New("目标不能是管理、订阅或转发端口")
		}
	}
	return nil
}
func save(path string, c Config) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".ghe-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	e = enc.Encode(c)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func load(path string) (Config, error) {
	var c Config
	f, e := os.Open(path)
	if e != nil {
		return c, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || info.Mode().Perm()&0077 != 0 {
		return c, errors.New("配置文件权限需为 0600")
	}
	if e = decode(f, &c); e != nil {
		return c, e
	}
	return c, c.validate()
}
func decode(r io.Reader, v any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("JSON 格式、字段或端口无效")
	}
	return nil
}
func (c *Config) index(id string) int {
	return slices.IndexFunc(c.Nodes, func(n Node) bool { return n.ID == id })
}
func (c *Config) upsert(n Node) {
	if i := c.index(n.ID); i >= 0 {
		c.Nodes[i] = n
	} else {
		c.Nodes = append(c.Nodes, n)
	}
}

// A Lucky update may change an endpoint, never a local listening port,
// forwarding target, or an administrator-managed static/STUN node.
func (c *Config) lucky(n Node) error {
	if n.Managed {
		return errors.New("Lucky 无权创建托管服务")
	}
	if n.ID == "" {
		n.ID = "default"
	}
	if !hostOK(n.IP) || n.Port == 0 {
		return errors.New("需要 ip 和 port")
	}
	i := c.index(n.ID)
	if i >= 0 {
		old := c.Nodes[i]
		if old.Mode != "lucky" {
			return errors.New("该节点不由 Lucky 管理")
		}
		if old.Managed || n.Password == "" && n.UUID == "" {
			old.IP = n.IP
			old.Port = n.Port
			n = old
		}
	}
	n.Mode = "lucky"
	c.upsert(n)
	return nil
}

type worker struct {
	node   Node
	cancel context.CancelFunc
	state  mapping
}
type App struct {
	firewall                    firewallStatus
	web                         webInfo
	deployment                  deploymentStatus
	boxWake, boxUpdate, boxDone chan struct{}
	boxStatus                   string
	running                     [32]byte
	probes                      sync.WaitGroup
	sync.Mutex
	ctx        context.Context
	path       string
	cfg        Config
	jobs       map[string]*worker
	wake       chan struct{}
	syncStatus string
	rev        string
}

func newApp(ctx context.Context, path string, c Config) *App {
	a := &App{boxWake: make(chan struct{}, 1), boxUpdate: make(chan struct{}, 1), boxDone: make(chan struct{}), ctx: ctx, path: path, cfg: c, jobs: map[string]*worker{}, wake: make(chan struct{}, 1), rev: token()}
	if path == routerConfig {
		a.firewall = readFWStatus()
	}
	a.Lock()
	a.reconcile()
	a.Unlock()
	go a.monitorFirewall()
	go a.uploader()
	go a.manageBox()
	return a
}
func (a *App) signal() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}
func (a *App) reconcile() {
	select {
	case a.boxWake <- struct{}{}:
	default:
	}
	a.reconcileProbes()
	if a.cfg.Cloud.URL == "" {
		a.syncStatus = "未配置"
	} else {
		a.syncStatus = "等待同步"
	}
	a.signal()
}
func (a *App) boxReady() bool {
	base, _ := filepath.Abs(filepath.Dir(a.path))
	return a.running == sha256.Sum256(boxConfig(a.cfg.Nodes, base))
}
func (a *App) reconcileProbes() {
	ready := a.boxReady()
	for id, w := range a.jobs {
		i := a.cfg.index(id)
		if w.node.Managed && !ready || i < 0 || a.cfg.Nodes[i] != w.node {
			w.cancel()
			delete(a.jobs, id)
		}
	}
	for _, n := range a.cfg.Nodes {
		if a.ctx.Err() != nil || n.pendingDirect() || n.Managed && !ready || n.Bind == 0 || a.jobs[n.ID] != nil {
			continue
		}
		ctx, cancel := context.WithCancel(a.ctx)
		w := &worker{node: n, cancel: cancel}
		a.jobs[n.ID] = w
		a.probes.Add(1)
		go func() {
			defer a.probes.Done()
			traverse(ctx, n, func(m mapping) {
				a.Lock()
				defer a.Unlock()
				if a.jobs[n.ID] == w && w.state != m {
					changed := w.state.IP != m.IP || w.state.Port != m.Port
					w.state = m
					if changed {
						a.signal()
					}
				}
			})
		}()
	}
}
func (a *App) change(rev string, mutate func(*Config) error) error {
	a.Lock()
	defer a.Unlock()
	if rev != "" && rev != a.rev {
		return errors.New("配置已变化，请刷新后再编辑")
	}
	c := a.cfg
	c.Nodes = slices.Clone(c.Nodes)
	if e := mutate(&c); e != nil {
		return e
	}
	if e := c.validate(); e != nil {
		return e
	}
	same := c.Box == a.cfg.Box && c.Cloud == a.cfg.Cloud && c.Admin == a.cfg.Admin && c.Read == a.cfg.Read && c.Write == a.cfg.Write && slices.Equal(c.Nodes, a.cfg.Nodes)
	if same && c.Setup == a.cfg.Setup && c.Network == a.cfg.Network {
		return nil
	}
	if e := save(a.path, c); e != nil {
		return errors.New("无法保存配置")
	}
	a.cfg = c
	a.rev = token()
	if !same {
		a.reconcile()
	}
	return nil
}

// Caller holds a.Lock. Never send local ports or STUN settings to the cloud.
func (a *App) active() []Node {
	nodes := []Node{}
	ready := a.boxReady()
	for _, n := range a.cfg.Nodes {
		if !a.firewall.allows(n) || n.Managed && !ready {
			continue
		}
		n.Managed = false
		if w := a.jobs[n.ID]; w != nil {
			n.IP = w.state.IP
			n.Port = w.state.Port
		}
		if n.IP == "" {
			continue
		}
		n.Direct = false
		n.Forward = ""
		n.STUN = ""
		n.Bind = 0
		n.Target = 0
		nodes = append(nodes, n)
	}
	return nodes
}
func push(ctx context.Context, c Cloud, nodes []Node) error {
	b, _ := json.Marshal(map[string]any{"nodes": nodes})
	req, e := http.NewRequestWithContext(ctx, "POST", c.URL, bytes.NewReader(b))
	if e != nil {
		return errors.New("上报地址无效")
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return errors.New("连接失败，请检查网络、时钟与 CA 证书")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("云端 HTTP %d", res.StatusCode)
	}
	var ack struct {
		Count *int `json:"count"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&ack) != nil || ack.Count == nil || *ack.Count != len(nodes) {
		return errors.New("云端未确认节点数，请升级脚本")
	}
	return nil
}
func (a *App) uploader() {
	var retry <-chan time.Time
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-a.wake:
		case <-retry:
		}
		retry = nil
		if !pause(a.ctx, 1500*time.Millisecond) {
			return
		}
		a.Lock()
		select {
		case <-a.wake:
		default:
		}
		cloud, nodes := a.cfg.Cloud, a.active()
		a.Unlock()
		if cloud.URL == "" {
			continue
		}
		e := push(a.ctx, cloud, nodes)
		a.Lock()
		if cloud == a.cfg.Cloud {
			if e != nil {
				a.syncStatus = e.Error() + "，30 秒后重试"
				retry = time.After(30 * time.Second)
			} else {
				a.syncStatus = fmt.Sprintf("已同步 %d 个节点 · %s", len(nodes), time.Now().Format("15:04:05"))
			}
		}
		a.Unlock()
	}
}
