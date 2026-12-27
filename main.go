package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

const adminAddr = "127.0.0.1:8788"
const publicAddr = "127.0.0.1:8787"
const usage = `gohomeeasy [-config /etc/gohomeeasy/config.json] COMMAND
  menu                 打开交互式管理菜单，首次进入向导
  wizard               继续配置向导
  doctor               检查本机服务、代理和订阅
  version              显示版本
  init                 创建配置与随机密钥
  serve                前台运行（端口占用时自动避让）
  web auto|IP|off      设置局域网 HTTPS 管理地址，重启服务生效
  keys                 显示本机密钥
  platform             显示本机 sing-box 下载架构，无需启动服务
  nat [host:port]      检测 UDP NAT 类型，无需启动服务
  redirect ID [--apply|--remove|--nft 网卡名]  预览或管理 OpenWrt 重定向，生成 Linux 规则
  status | list        映射状态与云端同步结果
  put < node.json      新建或替换单个节点
  delete ID            删除节点
  cloud < cloud.json   设置云端上报，用 {"url":"","key":""} 停用
  deploy cf|aws [--apply]  预览云端部署，--apply 新建资源并连接
  sync                 立即重新上报
  box github|cn|system [manual]  设置下载源，默认自动更新
  box update            检查更新并重载托管服务
  rotate admin|read|write  轮换指定密钥`

