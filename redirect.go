package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Only the local CLI can install a persistent OpenWrt redirect. The web
// process and sing-box need no privileges to administer the firewall.
func ruleID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return fmt.Sprintf("ghe_%x", sum[:8])
}

func (n Node) ruleOptions() []string {
	return []string{"name=GoHomeEasy-" + n.ID, "family=ipv4", "src=wan", "proto=" + n.Mode,
		fmt.Sprintf("src_dport=%d", n.Bind), fmt.Sprintf("dest_port=%d", n.Target), "target=DNAT", "reflection=0"}
}

func (n Node) openWrtPreview() string {
	var b strings.Builder
	fmt.Fprintf(&b, "config redirect '%s'\n", ruleID(n.ID))
	for _, arg := range n.ruleOptions() {
		key, value, _ := strings.Cut(arg, "=")
		fmt.Fprintf(&b, "    option %s '%s'\n", key, value)
	}
	return b.String()
}

var deviceName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,14}$`)

// Emit a separate IPv4 table, restricted to packets for this host arriving
// on the specified interface. Never flush the host ruleset or open INPUT.
func (n Node) nftRule(device string) (string, error) {
	if !deviceName.MatchString(device) {
		return "", errors.New("请提供实际的 WAN 网卡名")
	}
	name := ruleID(n.ID)
	return fmt.Sprintf(`create table ip %s
add chain ip %s inbound { type nat hook prerouting priority dstnat - 1; policy accept; }
add rule ip %s inbound iifname "%s" fib daddr type local %s dport %d counter redirect to :%d
`, name, name, name, device, n.Mode, n.Bind, n.Target), nil
}

func redirectCLI(c Config, args []string) error {
	if len(args) < 1 || !idPattern.MatchString(args[0]) {
		return errors.New(usage)
	}
	id := args[0]
	if len(args) == 2 && args[1] == "--remove" {
		return changeRedirect(Node{ID: id}, true)
	}
	i := c.index(id)
	if i < 0 {
		return errors.New("未找到节点")
	}
	n := c.Nodes[i]
	if n.Bind == 0 || n.Forward != "" || n.pendingDirect() {
		return errors.New("仅支持已确认使用主路由器防火墙的内置穿透节点")
	}
	switch {
	case len(args) == 1:
		fmt.Print(n.openWrtPreview())
		fmt.Printf("请核对 WAN 区域、协议、端口和现有规则。确认后以 root 执行 gohomeeasy redirect %s --apply。删除用 --remove。\n", id)
	case len(args) == 3 && args[1] == "--nft":
		rule, err := n.nftRule(args[2])
		if err != nil {
			return err
		}
		fmt.Print(rule)
	case len(args) == 2 && args[1] == "--apply":
		return changeRedirect(n, false)
	default:
		return errors.New(usage)
	}
	return nil
}

const uciPath = "/sbin/uci"
const fwPath = "/etc/init.d/firewall"

func canRedirect() bool {
	if os.Geteuid() != 0 {
		return false
	}
	for _, p := range []string{uciPath, fwPath} {
		if info, e := os.Stat(p); e != nil || info.Mode()&0111 == 0 {
			return false
		}
	}
	return true
}

func changeRedirect(n Node, remove bool) error {
	if !canRedirect() {
		return errors.New("自动应用需要在 OpenWrt 本机以 root 运行，其他 Linux 请使用 --nft 生成规则")
	}
	section := "firewall." + ruleID(n.ID)
	uci := func(args ...string) (string, error) {
		data, err := exec.Command(uciPath, args...).Output()
		return strings.TrimSpace(string(data)), err
	}
	if staged, e := uci("changes", "firewall"); e != nil || staged != "" {
		return errors.New("请先处理已有的防火墙改动")
	}
	existing, err := uci("show", "firewall")
	if err != nil {
		return errors.New("无法读取防火墙配置")
	}
	// Use one named section. Never overwrite somebody else's rule.
	found := strings.Contains("\n"+existing, "\n"+section+"=")
	if remove {
		name, e := uci("-q", "get", section+".name")
		kind, _ := uci("-q", "get", section)
		if e != nil || !found || kind != "redirect" || name != "GoHomeEasy-"+n.ID {
			return errors.New("没有匹配的 GoHomeEasy 规则")
		}
		_, err = uci("delete", section)
	} else {
		if n.Target < 1024 || n.Target == 5000 || n.Target == 5001 {
			return errors.New("自动配置需要独立的高位代理端口，请避开管理服务")
		}
		if found {
			return errors.New("该节点已有规则，更新前请核对并用 --remove 删除旧规则")
		}
		_, err = uci("set", section+"=redirect")
		for _, arg := range n.ruleOptions() {
			if err != nil {
				break
			}
			_, err = uci("set", section+"."+arg)
		}
	}
	if err == nil {
		if _, e := os.Stat("/sbin/fw4"); e == nil {
			err = exec.Command("/sbin/fw4", "check").Run()
		}
	}
	if err == nil {
		_, err = uci("commit", "firewall")
	}
	if err != nil {
		_, _ = uci("revert", section)
		return errors.New("防火墙规则检查或保存失败，请检查配置")
	}
	if err = exec.Command(fwPath, "reload").Run(); err != nil {
		return errors.New("已保存规则，但防火墙重新加载失败，请检查 OpenWrt 日志")
	}
	fmt.Println("OpenWrt 已重新加载防火墙，请检查规则并用手机流量验证。")
	return nil
}
