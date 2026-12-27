package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Only an explicitly selected UPnP node can modify the IPv4 default gateway.
// Never follow a device advertisement to a different host, even on the LAN.
type homeRoute struct{ client, gateway netip.Addr }

func defaultLAN(routes string, networks map[string]netip.Prefix) homeRoute {
	var best homeRoute
	metric := uint64(1) << 32
	for _, row := range strings.Split(routes, "\n") {
		f := strings.Fields(row)
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		cost, e1 := strconv.ParseUint(f[6], 10, 32)
		flags, e2 := strconv.ParseUint(f[3], 16, 16)
		raw, e3 := strconv.ParseUint(f[2], 16, 32)
		if e1 != nil || e2 != nil || e3 != nil || flags&3 != 3 || cost >= metric {
			continue
		}
		metric = cost
		best = homeRoute{}
		var b [4]byte
		binary.NativeEndian.PutUint32(b[:], uint32(raw))
		gw := netip.AddrFrom4(b)
		for name, p := range networks {
			if strings.HasPrefix(name, f[0]+"@") && privateLAN(p) && p.Contains(gw) && gw != p.Addr() && gw.IsPrivate() {
				if best.client.IsValid() {
					best = homeRoute{}
					break
				}
				best = homeRoute{p.Addr(), gw}
			}
		}
	}
	return best
}

func currentRoute() homeRoute {
	b, _ := os.ReadFile("/proc/net/route")
	return defaultLAN(string(b), lanNetworks())
}

func (r homeRoute) endpoint(raw string, base *url.URL) *url.URL {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || raw == "" {
		return nil
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if !r.gateway.Is4() || !r.gateway.IsPrivate() || u.Scheme != "http" || u.Hostname() != r.gateway.String() || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil
	}
	return u
}

var igdHTTP = &http.Client{
	Timeout:       3 * time.Second,
	Transport:     &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16384},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func igdRequest(ctx context.Context, endpoint *url.URL, action, body string) ([]byte, int, error) {
	method := "GET"
	if action != "" {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), strings.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	if action != "" {
		req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
		req.Header.Set("SOAPAction", `"`+action+`"`)
	}
	res, err := igdHTTP.Do(req)
	if err != nil {
		return nil, 0, errors.New("UPnP 网关未响应")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 256*1024+1))
	if err != nil || len(data) > 256*1024 {
		return nil, 0, errors.New("UPnP 响应无效")
	}
	return data, res.StatusCode, nil
}

type igd struct {
	route    homeRoute
	endpoint *url.URL
	service  string
}

const servicePrefix = "urn:schemas-upnp-org:service:"

func parseDevice(r homeRoute, location *url.URL, data []byte) *igd {
	var desc struct {
		Base string `xml:"URLBase"`
	}
	if xml.Unmarshal(data, &desc) != nil {
		return nil
	}
	if desc.Base != "" {
		location = r.endpoint(desc.Base, nil)
		if location == nil {
			return nil
		}
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if err != nil {
			return nil
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "service" {
			continue
		}
		var s struct {
			Service string `xml:"serviceType"`
			Control string `xml:"controlURL"`
		}
		if d.DecodeElement(&s, &start) != nil {
			return nil
		}
		switch s.Service {
		case servicePrefix + "WANIPConnection:1", servicePrefix + "WANIPConnection:2", servicePrefix + "WANPPPConnection:1":
			if u := r.endpoint(s.Control, location); u != nil {
				return &igd{r, u, s.Service}
			}
		}
	}
}

func discoverIGD(ctx context.Context, r homeRoute) (*igd, error) {
	if !r.client.IsValid() {
		return nil, errors.New("无法确认 NAS 的局域网默认网关，请用手动转发")
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: r.client.AsSlice()})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	for _, st := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:1", "upnp:rootdevice"} {
		req := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + st + "\r\n\r\n"
		if _, err = c.WriteToUDP([]byte(req), dst); err != nil {
			return nil, err
		}
	}
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 8192)
	seen := map[string]bool{}
	for len(seen) < 3 {
		size, src, e := c.ReadFromUDPAddrPort(buf)
		if e != nil {
			break
		}
		if src.Addr().Unmap() != r.gateway {
			continue
		}
		res, e := http.ReadResponse(bufio.NewReader(bytes.NewReader(buf[:size])), nil)
		if e != nil {
			continue
		}
		res.Body.Close()
		loc := r.endpoint(res.Header.Get("Location"), nil)
		if res.StatusCode != 200 || loc == nil || seen[loc.String()] {
			continue
		}
		seen[loc.String()] = true
		data, status, e := igdRequest(ctx, loc, "", "")
		if e == nil && status == 200 {
			if g := parseDevice(r, loc, data); g != nil {
				return g, nil
			}
		}
	}
	return nil, errors.New("未发现支持 UPnP 的家庭网关，请检查设置或改用手动转发")
}

