package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"
)

var version = "dev"

type serviceStatus struct {
	Firewall   firewallStatus    `json:"firewall"`
	LANIP      string            `json:"lan_ip"`
	Web        webInfo           `json:"web"`
	Deployment deploymentStatus  `json:"deployment"`
	Nodes      map[string]string `json:"nodes"`
	Cloud      string            `json:"cloud"`
	Singbox    string            `json:"singbox"`
	Platform   string            `json:"platform"`
}
type menu struct {
	first, forceWizard bool
	wizardSource       string
	path               string
	input              *bufio.Reader
	output             io.Writer
	terminal           bool
	client             *http.Client
	cfg                Config
	status             serviceStatus
	rev                string
	offline            error
	cancel, quit       bool
}

func localClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func menuCLI(path string, force bool) error {
	tty := term.IsTerminal(int(os.Stdin.Fd()))
	m := &menu{first: true, forceWizard: force, path: path, input: bufio.NewReader(os.Stdin), output: os.Stdout, terminal: tty, client: localClient()}
	if tty {
		fd := int(os.Stdin.Fd())
		st, e := term.GetState(fd)
		if e != nil {
			return e
		}
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		defer signal.Stop(sig)
		go func() { <-sig; term.Restore(fd, st); fmt.Println(); os.Exit(130) }()
	}
	return m.loop()
}
func (m *menu) say(f string, args ...any) { fmt.Fprintf(m.output, f+"\n", args...) }
func (m *menu) line(label, def string, secret bool) string {
	if m.cancel {
		return ""
	}
	if def != "" && !secret {
		label += " [" + def + "]"
	}
	fmt.Fprint(m.output, label+" › ")
	var s string
	var e error
	if secret && m.terminal {
		var b []byte
		b, e = term.ReadPassword(int(os.Stdin.Fd()))
		s = string(b)
		m.say("")
	} else {
		s, e = m.input.ReadString('\n')
		s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
	}
	if e != nil {
		m.cancel = true
		m.quit = true
		return ""
	}
	if !secret {
		s = strings.TrimSpace(s)
	}
	if s == "/q" {
		m.cancel = true
		return ""
	}
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		m.say("输入含控制字符，操作已取消。")
		m.cancel = true
		return ""
	}
	if s == "" {
		return def
	}
	return s
}
func (m *menu) choose(label string, def int, options ...string) int {
	if m.cancel {
		return 0
	}
	m.say("\n%s", label)
	for i, s := range options {
		m.say("  %d  %s", i+1, s)
	}
	m.say("  0  返回")
	for !m.cancel {
		d := ""
		if def > 0 {
			d = strconv.Itoa(def)
		}
		s := m.line("请选择", d, false)
		if s == "" || s == "0" {
			m.cancel = true
			return 0
		}
		if v, err := strconv.Atoi(s); err == nil && v > 0 && v <= len(options) {
			return v
		}
		m.say("请输入 0 到 %d。", len(options))
	}
	return 0
}
func (m *menu) confirm(label string) bool {
	s := strings.ToLower(m.line(label+" (y/N)", "", false))
	return !m.cancel && (s == "y" || s == "yes")
}
func (m *menu) port(label string, def Port) Port {
	for !m.cancel {
		d := ""
		if def > 0 {
			d = fmt.Sprint(def)
		}
		n, e := strconv.ParseUint(m.line(label, d, false), 10, 16)
		if e == nil && n > 0 {
			return Port(n)
		}
		if !m.cancel {
			m.say("请输入 1 到 65535 的端口。")
		}
	}
	return 0
}
func (m *menu) call(method, route string, payload, out any) error {
	if m.cancel {
		return nil
	}
	var body io.Reader
	if payload != nil {
		b, e := json.Marshal(payload)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	req, e := http.NewRequest(method, "http://"+m.cfg.adminAddr()+"/api/"+route, body)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.Admin)
	if method != "GET" {
		req.Header.Set("If-Match", m.rev)
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := m.client.Do(req)
	if e != nil {
		return errors.New("本机服务未连接，请到「服务管理」启动")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 204 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("HTTP %d · %s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	if route == "config" {
		m.rev = res.Header.Get("ETag")
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
	}
	return nil
}
func (m *menu) refresh() error {
	cfg, err := load(m.path)
	if err != nil {
		return fmt.Errorf("读取配置失败，请检查安装或运行 gohomeeasy init。%w", err)
	}
	m.cfg = cfg
	m.status = serviceStatus{}
	m.offline = m.call("GET", "status", nil, &m.status)
	if m.offline == nil {
		var current Config
		if err := m.call("GET", "config", nil, &current); err != nil {
			return err
		}
		current.Admin = cfg.Admin
		m.cfg = current
	}
	return nil
}
func (m *menu) change(method, route string, payload any) error {
	if m.cancel {
		return nil
	}
	if err := m.call(method, route, payload, nil); err != nil {
		return err
	}
	m.say("✓ 已提交。可在「诊断与连接测试」查看结果。")
	return nil
}
func (m *menu) loop() error {
	for !m.quit {
		m.cancel = false
		if err := m.refresh(); err != nil {
			return err
		}
		if m.first {
			m.first = false
			if m.offline == nil && m.terminal && os.Getenv("GHE_WELCOME") == "1" {
				m.webDetails()
				if m.status.Web.URL != "" {
					m.say("管理密钥（请私下保存）  %s\n可直接在浏览器登录，也可以在此继续配置。", m.cfg.Admin)
				}
			}
			if m.offline == nil && (m.forceWizard || m.cfg.needsSetup()) {
				if err := m.wizard(); err != nil {
					m.say("! %v", err)
				}
				continue
			}
		}
		m.say("\n━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n  GoHomeEasy  %s   ·   %s", version, platform())
		if m.offline != nil {
			m.say("  ! %v", m.offline)
		} else {
			m.say("  服务运行中  ·  %d 个节点  ·  云端 %s", len(m.cfg.Nodes), m.status.Cloud)
			m.say("  sing-box  %s", m.status.Singbox)
			if m.status.Firewall.Note != "" {
				m.say("  防火墙  %s", m.status.Firewall.Note)
			}
			if m.status.Web.URL != "" {
				m.say("  网页管理  %s", m.status.Web.URL)
			}
		}
		m.say("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		if len(m.cfg.Nodes) == 0 {
			m.say("  选 9 进入配置向导，或选 1 快速添加。")
		}
		m.say(`  1  快速配置回家节点
  2  节点管理          添加 / 编辑 / 删除
  3  设备设置          安装位置 / 转发 / sing-box
  4  云端上报          连接 / 同步 / 断开
  5  订阅链接与 Lucky  生成链接和通知模板
  6  诊断与连接测试    节点 / NAT / 本机订阅
  7  服务管理          启停 / 重启 / 开机启动
  8  网页管理与密钥    登录 / 查看 / 轮换
  9  配置向导          继续上次的设置
  0  退出
  回车接受方括号中的默认值，输入 /q 取消当前操作。`)
		choice := m.line("请选择", "", false)
		if choice == "0" || choice == "" && !m.cancel {
			return nil
		}
		if m.cancel {
			continue
		}
		if m.offline != nil && choice != "6" && choice != "7" && choice != "8" {
			m.say("%v", m.offline)
			continue
		}
		var err error
		switch choice {
		case "1":
			err = m.node(Node{}, true)
		case "2":
			err = m.nodes()
		case "3":
			err = m.deviceSettings()
		case "4":
			err = m.cloud()
		case "5":
			err = m.links()
		case "6":
			err = m.diagnostics()
		case "7":
			err = m.service()
		case "8":
			err = m.keys()
		case "9":
			err = m.wizard()
		default:
			m.say("请输入 0 到 9。")
			continue
		}
		if err != nil {
			m.say("! %v", err)
		}
		if !m.cancel && !m.quit {
			m.line("按回车返回主菜单", "", false)
		}
	}
	return nil
}
func (m *menu) pickNode(lucky bool) Node {
	var rows []string
	var list []Node
	for _, n := range m.cfg.Nodes {
		if lucky && n.Mode != "lucky" {
			continue
		}
		list = append(list, n)
		rows = append(rows, fmt.Sprintf("%s · %s · %s (%s)", n.Name, n.Type, n.Mode, n.ID))
	}
	if len(list) == 0 {
		m.say("没有符合条件的节点，请先添加。")
		return Node{}
	}
	i := m.choose("选择节点", 0, rows...)
	if i == 0 {
		return Node{}
	}
	return list[i-1]
}
func (m *menu) nodes() error {
	m.list()
	switch m.choose("节点管理", 0, "添加节点", "编辑节点", "删除节点") {
	case 1:
		return m.node(Node{}, false)
	case 2:
		if n := m.pickNode(false); n.ID != "" {
			return m.node(n, false)
		}
	case 3:
		if n := m.pickNode(false); n.ID != "" && m.confirm("删除「"+n.Name+"」并从订阅中移除？") {
			if n.Bind != 0 && n.Forward != "upnp" && n.Forward != "openwrt" {
				m.say("请同时清理节点 %s 的手动转发规则。", n.ID)
			}
			return m.change("DELETE", "node/"+n.ID, nil)
		}
	}
	return nil
}
func (m *menu) list() {
	if m.status.Firewall.Note != "" {
		m.say("防火墙 · %s", m.status.Firewall.Note)
	}
	for _, n := range m.cfg.Nodes {
		m.say("  %s (%s) · %s / %s · %s", n.Name, n.ID, n.Type, n.Mode, m.status.Nodes[n.ID])
	}
}
func choiceIndex(current string, opts []string) int {
	for i, v := range opts {
		if v == current {
			return i + 1
		}
	}
	return 1
}
func (m *menu) node(n Node, quick bool) error {
	editing := n.ID != ""
	if !editing {
		for i := 1; ; i++ {
			id := "home" + strconv.Itoa(i)
			if m.cfg.index(id) < 0 {
				n.ID = id
				n.Name = "家庭节点 " + strconv.Itoa(i)
				break
			}
		}
		n.Type = "ss"
		n.Managed = true
		n.Mode = "tcp"
	}
	if quick {
		m.say("将使用托管 sing-box 和 Shadowsocks，自动生成随机密码。")
	} else {
		if !editing {
			n.ID = m.line("节点 ID（回车沿用自动编号，保存后不能改）", n.ID, false)
			if m.cfg.index(n.ID) >= 0 {
				return errors.New("ID 已存在，请从编辑入口修改")
			}
		}
		which := 1
		if !n.Managed {
			which = 2
		}
		n.Managed = m.choose("家里有正在运行的代理吗？", which, "没有，交给 sing-box 自动运行", "已有代理，沿用原来的端口和密码或 UUID") == 1
		types := []string{"ss", "trojan", "vless", "vmess", "hysteria2"}
		i := m.choose("代理协议（已有服务请与原配置一致）", choiceIndex(n.Type, types), "Shadowsocks（SS，推荐，无需域名）", "Trojan（需要证书）", "VLESS（托管时需要证书）", "VMess", "Hysteria2（UDP，需要证书）")
		if i == 0 {
			return nil
		}
		if types[i-1] != n.Type {
			n.Password = ""
			n.UUID = ""
			n.TLS = true
		}
		n.Type = types[i-1]
	}
	n.Name = m.line("手机上显示的名称", n.Name, false)
	modes := []string{"tcp", "lucky", "static"}
	labels := []string{"自动获取外网地址（内置 TCP 穿透，推荐）", "已配置 Lucky，由 Lucky 发送地址", "手动填写可从外网访问的 IP 或域名和端口"}
	if n.Type == "hysteria2" {
		modes[0] = "udp"
		labels[0] = "自动获取外网地址（Hysteria2 使用 UDP）"
	}
	if n.Type == "ss" && !quick {
		modes = append(modes, "udp")
		labels = append(labels, "内置 UDP 穿透（仅用于 UDP 流量）")
	}
	i := m.choose("如何获取家里的外网地址？", choiceIndex(n.Mode, modes), labels...)
	if i == 0 {
		return nil
	}
	mode := modes[i-1]
	if n.Mode != mode {
		n.IP = ""
		n.Port = 0
	}
	n.Mode = mode
	if n.Mode == "static" {
		n.IP = m.line("外部访问用的域名或 IP", n.IP, false)
		if n.Port == 0 {
			n.Port = 8000
		}
		n.Port = m.port("外部访问端口", n.Port)
	}
	used := map[Port]bool{}
	for _, x := range m.cfg.Nodes {
		if x.ID != n.ID {
			used[x.Bind] = true
			used[x.Target] = true
		}
	}
	probe := n.Mode == "tcp" || n.Mode == "udp"
	if probe {
		if n.Bind == 0 {
			n.Bind = 18001
			for used[n.Bind] {
				n.Bind++
			}
		}
		if n.STUN == "" {
			n.STUN = "stun.nextcloud.com:3478"
		}
		n.Forward = m.cfg.forwardFor(n.ID)
		if !quick {
			n.STUN = m.line("探测外网地址的 STUN 服务器（通常回车即可）", n.STUN, false)
		}
		n.Bind = m.port("打洞端口（选空闲端口，不能和代理共用）", n.Bind)
	} else {
		n.Bind = 0
		n.Forward = ""
		n.STUN = ""
	}
	if n.Managed || probe {
		if n.Target == 0 {
			n.Target = 28001
			for used[n.Target] || n.Target == n.Bind {
				n.Target++
			}
			if !n.Managed {
				n.Target = 8000
			}
		}
		if !quick || !probe {
			if !n.Managed {
				m.say("例如 SS 已用 8000，这里就填 8000。打洞端口可另选 10000。")
			}
			n.Target = m.port("代理在本机监听的端口", n.Target)
		}
	}
	if !quick {
		if n.Type == "ss" {
			if n.Method == "" {
				n.Method = "chacha20-ietf-poly1305"
			}
			n.Method = m.line("SS 加密方式（已有服务请照原配置填写）", n.Method, false)
		}
		label := "密码"
		ptr := &n.Password
		if n.Type == "vless" || n.Type == "vmess" {
			label = "UUID"
			ptr = &n.UUID
			if n.Managed && n.Type == "vless" {
				n.TLS = true
			} else {
				d := 1
				if editing && !n.TLS {
					d = 2
				}
				n.TLS = m.choose("传输安全", d, "启用 TLS", "不启用 TLS") == 1
			}
		}
		if *ptr != "" {
			label += "（回车保留）"
		} else if n.Managed {
			label += "（回车自动生成）"
		}
		*ptr = m.line(label, *ptr, true)
		if n.Type == "trojan" || n.Type == "hysteria2" || n.TLS && n.Type != "ss" {
			n.SNI = m.line("证书域名 SNI", n.SNI, false)
		}
	}
	if m.cancel {
		return nil
	}
	prepareNode(&n)
	if err := n.validate(); err != nil {
		return err
	}
	if n.Managed && n.TLS {
		for _, ext := range []string{".crt", ".key"} {
			path := filepath.Join(filepath.Dir(m.path), n.ID+ext)
			if _, e := os.Stat(path); e != nil {
				return fmt.Errorf("先将证书链和私钥放在配置目录，缺少 %s。没有证书可选 SS", path)
			}
		}
	}
	m.say("\n即将保存  %s · %s · %s · %s", n.Name, n.ID, n.Type, n.Mode)
	if n.Managed {
		m.say("托管 sing-box · 下载源 %s · 代理端口 %d", m.cfg.Box.Source, n.Target)
	}
	if probe {
		if hint := n.forwardHint(m.status.LANIP); hint != "" {
			m.say("%s。只允许带认证的代理，切勿转发 SSH、管理页或文件共享。", hint)
			if n.Forward == "manual" {
				m.say("先在路由器保存这条规则，再确认节点。程序不会替你更改或验证手动规则。")
			}
		}
		m.say("%d 仅用于 STUN 打洞，数据由路由器直接交给代理 %d。代理不能只监听 127.0.0.1。", n.Bind, n.Target)
		if n.Managed {
			m.say("托管代理将监听所有 IPv4 接口，请确保防火墙阻止从公网直连代理原端口。")
		}
	} else if n.Managed {
		m.say("代理将监听所有 IPv4 接口，请检查防火墙。")
	}
	if m.cfg.Cloud.URL != "" {
		m.say("就绪后，节点凭据也将同步到已连接的云端。")
	}
	if !m.confirm("保存这个节点？") {
		return nil
	}
	if m.wizardSource != "" {
		if err := m.call("PUT", "setup", setupRequest{Node: &n, Source: m.wizardSource, Network: m.cfg.Network}, nil); err != nil {
			return err
		}
	} else if err := m.change("PUT", "node", n); err != nil {
		return err
	}
	if n.Forward == "openwrt" {
		m.say("OpenWrt 正在自动同步规则，编辑或删除时会清理程序创建的旧规则。")
	}
	if m.wizardSource != "" {
		return nil
	}
	if n.Mode == "lucky" {
		m.say("下一步选 5，复制 Lucky 通知模板并触发一次通知。")
	} else {
		m.say("下一步选 6 检查状态，选 4 配置云端，选 5 生成手机订阅。")
	}
	return nil
}

func (m *menu) chooseNetwork() string {
	current := m.cfg.Network
	device := 1
	if current == "manual" || current == "upnp" {
		device = 2
	}
	if current == "" && !m.status.Firewall.Available {
		device = 0
	}
	switch m.choose("GoHomeEasy 装在哪里？只需设置一次", device, "主路由器（负责家里上网）", "NAS 或其他内网 Linux 设备") {
	case 1:
		if !m.status.Firewall.Available {
			m.say("未检测到 OpenWrt 防火墙服务。请在主路由器手动转发到本机代理端口。")
			return "router"
		}
		i := m.choose("主路由器怎样转发端口？", choiceIndex(current, []string{"openwrt", "router"}), "OpenWrt 自动管理（标准 wan 区域，推荐）", "手动管理（已有转发规则或使用自定义区域）")
		return []string{"", "openwrt", "router"}[i]
	case 2:
		m.say("请在路由器上给这台设备固定一个局域网地址。")
		i := m.choose("主路由器怎样把连接交给这台设备？", choiceIndex(current, []string{"upnp", "manual"}), "通过 UPnP 自动申请（路由器已允许时选）", "手动设置端口转发（不支持或不想用 UPnP 时选）")
		return []string{"", "upnp", "manual"}[i]
	}
	return ""
}
func (m *menu) deviceSettings() error {
	names := map[string]string{"": "尚未统一设置，旧节点保留原规则，新节点默认手动转发", "openwrt": "主路由器 · OpenWrt 自动管理", "router": "主路由器 · 手动转发", "upnp": "NAS 或内网设备 · UPnP 自动转发", "manual": "NAS 或内网设备 · 手动转发"}
	m.say("当前设备设置 · %s", names[m.cfg.Network])
	switch m.choose("设备设置", 0, "安装位置和端口转发（所有内置穿透节点共用）", "sing-box 安装来源与版本更新") {
	case 1:
		value := m.chooseNetwork()
		if value == "" || m.cancel {
			return nil
		}
		m.say("将使用 %s。Lucky 和固定地址节点保持不变。", names[value])
		for _, n := range m.cfg.Nodes {
			if n.usesTraversal() && n.Forward != networkForward(value) {
				n.Forward = networkForward(value)
				m.say("  %s · %s", n.Name, n.forwardHint(m.status.LANIP))
			}
		}
		m.say("修改可能短暂断开连接。自动管理的旧规则会尝试清理，手动规则请自行核对。")
		if m.confirm("确认应用到本机所有内置穿透节点？") {
			return m.change("PUT", "network", networkRequest{Network: value})
		}
	case 2:
		return m.box()
	}
	return nil
}
func (m *menu) box() error {
	m.say("当前 %s · %s · %s", platform(), m.status.Singbox, m.cfg.Box.Source)
	if m.cfg.Box.Source == "system" {
		m.say("使用系统自带核心，更新由系统负责。")
	} else if m.cfg.Box.Manual {
		m.say("目前为手动更新。")
	} else {
		m.say("启动时及每天自动检查更新。")
	}
	b := m.cfg.Box
	options := []string{"从 GitHub 官方下载（推荐）", "从国内镜像 ghproxy.net 下载（GitHub 慢时选）"}
	if b.Source != "system" {
		update := "改成手动更新（只在你选择检查时更新）"
		if b.Manual {
			update = "改成自动更新（启动时和每天检查）"
		}
		options = append(options, update, "立即检查并重启代理", "使用系统已安装的 sing-box（节省空间）")
	}
	switch m.choose("sing-box 设置", 0, options...) {
	case 5:
		b.Source = "system"
	case 1:
		b.Source = "github"
	case 2:
		b.Source = "cn"
	case 3:
		b.Manual = !b.Manual
	case 4:
		if m.confirm("重载可能短暂断开，继续？") {
			return m.change("POST", "box/update", nil)
		}
		return nil
	default:
		return nil
	}
	return m.change("PUT", "box", b)
}
func (m *menu) cloud() error {
	m.say("云端状态 · %s", m.status.Cloud)
	if m.cfg.Cloud.URL != "" {
		m.say("上报到 %s", m.cfg.Cloud.URL)
	}
	switch m.choose("云端上报", 0, "连接或修改云端", "立即重新上报", "断开连接（保留云端数据）", "生成一对新的云端密钥", "自动部署 Cloudflare（API Token）", "自动部署 AWS（访问密钥）") {
	case 5:
		return m.provision("cf", true, true)
	case 6:
		return m.provision("aws", true, true)
	case 1:
		m.say("已有云端时填写自己的地址。首次部署可返回，选 4 → 5 或 4 → 6 自动开通。")
		u := m.line("自己的 HTTPS 地址", m.cfg.Cloud.URL, false)
		key := m.line("云端写入密钥 SECRET_KEY（不回显）", "", true)
		if m.cancel {
			return nil
		}
		if u == "" || key == "" {
			return errors.New("地址和写入密钥都要填写")
		}
		if m.confirm("确认将可用节点地址和代理凭据上报到 " + u + "？") {
			return m.change("PUT", "cloud", Cloud{URL: u, Key: key})
		}
	case 2:
		if m.cfg.Cloud.URL == "" {
			return errors.New("请先连接云端")
		}
		return m.change("POST", "sync", nil)
	case 4:
		if m.confirm("仅生成两把新密钥，不修改现有配置。请在私密环境查看并保存，继续？") {
			m.say("在自己的云端服务中分别保存以下两个机密值。\nSECRET_KEY  %s\nREAD_KEY    %s\n第一把给路由器上报，第二把给手机订阅。请保存到密码管理器。", token(), token())
		}
	case 3:
		if m.confirm("停止自动上报？") {
			return m.change("PUT", "cloud", Cloud{})
		}
	}
	return nil
}
func (m *menu) links() error {
	return m.link(m.choose("订阅与通知", 0, "给外面的手机生成云端订阅", "生成本机测试链接", "生成同机 Lucky 通知模板"))
}
func (m *menu) link(mode int) error {
	if mode == 0 {
		return nil
	}
	if mode == 3 {
		n := m.pickNode(true)
		if n.ID == "" || !m.confirm("将在屏幕显示写入密钥，确认？") {
			return nil
		}
		m.say("POST http://%s/\nContent-Type: application/json\nAuthorization: Bearer %s\n\n{\"id\":\"%s\",\"ip\":\"#{ip}\",\"port\":\"#{port}\"}", m.cfg.publicAddr(), m.cfg.Write, n.ID)
		return nil
	}
	u, key := "http://"+m.cfg.publicAddr()+"/", m.cfg.Read
	if mode == 1 {
		u = m.line("云端订阅地址", m.cfg.Cloud.URL, false)
		if u == m.cfg.Cloud.URL && m.cfg.Cloud.ReadKey != "" {
			key = m.cfg.Cloud.ReadKey
		} else {
			key = m.line("云端读取密钥 READ_KEY（仅本次使用）", "", true)
		}
		if m.cancel {
			return nil
		}
		parsed, e := url.Parse(u)
		if e != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || key == "" {
			return errors.New("请填写 HTTPS 地址和读取密钥")
		}
	} else {
		m.say("本机链接只能在后端所在设备测试，外面的手机不能直接使用。")
	}
	f := m.choose("客户端格式", 1, "Clash / Mihomo 代理集合（推荐）", "通用订阅 / Base64", "明文节点列表")
	if f == 0 || !m.confirm("链接和二维码中含密钥，确认显示？") {
		return nil
	}
	q := url.Values{"api_key": {key}, "format": {[]string{"", "clash", "base64", "raw"}[f]}}
	m.showSubscription(u + "?" + q.Encode())
	return nil
}
func (m *menu) diagnostics() error {
	switch m.choose("诊断与连接测试", 0, "一键检查配置、服务和本机订阅", "检测 NAT 类型", "查看每个节点的状态") {
	case 1:
		return m.doctor()
	case 2:
		server := m.line("检测服务器", defaultProbe, false)
		if !m.cancel {
			natCLI(server)
		}
	case 3:
		m.list()
		m.say("显示已映射后，请关闭手机 Wi-Fi 验证实际访问。")
	}
	return nil
}
func (m *menu) doctor() error {
	m.say("✓ 配置可读 · %s · %d 个节点", platform(), len(m.cfg.Nodes))
	if m.offline != nil {
		return m.offline
	}
	m.say("✓ 本机服务已响应\n  sing-box · %s\n  云端 · %s", m.status.Singbox, m.status.Cloud)
	m.list()
	for _, n := range m.cfg.Nodes {
		if n.Target == 0 || n.Mode == "udp" || n.Type == "hysteria2" {
			continue
		}
		c, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", n.Target), time.Second)
		if err != nil {
			m.say("! %s 的本机端口 %d 未响应，请检查代理是否已启动。", n.ID, n.Target)
		} else {
			c.Close()
			m.say("✓ %s 的本机 TCP 端口 %d 可连接", n.ID, n.Target)
		}
	}
	req, _ := http.NewRequest("GET", "http://"+m.cfg.publicAddr()+"/?format=raw", nil)
	req.Header.Set("Authorization", "Bearer "+m.cfg.Read)
	res, e := m.client.Do(req)
	if e != nil {
		return fmt.Errorf("请检查本机订阅服务 %s", m.cfg.publicAddr())
	}
	defer res.Body.Close()
	if res.StatusCode == 204 {
		return errors.New("订阅暂无节点。请添加节点，或检查 Lucky 通知、穿透状态与代理启动情况")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("本机订阅返回 HTTP %d，请检查读取密钥", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if e != nil {
		return e
	}
	m.say("✓ 本机订阅可读 · %d 个可用条目", bytes.Count(b, []byte("\n"))+1)
	m.say("最后请关闭手机 Wi-Fi，刷新订阅，访问家里设备的局域网地址。")
	return nil
}
func (m *menu) webDetails() {
	if w := m.status.Web; w.URL != "" {
		m.say("家庭网络管理页  %s\n首次连接请核对自签名证书 SHA-256\n%s", w.URL, w.Fingerprint)
	} else {
		m.say("仅允许本机管理 http://%s  %s", m.cfg.adminAddr(), w.Note)
	}
	m.say("本机订阅和 Lucky 通知  http://%s/", m.cfg.publicAddr())
}
func (m *menu) keys() error {
	m.webDetails()
	switch m.choose("网页管理与密钥", 0, "显示管理密钥", "显示本机订阅与通知密钥", "更换一把密钥") {
	case 1:
		if m.confirm("确认在屏幕显示管理密钥？") {
			m.say("%s", m.cfg.Admin)
		}
	case 2:
		if m.confirm("确认显示本机读取和写入密钥？") {
			m.say("Read  %s\nWrite %s", m.cfg.Read, m.cfg.Write)
		}
	case 3:
		i := m.choose("更换哪一把？", 0, "管理登录", "订阅读取", "Lucky 写入")
		if i == 0 {
			return nil
		}
		if m.confirm("旧密钥会立即失效，继续？") {
			return m.change("POST", "rotate/"+[]string{"", "admin", "read", "write"}[i], nil)
		}
	}
	return nil
}
func (m *menu) service() error {
	if m.path != "/etc/gohomeeasy/config.json" {
		return errors.New("自定义配置请通过对应的服务管理器操作")
	}
	i := m.choose("服务管理", 0, "启动服务", "重启服务", "停止服务", "开机自动启动", "关闭开机启动")
	if i == 0 {
		return nil
	}
	action := []string{"", "start", "restart", "stop", "enable", "disable"}[i]
	if !m.confirm("确认执行 " + action + " ？") {
		return nil
	}
	var cmd *exec.Cmd
	if _, err := os.Stat("/etc/init.d/gohomeeasy"); err == nil {
		cmd = exec.Command("/etc/init.d/gohomeeasy", action)
	} else if _, err := os.Stat("/run/systemd/system"); err == nil {
		cmd = exec.Command("systemctl", action, "gohomeeasy.service")
	} else {
		return errors.New("未发现已安装的系统服务")
	}
	cmd.Stdout = m.output
	cmd.Stderr = m.output
	if e := cmd.Run(); e != nil {
		return e
	}
	m.say("✓ 操作完成")
	return nil
}
