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
func TestSTUNOnly(t *testing.T) {
	for _, mode := range []string{"tcp", "udp"} {
		t.Run(mode, func(t *testing.T) {
			n := Node{Mode: mode}
			if mode == "tcp" {
				stun := tcpListener(t)
				n.STUN = stun.Addr().String()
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

			} else {
				stun := udpListener(t)
				n.STUN = stun.LocalAddr().String()
				go func() {
					b := make([]byte, 20)
					if _, addr, e := stun.ReadFromUDP(b); e == nil {
						stun.WriteToUDP(success(b, addr.Port), addr)
					}
				}()

			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reports := make(chan mapping, 2)
			done := make(chan struct{})
			go func() { defer close(done); traverse(ctx, n, func(m mapping) { reports <- m }) }()
			var mappedPort Port
			select {
			case m := <-reports:
				mappedPort = m.Port
				if m.Port == 0 || m.IP != "203.0.113.1" {
					t.Fatal(m)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timeout")
			}
			c, e := net.DialTimeout(mode+"4", "127.0.0.1:"+strconv.Itoa(int(mappedPort)), time.Second)
			if e == nil {
				defer c.Close()
				if mode == "tcp" {
					t.Fatal("unexpected inbound TCP listener")
				}
				c.SetDeadline(time.Now().Add(100 * time.Millisecond))
				c.Write([]byte("test"))
				if _, e = c.Read(make([]byte, 16)); e == nil {
					t.Fatal("unexpected reply on control port")
				}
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
