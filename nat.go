package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultProbe = "stun.voipgate.com:3478"

type natResult struct {
	Server     string `json:"server"`
	Type       string `json:"type"`
	Mapping    string `json:"mapping"`
	Filtering  string `json:"filtering"`
	Confidence string `json:"confidence"`
	Local      string `json:"local"`
	Public     string `json:"public"`
	Other      string `json:"other"`
	Firewall   string `json:"firewall"`
	Advice     string `json:"advice"`
}
type endpoint = netip.AddrPort
type probeLog func(string, ...any)
type probeFunc func(dst, expected endpoint, flags byte) (endpoint, endpoint, error)

var timeoutErr = errors.New("等待 STUN 回复超时")
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func external(a netip.Addr) bool {
	return a.Is4() && a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a) && a.As4()[0] != 0
}

// Called only after mapped has validated the full attribute framing.
func alternate(b []byte) endpoint {
	var alt endpoint
	for b = b[20:]; len(b) > 0; {
		typ, n := be.Uint16(b), int(be.Uint16(b[2:]))
		if n == 8 && b[5] == 1 && (typ == 0x802c || typ == 5) {
			alt = netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[8:12])), be.Uint16(b[6:]))
			if typ == 0x802c {
				return alt
			}
		}
		b = b[4+((n+3)&^3):]
	}
	return alt
}
func exchange(ctx context.Context, c *net.UDPConn, log probeLog) probeFunc {
	return func(dst, expected endpoint, flags byte) (endpoint, endpoint, error) {
		req := binding()
		if flags != 0 {
			req = append(req, 0, 3, 0, 4, 0, 0, 0, flags)
			be.PutUint16(req[2:], 8)
		}
		buf := make([]byte, 2048)
		for attempt := 1; attempt <= 2; attempt++ {
			if ctx.Err() != nil {
				return endpoint{}, endpoint{}, ctx.Err()
			}
			if _, err := c.WriteToUDPAddrPort(req, dst); err != nil {
				return endpoint{}, endpoint{}, err
			}
			c.SetReadDeadline(time.Now().Add(time.Duration(attempt) * 900 * time.Millisecond))
			for {
				size, src, err := c.ReadFromUDPAddrPort(buf)
				if err != nil {
					if errors.Is(err, os.ErrDeadlineExceeded) {
						log("第 %d 次等待 %s 回复超时", attempt, expected)
						break
					}
					return endpoint{}, endpoint{}, err
				}
				if size < 20 || !bytes.Equal(buf[4:20], req[4:20]) {
					continue
				}
				if src != expected {
					return endpoint{}, endpoint{}, errors.New("回包来源与请求不符，服务器可能忽略了 CHANGE-REQUEST")
				}
				m, err := mapped(buf[:size], req)
				if err != nil {
					return endpoint{}, endpoint{}, err
				}
				addr := netip.AddrPortFrom(netip.MustParseAddr(m.IP), uint16(m.Port))
				log("%s 回复，映射为 %s", src, addr)
				return addr, alternate(buf[:size]), nil
			}
		}
		return endpoint{}, endpoint{}, timeoutErr
	}
}
func detect(ctx context.Context, server string, log probeLog) natResult {
	r := natResult{Server: server, Type: "未确定", Mapping: "未确定", Filtering: "未确定", Confidence: "低", Firewall: "未发现足够证据判定防火墙行为", Advice: "请检查 UDP 出站、DNS 或更换支持 RFC 5780 的 STUN 服务器。"}
	host, p, e := net.SplitHostPort(server)
	port, err := strconv.ParseUint(p, 10, 16)
	if e != nil || err != nil || port == 0 || !hostOK(host) {
		r.Advice = "请填写 STUN 服务器 host:port"
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, 28*time.Second)
	defer cancel()
	log("解析 %s，检测 UDP / IPv4", server)
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if e != nil || len(ips) == 0 || !external(ips[0].Unmap()) {
		log("未解析到可用公网 IPv4 地址")
		return r
	}
	main := netip.AddrPortFrom(ips[0].Unmap(), uint16(port))
	route, e := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(main))
	if e != nil {
		return r
	}
	local := route.LocalAddr().(*net.UDPAddr)
	route.Close()
	local.Port = 0
	c, e := net.ListenUDP("udp4", local)
	if e != nil {
		return r
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	src := c.LocalAddr().(*net.UDPAddr).AddrPort()
	r.Local = src.String()
	log("固定本机地址 %s，主服务器 %s", src, main)
	return classify(r, main, exchange(ctx, c, log), log, func(targets []endpoint) (string, bool) {
		f, e := os.Open("/proc/net/nf_conntrack")
		if e != nil {
			return "连接跟踪表不可读，无法排除本机 SNAT 或防火墙干扰", false
		}
		defer f.Close()
		return inspectNAT(io.LimitReader(f, 4<<20), src, targets)
	})
}