type igdResult struct {
	XMLName     xml.Name
	Code        int    `xml:"detail>UPnPError>errorCode"`
	Port        int    `xml:"NewInternalPort"`
	Client      string `xml:"NewInternalClient"`
	Description string `xml:"NewPortMappingDescription"`
	Enabled     string `xml:"NewEnabled"`
	Lease       int    `xml:"NewLeaseDuration"`
}

var noEntry = errors.New("UPnP 规则不存在")

func (g *igd) call(ctx context.Context, action, args string) (igdResult, error) {
	var env struct {
		Body struct {
			Result igdResult `xml:",any"`
		} `xml:"Body"`
	}
	body := fmt.Sprintf(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%s xmlns:u="%s">%s</u:%s></s:Body></s:Envelope>`, action, g.service, args, action)
	data, status, err := igdRequest(ctx, g.endpoint, g.service+"#"+action, body)
	if err != nil {
		return igdResult{}, err
	}
	if xml.Unmarshal(data, &env) != nil {
		return igdResult{}, errors.New("UPnP 响应格式错误")
	}
	v := env.Body.Result
	if v.XMLName.Local == "Fault" && status == 500 {
		switch v.Code {
		case 714:
			return v, noEntry
		case 725:
			return v, errors.New("路由器仅支持永久映射，请改用手动转发")
		default:
			return v, fmt.Errorf("UPnP 请求被拒绝（%d），请检查端口或改用手动转发", v.Code)
		}
	}
	if status != 200 || v.XMLName.Local != action+"Response" {
		return v, errors.New("UPnP 操作未获确认")
	}
	return v, nil
}

type portLease struct {
	g     *igd
	node  Node
	label string
}

func (l portLease) key() string {
	return fmt.Sprintf("<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>%s</NewProtocol>", l.node.Bind, strings.ToUpper(l.node.Mode))
}

func (l portLease) check(ctx context.Context) (igdResult, error) {
	v, err := l.g.call(ctx, "GetSpecificPortMappingEntry", l.key())
	if err == nil && (v.Client != l.g.route.client.String() || v.Port != int(l.node.Bind) || v.Description != l.label) {
		return v, errors.New("UPnP 端口已有其他规则，请更换转发监听端口")
	}
	return v, err
}

func (l portLease) renew(ctx context.Context) (time.Duration, error) {
	if _, err := l.check(ctx); err != nil && err != noEntry {
		return 0, err
	}
	args := fmt.Sprintf("%s<NewInternalPort>%d</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled><NewPortMappingDescription>%s</NewPortMappingDescription><NewLeaseDuration>600</NewLeaseDuration>", l.key(), l.node.Bind, l.g.route.client, l.label)
	if _, err := l.g.call(ctx, "AddPortMapping", args); err != nil {
		return 0, err
	}
	v, err := l.check(ctx)
	if err != nil {
		return 0, err
	}
	if v.Enabled != "1" && v.Enabled != "true" || v.Lease < 20 {
		return 0, errors.New("UPnP 临时映射不可用，请改用手动转发")
	}
	return time.Duration(min(v.Lease/2, 120)) * time.Second, nil
}

func (l portLease) release() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := l.check(ctx); err == nil {
		_, _ = l.g.call(ctx, "DeletePortMapping", l.key())
	}
}

// A listener must own the port before any rule is requested. Keep the listener
// alive during cleanup and stop reporting if the router no longer confirms it.
func withForward(ctx context.Context, n Node, run func(context.Context) error) error {
	if n.Forward != "upnp" {
		return run(ctx)
	}
	g, err := discoverIGD(ctx, currentRoute())
	if err != nil {
		return err
	}
	lease := portLease{g, n, "GHE-" + token()[:16]}
	defer lease.release()
	wait, err := lease.renew(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for pause(ctx, wait) {
			if currentRoute() != g.route {
				cancel(errors.New("UPnP 默认网关已变化，正在重试"))
				return
			}
			d, e := lease.renew(ctx)
			if e != nil {
				cancel(e)
				return
			}
			wait = d
		}
	}()
	err = run(ctx)
	cancel(err)
	<-done
	return context.Cause(ctx)
}