func main() {
	flag.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	path := flag.String("config", "/etc/gohomeeasy/config.json", "configuration path")
	flag.Parse()
	if err := run(*path, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func lock(path string) (*os.File, error) {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("配置已在使用")
	}
	return f, nil
}
func run(path string, args []string) error {
	if len(args) == 0 && term.IsTerminal(int(os.Stdin.Fd())) {
		return menuCLI(path, false)
	}
	if len(args) == 0 || args[0] == "help" {
		fmt.Println(usage)
		return nil
	}
	cmd := args[0]
	if cmd == "firewall-watch" || cmd == "firewall-clean" {
		if path != routerConfig || len(args) != 1 {
			return errors.New(usage)
		}
		return firewallWorker(cmd == "firewall-clean")
	}
	switch cmd {
	case "web":
		if len(args) != 2 {
			return errors.New(usage)
		}
		return configureWeb(path, args[1])
	case "version":
		fmt.Println(version)
		return nil
	case "wizard":
		return menuCLI(path, true)
	case "menu":
		return menuCLI(path, false)
	case "deploy":
		if len(args) < 2 || len(args) > 3 || len(args) == 3 && args[2] != "--apply" {
			return errors.New(usage)
		}
		m := &menu{path: path, output: os.Stdout, client: localClient()}
		if len(args) == 3 {
			if e := m.refresh(); e != nil {
				return e
			}
		}
		return m.provision(args[1], false, len(args) == 3)
	case "doctor":
		m := &menu{path: path, output: os.Stdout, client: localClient()}
		if e := m.refresh(); e != nil {
			return e
		}
		return m.doctor()
	}
	if cmd == "platform" {
		fmt.Println(platform())
		return nil
	}
	if cmd == "nat" {
		server := defaultProbe
		if len(args) > 2 {
			return errors.New(usage)
		}
		if len(args) == 2 {
			server = args[1]
		}
		natCLI(server)
		return nil
	}
	if cmd == "init" || cmd == "serve" {
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return e
		}
		f, e := lock(path)
		if e != nil {
			return e
		}
		defer f.Close()
		if cmd == "init" {
			if _, e = os.Lstat(path); !os.IsNotExist(e) {
				return errors.New("配置已存在或不可访问")
			}
			if e = save(path, defaults()); e != nil {
				return e
			}
			cmd = "keys"
		}
	}
	c, e := load(path)
	if e != nil {
		return e
	}
	switch cmd {
	case "redirect":
		return redirectCLI(c, args[1:])
	case "keys":
		fmt.Printf("Admin: %s\nRead:  %s\nWrite: %s\n", c.Admin, c.Read, c.Write)
		return nil
	case "serve":
		return serve(path, c)
	}
	method, route := "GET", "status"
	var body io.Reader
	switch cmd {
	case "status", "list":
	case "box":
		if len(args) == 2 && args[1] == "update" {
			method, route = "POST", "box/update"
			break
		}
		if len(args) < 2 || len(args) > 3 || len(args) == 3 && args[2] != "manual" || args[1] != "github" && args[1] != "cn" && args[1] != "system" {
			return errors.New(usage)
		}
		method, route = "PUT", "box"
		body = bytes.NewBufferString(fmt.Sprintf(`{"source":"%s","manual":%t}`, args[1], len(args) == 3))
	case "put", "cloud":
		method = "PUT"
		route = "node"
		if cmd == "cloud" {
			route = "cloud"
		}
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 16385))
		if err != nil || len(b) > 16384 {
			return errors.New("输入无效或超过 16 KiB")
		}
		body = bytes.NewReader(b)
	case "delete", "rotate":
		if len(args) != 2 || !idPattern.MatchString(args[1]) {
			return errors.New(usage)
		}
		method, route = "DELETE", "node/"+args[1]
		if cmd == "rotate" {
			method, route = "POST", "rotate/"+args[1]
		}
	case "sync":
		method, route = "POST", "sync"
	default:
		return errors.New(usage)
	}
	req, e := http.NewRequest(method, "http://"+c.adminAddr()+"/api/"+route, body)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+c.Admin)
	client := localClient()
	res, e := client.Do(req)
	if e != nil {
		return errors.New("管理服务不可用，请先运行 serve")
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 65536))
	if e != nil {
		return e
	}
	if res.StatusCode != 200 && res.StatusCode != 204 {
		return fmt.Errorf("HTTP %d %s", res.StatusCode, b)
	}
	if len(b) > 0 {
		fmt.Print(string(b))
	} else {
		fmt.Println("OK")
	}
	return nil
}
func server(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
}
func serve(path string, c Config) error {
	var lan netip.Prefix
	var note string
	data, _ := os.ReadFile(path + ".lan")
	ip := strings.TrimSpace(string(data))
	if ip != "" && ip != "off" {
		lan = pickLAN(lanNetworks(), ip, "")
		if !lan.IsValid() {
			note = "未找到已设置的家庭网络地址，暂时只允许本机管理"
		}
	}
	admin, external, port, e := reserve(c, true, lan)
	if e != nil && lan.IsValid() {
		note = "局域网端口不可用，暂时只允许本机管理"
		admin, external, port, e = reserve(c, true, netip.Prefix{})
	}
	if e != nil {
		return e
	}
	defer admin.Close()
	if external != nil {
		defer external.Close()
	}
	public, _, sub, e := reserve(c, false, netip.Prefix{})
	if e != nil {
		return e
	}
	defer public.Close()
	if c.AdminPort != port || c.SubPort != sub {
		c.AdminPort = port
		c.SubPort = sub
		if e = save(path, c); e != nil {
			return e
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	a := newApp(ctx, path, c)
	defer func() {
		stop()
		<-a.boxDone
		// Wait for in-flight reconciliation before joining lease cleanup.
		a.Lock()
		a.Unlock()
		a.probes.Wait()
	}()
	a.web.Note = note
	if external != nil {
		if srv := a.serveLAN(ctx, external, lan); srv != nil {
			defer srv.Close()
		}
	}
	errors := make(chan error, 2)
	s1, s2 := server(a.admin()), server(a.public())
	go func() { errors <- s1.Serve(admin) }()
	go func() { errors <- s2.Serve(public) }()
	fmt.Println("GoHomeEasy · http://" + c.adminAddr())
	select {
	case <-ctx.Done():
	case err := <-errors:
		return err
	}
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s1.Shutdown(timeout)
	return s2.Shutdown(timeout)
}
