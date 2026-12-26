package main

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"testing"
)

func TestNATTypes(t *testing.T) {
	main := netip.MustParseAddrPort("192.0.2.1:3478")
	alt := netip.MustParseAddrPort("192.0.2.2:3479")
	public := netip.MustParseAddrPort("203.0.113.1:7000")
	cases := map[string]string{"open": "NAT1", "limited": "NAT2", "restricted": "NAT3", "symmetric": "NAT4", "local rewrite": "疑似假 NAT4", "blocked": "未确定", "multiple WAN": "未确定", "missing other": "未确定", "drift": "未确定", "ignored change": "未确定"}
	for scenario, want := range cases {
		t.Run(scenario, func(t *testing.T) {
			visitedAlt := false
			calls := 0
			fake := func(dst, expected endpoint, flags byte) (endpoint, endpoint, error) {
				calls++
				if flags != 0 {
					if visitedAlt || dst != main || flags == 6 && expected != alt || flags == 2 && expected.Port() != alt.Port() {
						t.Fatal("invalid filter sequence")
					}
					if scenario == "ignored change" {
						return endpoint{}, endpoint{}, badReply
					}
					if scenario != "open" && !(scenario == "limited" && flags == 2) {
						return endpoint{}, endpoint{}, timeoutErr
					}
				}
				if scenario == "missing other" {
					return public, endpoint{}, nil
				}
				if dst != main {
					visitedAlt = true
					switch scenario {
					case "blocked":
						return endpoint{}, endpoint{}, timeoutErr
					case "multiple WAN":
						return netip.MustParseAddrPort("203.0.113.2:7000"), alt, nil
					case "symmetric", "local rewrite":
						return netip.MustParseAddrPort("203.0.113.1:7111"), alt, nil
					}
				} else if scenario == "drift" && calls > 3 {
					return netip.MustParseAddrPort("203.0.113.1:7444"), alt, nil
				}
				return public, alt, nil
			}
			result := classify(natResult{Type: "未确定"}, main, fake, func(string, ...any) {}, func([]endpoint) (string, bool) { return "", scenario == "local rewrite" })
			if !strings.HasPrefix(result.Type, want) {
				t.Fatalf("wanted %s, got %+v", want, result)
			}
			if want == "NAT4" && !strings.Contains(result.Advice, "无法") {
				t.Fatal(result.Advice)
			}
		})
	}
}
func TestLocalRewrite(t *testing.T) {
	table := `ipv4 2 udp 17 100 src=192.168.1.5 dst=192.0.2.5 sport=5555 dport=3478 src=192.0.2.5 dst=203.0.113.4 sport=3478 dport=6666
ipv4 2 udp 17 100 src=192.168.1.5 dst=192.0.2.6 sport=5555 dport=3478 src=192.0.2.6 dst=203.0.113.4 sport=3478 dport=6667
`
	local := netip.MustParseAddrPort("192.168.1.5:5555")
	targets := []endpoint{netip.MustParseAddrPort("192.0.2.5:3478"), netip.MustParseAddrPort("192.0.2.6:3478")}
	if _, rewrite := inspectNAT(strings.NewReader(table), local, targets); !rewrite {
		t.Fatal("missed local rewrite")
	}
	if _, rewrite := inspectNAT(strings.NewReader(strings.ReplaceAll(table, "6667", "6666")), local, targets); rewrite {
		t.Fatal("false positive")
	}
}
func TestChangeRequest(t *testing.T) {
	c, server, other := udpListener(t), udpListener(t), udpListener(t)
	go func() {
		req := make([]byte, 256)
		size, peer, e := server.ReadFromUDP(req)
		if e != nil {
			return
		}
		if size != 28 || req[27] != 6 || be.Uint16(req[20:]) != 3 || be.Uint16(req[2:]) != 8 {
			t.Error("bad change request")
			return
		}
		b := success(req[:20:20], 7001)
		b = append(b, 128, 44, 0, 8, 0, 1, 13, 151, 192, 0, 2, 2)
		be.PutUint16(b[2:], 24)
		other.WriteToUDP(b, peer)
	}()
	result, alt, e := exchange(context.Background(), c, func(string, ...any) {})(server.LocalAddr().(*net.UDPAddr).AddrPort(), other.LocalAddr().(*net.UDPAddr).AddrPort(), 6)
	if e != nil || result.Port() != 7001 || alt.String() != "192.0.2.2:3479" {
		t.Fatal(result, alt, e)
	}
}
func TestNATAuthorization(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := defaults()
	h := newApp(ctx, "", c).admin()
	for _, key := range []string{"", c.Read, c.Write} {
		if request(h, "POST", "/api/nat", key, "{}").Code != 403 {
			t.Fatal("unauthorized test")
		}
	}
	w := request(h, "POST", "/api/nat", c.Admin, `{"server":"127.0.0.1:1234"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "未确定") {
		t.Fatal(w.Body.String())
	}
}