// Read only tuples for the current socket. Never export unrelated flows.
func inspectNAT(reader io.Reader, local endpoint, targets []endpoint) (string, bool) {
	seen := map[endpoint]string{}
	scan := bufio.NewScanner(reader)
	for scan.Scan() {
		line := scan.Text()
		if !strings.Contains(line, "udp") || !strings.Contains(line, "sport="+strconv.Itoa(int(local.Port()))+" ") {
			continue
		}
		var ips, ports []string
		for _, field := range strings.Fields(line) {
			k, v, _ := strings.Cut(field, "=")
			switch k {
			case "src", "dst":
				ips = append(ips, v)
			case "sport", "dport":
				ports = append(ports, v)
			}
		}
		if len(ips) != 4 || len(ports) != 4 || ips[0] != local.Addr().String() || ports[0] != strconv.Itoa(int(local.Port())) {
			continue
		}
		for _, d := range targets {
			if d.String() == ips[1]+":"+ports[1] {
				seen[d] = ips[3] + ":" + ports[3]
			}
		}
	}
	var first string
	for _, translated := range seen {
		if first != "" && translated != first {
			return "本机连接跟踪显示不同目的地使用了不同源地址或端口，疑似本机 SNAT / 多 WAN 导致假 NAT4", true
		}
		first = translated
	}
	if len(seen) < len(targets) {
		return "连接跟踪记录不足，无法排除本机防火墙或 SNAT 干扰", false
	}
	return "本机连接跟踪未见按目标改变源端点，仍需核对上级路由与入站规则", false
}
func classify(r natResult, main endpoint, probe probeFunc, log probeLog, inspect func([]endpoint) (string, bool)) natResult {
	a, other, e := probe(main, main, 0)
	if e != nil {
		log("主服务器检测失败，%v", e)
		return r
	}
	r.Public = a.String()
	if !external(a.Addr()) {
		r.Advice = "返回的映射不是公网地址，请检查上级路由。"
		return r
	}
	if !external(other.Addr()) || other.Port() == 0 || other.Addr() == main.Addr() || other.Port() == main.Port() {
		r.Advice = "缺少有效的 OTHER-ADDRESS，无法分型。请换用支持行为检测的服务器。"
		return r
	}
	r.Other = other.String()
	b := netip.AddrPortFrom(other.Addr(), main.Port())
	ap := netip.AddrPortFrom(main.Addr(), other.Port())
	// Test filtering BEFORE sending to alternate endpoints, to avoid opening pinholes.
	log("过滤测试 · 请求更换回复 IP 和端口")
	_, _, f := probe(main, other, 6)
	switch {
	case f == nil:
		r.Filtering = "端点独立过滤"
	case errors.Is(f, timeoutErr):
		log("过滤测试 · 仅更换回复端口")
		_, _, f = probe(main, ap, 2)
		if f == nil {
			r.Filtering = "地址依赖过滤"
		} else if errors.Is(f, timeoutErr) {
			r.Filtering = "地址和端口依赖过滤（推测）"
		}
	}
	if f != nil && !errors.Is(f, timeoutErr) {
		log("过滤测试未完成，%v", f)
	}
	log("映射测试 · 同一套接字直连备用 IP、备用端口，再回测主地址")
	fail := "备用端点或主地址复测失败。请检查防火墙、UDP 丢包和服务器支持情况。超时不能判为 NAT4。"
	r.Advice = fail
	targets := []endpoint{main, b, other, ap}
	observed := []endpoint{a}
	for _, dst := range targets[1:] {
		m, _, err := probe(dst, dst, 0)
		if err != nil {
			log("直连 %s 失败，%v", dst, err)
			return r
		}
		observed = append(observed, m)
	}
	// A stable different mapping to the same endpoints is required for NAT4.
	changed := false
	for _, v := range observed[1:] {
		if v != a {
			changed = true
		}
	}
	for i, dst := range targets {
		if i > 0 && !changed {
			break
		}
		m, _, err := probe(dst, dst, 0)
		if err != nil {
			return r
		}
		if m != observed[i] || m.Addr() != a.Addr() {
			r.Advice = "公网 IP 不一致或映射漂移，可能切换了出口。请固定单一 WAN 后复测，暂不判 NAT4。"
			return r
		}
	}
	var rewrite bool
	r.Firewall, rewrite = inspect(targets)
	log("%s", r.Firewall)
	if changed {
		r.Mapping = "地址和端口依赖映射"
		if observed[1] == observed[2] && observed[3] == a {
			r.Mapping = "地址依赖映射"
		}
		if rewrite {
			r.Type = "疑似假 NAT4"
			r.Advice = "先检查本机防火墙的 SNAT、端口随机化和多 WAN 策略，固定出口后复测。请勿关闭整机防火墙。"
			return r
		}
		r.Type = "NAT4（对称型）"
		r.Confidence = "高（当前路径）"
		r.Advice = "当前 UDP 路径无法通过本工具的固定 STUN 映射穿透。请检查路由器 SNAT 和多 WAN 策略，在上级路由或另一台设备复测以排除假 NAT4。"
		return r
	}
	r.Mapping = "端点独立映射"
	r.Confidence = "中"
	switch r.Filtering {
	case "端点独立过滤":
		r.Type = "NAT1（全锥型）"
		r.Confidence = "高"
	case "地址依赖过滤":
		r.Type = "NAT2（地址限制锥型）"
	case "地址和端口依赖过滤（推测）":
		r.Type = "NAT3（端口限制锥型）"
	default:
		r.Confidence = "低"
		r.Advice = "映射稳定，但服务器未正确执行换源请求。请更换服务器确认过滤行为。"
		return r
	}
	r.Advice = "可以尝试穿透，仍需用外网实际连接验证。"
	if r.Type != "NAT1（全锥型）" {
		r.Advice += " 换源回包可能被路由器防火墙过滤，受限网络可能需要双向打洞。"
	}
	if r.Local == r.Public {
		r.Advice += " 本机与映射地址相同，未观察到地址转换。"
	}
	return r
}
func natCLI(server string) {
	r := detect(context.Background(), server, func(f string, args ...any) { fmt.Printf(f+"\n", args...) })
	fmt.Printf("\n%s · 可信度 %s\n服务器 %s · 备用 %s\n本机 %s · 映射 %s\n%s · %s\n%s\n%s\n", r.Type, r.Confidence, r.Server, r.Other, r.Local, r.Public, r.Mapping, r.Filtering, r.Firewall, r.Advice)
}
func natHandler() http.HandlerFunc {
	busy := make(chan struct{}, 1)
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			http.Error(w, "正在检测，请稍后重试", 429)
			return
		}
		var input struct {
			Server string `json:"server"`
		}
		if decode(r.Body, &input) != nil {
			http.Error(w, "无效请求", 400)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		controller := http.NewResponseController(w)
		controller.SetWriteDeadline(time.Now().Add(35 * time.Second))
		encoder := json.NewEncoder(w)
		result := detect(r.Context(), input.Server, func(f string, args ...any) {
			encoder.Encode(map[string]string{"log": fmt.Sprintf(f, args...)})
			controller.Flush()
		})
		encoder.Encode(map[string]natResult{"result": result})
	}
}
