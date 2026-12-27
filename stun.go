package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type mapping struct {
	IP    string
	Port  Port
	Error string
}
type report func(mapping)

const cookie = 0x2112a442
const interval = 20 * time.Second

var be = binary.BigEndian
var badReply = errors.New("STUN 响应无效")

func binding() []byte {
	b := make([]byte, 20)
	be.PutUint16(b, 1)
	be.PutUint32(b[4:], cookie)
	if _, err := rand.Read(b[8:]); err != nil {
		panic(err)
	}
	return b
}

// RFC 8489 Binding success, IPv4. Only accept this transaction's endpoint.
func mapped(b, req []byte) (mapping, error) {
	if len(b) < 20 || be.Uint16(b) != 0x101 || int(be.Uint16(b[2:])) != len(b)-20 || !bytes.Equal(b[4:20], req[4:20]) {
		return mapping{}, badReply
	}
	var result mapping
	for b = b[20:]; len(b) > 0; {
		if len(b) < 4 {
			return mapping{}, badReply
		}
		typ, size := be.Uint16(b), int(be.Uint16(b[2:]))
		next := 4 + ((size + 3) &^ 3)
		if next > len(b) {
			return mapping{}, badReply
		}
		if size == 8 && b[5] == 1 && (typ == 0x20 || typ == 1 && result.IP == "") {
			p, ip := be.Uint16(b[6:]), be.Uint32(b[8:])
			if typ == 0x20 {
				p ^= cookie >> 16
				ip ^= cookie
			}
			a := make(net.IP, 4)
			be.PutUint32(a, ip)
			if p == 0 || !a.IsGlobalUnicast() {
				return mapping{}, badReply
			}
			result = mapping{IP: a.String(), Port: Port(p)}
		}
		b = b[next:]
	}
	if result.IP == "" {
		return mapping{}, badReply
	}
	return result, nil
}
func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Keep one outbound control connection per node. Netfilter or the gateway
// handles incoming data. No inbound listeners, peer sockets or payload copies.
func traverse(ctx context.Context, n Node, publish report) {
	for ctx.Err() == nil {
		err := controlSession(ctx, n, publish)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, syscall.EADDRINUSE) {
			err = fmt.Errorf("打洞端口 %d 已占用，请选择其他空闲端口并同步修改转发规则", n.Bind)
		}
		publish(mapping{Error: err.Error()})
		if !pause(ctx, 10*time.Second) {
			return
		}
	}
}

func controlSession(ctx context.Context, n Node, publish report) error {
	d := net.Dialer{Timeout: 8 * time.Second}
	switch n.Mode {
	case "tcp":
		d.LocalAddr = &net.TCPAddr{Port: int(n.Bind)}
		// Allow reconnect after TIME_WAIT, but do not share a listening port.
		d.Control = func(_, _ string, c syscall.RawConn) error {
			var err error
			if e := c.Control(func(fd uintptr) { err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1) }); e != nil {
				return e
			}
			return err
		}
	case "udp":
		d.LocalAddr = &net.UDPAddr{Port: int(n.Bind)}
	default:
		return errors.New("需要 TCP 或 UDP")
	}
	c, err := d.DialContext(ctx, n.Mode+"4", n.STUN)
	if err != nil {
		return err
	}
	defer c.Close()
	return withForward(ctx, n, func(ctx context.Context) error {
		stop := context.AfterFunc(ctx, func() { c.Close() })
		defer stop()
		for {
			m, err := probeControl(c, n.Mode)
			if err != nil {
				return err
			}
			publish(m)
			if !pause(ctx, interval) {
				return ctx.Err()
			}
		}
	})
}

func probeControl(c net.Conn, mode string) (mapping, error) {
	req := binding()
	var b [2048]byte
	attempts := 1
	timeout := 6 * time.Second
	if mode == "udp" {
		attempts = 3
		timeout = 3 * time.Second
	}
	for range attempts {
		if err := c.SetDeadline(time.Now().Add(timeout)); err != nil {
			return mapping{}, err
		}
		if _, err := c.Write(req); err != nil {
			return mapping{}, err
		}
		if mode == "tcp" {
			if _, err := io.ReadFull(c, b[:20]); err != nil {
				return mapping{}, err
			}
			end := 20 + int(be.Uint16(b[2:]))
			if end > len(b) {
				return mapping{}, badReply
			}
			if _, err := io.ReadFull(c, b[20:end]); err != nil {
				return mapping{}, err
			}
			return mapped(b[:end], req)
		}
		for {
			size, err := c.Read(b[:])
			if e, ok := err.(net.Error); ok && e.Timeout() {
				break
			}
			if err != nil {
				return mapping{}, err
			}
			if m, e := mapped(b[:size], req); e == nil {
				return m, nil
			}
		}
	}
	return mapping{}, errors.New("UDP STUN 超时")
}
