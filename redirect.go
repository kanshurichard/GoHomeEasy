package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// The CLI and web UI save the same constrained intent. Only the procd
// firewall process can install an OpenWrt redirect.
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

	i := c.index(id)
	if i < 0 {
		return errors.New("未找到节点")
	}
	n := c.Nodes[i]
	if n.Bind == 0 || n.Forward != "" && n.Forward != "openwrt" || n.pendingDirect() {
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
	case len(args) == 2 && (args[1] == "--apply" || args[1] == "--remove"):
		if !readFWStatus().Available {
			return errors.New("OpenWrt 防火墙服务未就绪")
		}
		m := menu{cfg: c, client: localClient(), output: os.Stdout}
		var current Config
		if err := m.call("GET", "config", nil, &current); err != nil {
			return err
		}
		if i := current.index(id); i < 0 || current.Nodes[i] != n {
			return errors.New("节点已变化，请重新预览")
		}
		n.Forward = "router"
		if args[1] == "--apply" {
			n.Forward = "openwrt"
		}
		if err := m.call("PUT", "node", n, nil); err != nil {
			return err
		}
		fmt.Println("已保存防火墙设置。请用 gohomeeasy status 查看同步结果。")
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
