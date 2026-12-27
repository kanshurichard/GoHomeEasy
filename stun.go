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
	"net/netip"
	"sync"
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
func traverse(ctx context.Context, n Node, publish report) {
	for ctx.Err() == nil {
		var err error
		if n.Mode == "tcp" {
			err = serveTCP(ctx, n, publish)
		} else {
			err = serveUDP(ctx, n, publish)
		}
		if ctx.Err() != nil {
			return
		}
		publish(mapping{Error: err.Error()})
		if !pause(ctx, 10*time.Second) {
			return
		}
	}
}
func reuse(_, _ string, c syscall.RawConn) error {
	var err error
	if e := c.Control(func(fd uintptr) {
		for _, k := range []int{unix.SO_REUSEADDR, unix.SO_REUSEPORT} {
			if err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, k, 1); err != nil {
				return
			}
		}
	}); e != nil {
		return e
	}
	return err
}
func target(n Node) string { return fmt.Sprintf("127.0.0.1:%d", n.Target) }
func serveTCP(ctx context.Context, n Node, publish report) error {
	lc := net.ListenConfig{Control: reuse}
	l, err := lc.Listen(ctx, "tcp4", fmt.Sprintf(":%d", n.Bind))
	if err != nil {
		return err
	}
	defer l.Close()
	// Use the bound port even when the kernel selected it.
	n.Bind = Port(l.Addr().(*net.TCPAddr).Port)
	return withForward(ctx, n, func(ctx context.Context) error {
		return relayTCP(ctx, n, publish, l)
	})
}
func relayTCP(ctx context.Context, n Node, publish report, l net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go acceptTCP(ctx, l, n, cancel)
	// Some STUN services close idle TCP connections. Keep the listener and
	// existing proxy sessions alive across control connection retries.
	for {
		err := bindTCP(ctx, n, publish)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		publish(mapping{Error: err.Error()})
		if !pause(ctx, 10*time.Second) {
			return ctx.Err()
		}
	}
}
func bindTCP(ctx context.Context, n Node, publish report) error {
	d := net.Dialer{Control: reuse, Timeout: 8 * time.Second, LocalAddr: &net.TCPAddr{Port: int(n.Bind)}}
	c, err := d.DialContext(ctx, "tcp4", n.STUN)
	if err != nil {
		return err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	for {
		req := binding()
		c.SetDeadline(time.Now().Add(6 * time.Second))
		if _, err = c.Write(req); err != nil {
			return err
		}
		b := make([]byte, 2048)
		if _, err = io.ReadFull(c, b[:20]); err != nil {
			return err
		}
		end := 20 + int(be.Uint16(b[2:]))
		if end > len(b) {
			return badReply
		}
		if _, err = io.ReadFull(c, b[20:end]); err != nil {
			return err
		}
		m, e := mapped(b[:end], req)
		if e != nil {
			return e
		}
		publish(m)
		if !pause(ctx, interval) {
			return ctx.Err()
		}
	}
}
func acceptTCP(ctx context.Context, l net.Listener, n Node, cancel context.CancelFunc) {
	sem := make(chan struct{}, 128)
	for {
		c, e := l.Accept()
		if e != nil {
			cancel()
			return
		}
		select {
		case sem <- struct{}{}:
			go func() {
				defer func() { <-sem }()
				defer c.Close()
				d := net.Dialer{Timeout: 4 * time.Second}
				up, err := d.DialContext(ctx, "tcp4", target(n))
				if err != nil {
					return
				}
				defer up.Close()
				stop := context.AfterFunc(ctx, func() { up.Close(); c.Close() })
				defer stop()
				done := make(chan struct{})
				go func() { copyTCP(up, c); close(done) }()
				copyTCP(c, up)
				<-done
			}()
		default:
			c.Close()
		}
	}
}
func copyTCP(dst, src net.Conn) {
	defer dst.(*net.TCPConn).CloseWrite()
	buf := make([]byte, 16384)
	for {
		src.SetReadDeadline(time.Now().Add(10 * time.Minute))
		n, err := src.Read(buf)
		if n > 0 {
			dst.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, e := dst.Write(buf[:n]); e != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// STUN and forwarded datagrams share a socket. A separate upstream socket
// for each peer keeps proxy replies on the right return path.
func serveUDP(ctx context.Context, n Node, publish report) error {
	h, p, _ := net.SplitHostPort(n.STUN)
	lookup, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(lookup, "ip4", h)
	if err != nil {
		return err
	}
	if len(ips) == 0 {
		return badReply
	}
	server, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(ips[0].String(), p))
	if err != nil {
		return err
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: int(n.Bind)})
	if err != nil {
		return err
	}
	defer c.Close()
	n.Bind = Port(c.LocalAddr().(*net.UDPAddr).Port)
	return withForward(ctx, n, func(ctx context.Context) error {
		return relayDatagrams(ctx, n, publish, c, server)
	})
}
func relayDatagrams(ctx context.Context, n Node, publish report, c *net.UDPConn, server *net.UDPAddr) error {
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	relay := udpRelay{socket: c, dest: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(n.Target)}, peers: map[netip.AddrPort]*net.UDPConn{}}
	defer relay.close()
	buf := make([]byte, 65535)
	var req []byte
	var deadline time.Time
	misses := 0
	for {
		if !time.Now().Before(deadline) {
			if misses >= 3 {
				return errors.New("UDP STUN 超时")
			}
			req = binding()
			misses++
			if _, e := c.WriteToUDP(req, server); e != nil {
				return e
			}
			deadline = time.Now().Add(3 * time.Second)
			c.SetReadDeadline(deadline)
		}
		size, peer, e := c.ReadFromUDPAddrPort(buf)
		if e != nil {
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				continue
			}
			return e
		}
		if peer.Port() == uint16(server.Port) && peer.Addr().Unmap() == server.AddrPort().Addr().Unmap() {
			if req != nil {
				if m, e := mapped(buf[:size], req); e == nil {
					publish(m)
					req = nil
					misses = 0
					deadline = time.Now().Add(interval)
					c.SetReadDeadline(deadline)
				}
			}
			continue
		}
		relay.forward(peer, buf[:size])
	}
}

type udpRelay struct {
	sync.Mutex
	socket *net.UDPConn
	dest   *net.UDPAddr
	peers  map[netip.AddrPort]*net.UDPConn
}

func (r *udpRelay) close() {
	r.Lock()
	defer r.Unlock()
	for _, c := range r.peers {
		c.Close()
	}
}
func (r *udpRelay) forward(peer netip.AddrPort, b []byte) {
	r.Lock()
	defer r.Unlock()
	up := r.peers[peer]
	if up == nil {
		if len(r.peers) >= 128 {
			return
		}
		var err error
		up, err = net.DialUDP("udp4", nil, r.dest)
		if err != nil {
			return
		}
		r.peers[peer] = up
		go func() {
			defer func() { r.Lock(); delete(r.peers, peer); r.Unlock(); up.Close() }()
			buf := make([]byte, 65535)
			for {
				up.SetReadDeadline(time.Now().Add(90 * time.Second))
				size, e := up.Read(buf)
				if e != nil {
					return
				}
				if _, e = r.socket.WriteToUDPAddrPort(buf[:size], peer); e != nil {
					return
				}
			}
		}()
	}
	up.Write(b)
}
