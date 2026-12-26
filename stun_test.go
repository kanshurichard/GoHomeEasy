package main

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

func success(req []byte, port int) []byte {
	b := append([]byte{}, req...)
	be.PutUint16(b, 0x101)
	be.PutUint16(b[2:], 12)
	b = append(b, 0, 32, 0, 8, 0, 1, 0, 0, 0, 0, 0, 0)
	be.PutUint16(b[26:], uint16(port)^uint16(cookie>>16))
	be.PutUint32(b[28:], 0xcb007101^cookie)
	return b
}
func TestBinding(t *testing.T) {
	req := binding()
	ok := success(req, 54321)
	m, e := mapped(ok, req)
	if e != nil || m.IP != "203.0.113.1" || m.Port != 54321 {
		t.Fatal(m, e)
	}
	if _, e = mapped(ok, binding()); e == nil {
		t.Fatal("accepted wrong transaction")
	}
	for i := 0; i < len(ok); i++ {
		if _, e = mapped(ok[:i], req); e == nil {
			t.Fatal("accepted truncated packet")
		}
	}
}
func tcpListener(t *testing.T) net.Listener {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	return l
}
func udpListener(t *testing.T) *net.UDPConn {
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
func TestMappingAndForwarding(t *testing.T) {
	for _, mode := range []string{"tcp", "udp"} {
		t.Run(mode, func(t *testing.T) {
			n := Node{Mode: mode}
			if mode == "tcp" {
				stun, echo, free := tcpListener(t), tcpListener(t), tcpListener(t)
				n.STUN = stun.Addr().String()
				n.Target = Port(echo.Addr().(*net.TCPAddr).Port)
				n.Bind = Port(free.Addr().(*net.TCPAddr).Port)
				free.Close()
				go func() {
					c, e := stun.Accept()
					if e != nil {
						return
					}
					defer c.Close()
					b := make([]byte, 20)
					if _, e = io.ReadFull(c, b); e != nil {
						return
					}
					c.Write(success(b, c.RemoteAddr().(*net.TCPAddr).Port))
					io.Copy(io.Discard, c)
				}()
				go func() {
					c, e := echo.Accept()
					if e != nil {
						return
					}
					defer c.Close()
					io.Copy(c, c)
				}()
			} else {
				stun, echo, free := udpListener(t), udpListener(t), udpListener(t)
				n.STUN = stun.LocalAddr().String()
				n.Target = Port(echo.LocalAddr().(*net.UDPAddr).Port)
				n.Bind = Port(free.LocalAddr().(*net.UDPAddr).Port)
				free.Close()
				go func() {
					b := make([]byte, 20)
					if _, addr, e := stun.ReadFromUDP(b); e == nil {
						stun.WriteToUDP(success(b, addr.Port), addr)
					}
				}()
				go func() {
					b := make([]byte, 99)
					for {
						size, addr, e := echo.ReadFromUDP(b)
						if e != nil {
							return
						}
						echo.WriteToUDP(b[:size], addr)
					}
				}()
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reports := make(chan mapping, 2)
			done := make(chan struct{})
			go func() { defer close(done); traverse(ctx, n, func(m mapping) { reports <- m }) }()
			select {
			case m := <-reports:
				if m.Port != n.Bind || m.IP != "203.0.113.1" {
					t.Fatal(m)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timeout")
			}
			c, e := net.DialTimeout(mode+"4", "127.0.0.1:"+strconv.Itoa(int(n.Bind)), time.Second)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(2 * time.Second))
			if _, e = c.Write([]byte("reply")); e != nil {
				t.Fatal(e)
			}
			b := make([]byte, 5)
			if _, e = io.ReadFull(c, b); e != nil || string(b) != "reply" {
				t.Fatal(e, string(b))
			}
			cancel()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("shutdown timeout")
			}
		})
	}
}
