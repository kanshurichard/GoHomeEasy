package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHomeGateway(t *testing.T) {
	ips := map[string]netip.Prefix{"eth0@192.168.50.20": netip.MustParsePrefix("192.168.50.20/24")}
	route := fmt.Sprintf("eth0 00000000 %08X 0003 0 0 10 00000000", binary.NativeEndian.Uint32([]byte{192, 168, 50, 1}))
	r := defaultLAN(route, ips)
	if r.gateway.String() != "192.168.50.1" || defaultLAN(route+"\ntun0 00000000 0100000A 0003 0 0 0 00000000", ips).client.IsValid() {
		t.Fatal(r)
	}
	loc := r.endpoint("http://192.168.50.1:1900/path/root.xml", nil)
	if loc == nil {
		t.Fatal("missing location")
	}
	for _, bad := range []string{"//other.local/control", "http://127.0.0.1", "http://192.168.50.1@10.0.0.1", "file:///etc/passwd", "http://user@192.168.50.1/", "//169.254.169.254", "http://[::1]/"} {
		if r.endpoint(bad, loc) != nil {
			t.Fatal(bad)
		}
	}
	for _, kind := range []string{"WANIPConnection:1", "WANIPConnection:2", "WANPPPConnection:1"} {
		desc := `<root><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:` + kind + `</serviceType><controlURL>control</controlURL></service></serviceList></device></root>`
		g := parseDevice(r, loc, []byte(desc))
		if g == nil || g.endpoint.String() != "http://192.168.50.1:1900/path/control" {
			t.Fatal(g)
		}
		if parseDevice(r, loc, []byte(strings.Replace(desc, "<root>", "<root><URLBase>http://10.1.2.3/</URLBase>", 1))) != nil {
			t.Fatal("cross-host base")
		}
	}
}

func TestLeaseOwnership(t *testing.T) {
	for _, mode := range []string{"tcp", "udp"} {
		t.Run(mode, func(t *testing.T) {
			var adds, deletes, state atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				action := strings.TrimSuffix(strings.Split(r.Header.Get("SOAPAction"), "#")[1], `"`)
				b, _ := io.ReadAll(r.Body)
				for _, arg := range []string{"<NewExternalPort>18001</NewExternalPort>", "<NewProtocol>" + strings.ToUpper(mode) + "</NewProtocol>"} {
					if !strings.Contains(string(b), arg) {
						t.Error(arg)
					}
				}
				result := ""
				fault := 0
				switch action {
				case "GetSpecificPortMappingEntry":
					if state.Load() == 0 || state.Load() == 3 {
						fault = 714
						break
					}
					desc := "GHE-test"
					if state.Load() == 2 {
						desc = "other"
					}
					result = "<NewInternalClient>192.168.50.20</NewInternalClient><NewInternalPort>28001</NewInternalPort><NewEnabled>1</NewEnabled><NewPortMappingDescription>" + desc + "</NewPortMappingDescription><NewLeaseDuration>599</NewLeaseDuration>"
				case "AddPortMapping":
					if state.Load() == 3 {
						fault = 725
						break
					}
					if !strings.Contains(string(b), "<NewLeaseDuration>600</NewLeaseDuration>") || !strings.Contains(string(b), "<NewInternalPort>28001</NewInternalPort>") {
						t.Error("bad request")
					}
					state.Store(1)
					adds.Add(1)
				case "DeletePortMapping":
					state.Store(0)
					deletes.Add(1)
				default:
					t.Error(action)
				}
				if fault != 0 {
					w.WriteHeader(500)
					fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError><errorCode>%d</errorCode></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, fault)
					return
				}
				fmt.Fprintf(w, `<Envelope><Body><%sResponse>%s</%sResponse></Body></Envelope>`, action, result, action)
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			g := &igd{homeRoute{client: netip.MustParseAddr("192.168.50.20")}, u, servicePrefix + "WANIPConnection:1"}
			l := portLease{g, Node{Mode: mode, Bind: 18001, Target: 28001}, "GHE-test"}
			ctx := context.Background()
			for i := 0; i < 2; i++ {
				if d, e := l.renew(ctx); e != nil || d != 120*time.Second {
					t.Fatal(d, e)
				}
			}
			state.Store(2)
			if _, e := l.renew(ctx); e == nil {
				t.Fatal("conflicting entry")
			}
			l.release()
			if adds.Load() != 2 || deletes.Load() != 0 {
				t.Fatal("changed a foreign rule")
			}
			state.Store(1)
			l.release()
			if deletes.Load() != 1 {
				t.Fatal("lease not deleted")
			}
			state.Store(3)
			if _, e := l.renew(ctx); e == nil || !strings.Contains(e.Error(), "永久") {
				t.Fatal("permanent-only gateway")
			}
		})
	}
}

func TestNASOptions(t *testing.T) {
	n := Node{ID: "home", Mode: "tcp", Bind: 18001, Target: 28001, Forward: "manual", STUN: "example.org:3478", Password: "test"}
	if e := n.validate(); e != nil {
		t.Fatal(e)
	}
	a := App{cfg: Config{Nodes: []Node{n}}, jobs: map[string]*worker{"home": {node: n, state: mapping{IP: "203.0.113.1", Port: 51234}}}}
	entries := a.active()
	if len(entries) != 1 || entries[0].Forward != "" || entries[0].Bind != 0 || entries[0].Port != 51234 {
		t.Fatal(entries)
	}
	for _, bad := range []Node{{Mode: "lucky", Forward: "upnp", Password: "test"}, {Mode: "static", Forward: "manual", IP: "example.org", Port: 443, Password: "test"}} {
		if bad.validate() == nil {
			t.Fatal("bad mode")
		}
	}
	for _, p := range []Port{22, 5000, 5001, 8787, 8788} {
		c := defaults()
		n.Target = p
		c.Nodes = []Node{n}
		if c.validate() == nil {
			t.Fatal("unsafe target", p)
		}
	}
	for _, opt := range []string{"upnp", "manual"} {
		m, _, out := menuFixture(t)
		m.cfg = defaults()
		m.status.LANIP = "192.168.50.20"
		var saved Node
		m.client.Transport = fakeAdmin(func(r *http.Request) (*http.Response, error) {
			if e := decode(r.Body, &saved); e != nil {
				t.Fatal(e)
			}
			return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
		})
		choice := map[string]string{"upnp": "2", "manual": "3"}[opt]
		m.input = bufio.NewReader(strings.NewReader("\n\n" + choice + "\n18002\ny\n"))
		if err := m.node(Node{}, true); err != nil || saved.Forward != opt || saved.Bind != 18002 || !strings.Contains(out.String(), "TCP 外部 18002 → 192.168.50.20:28001") {
			t.Fatal(opt, err)
		}
	}
}
