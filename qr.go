package main

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

func subscriptionCode(link string) (*qrcode.QRCode, error) {
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.Port() != "")) || u.Query().Get("api_key") == "" {
		return nil, errors.New("请检查订阅地址和读取密钥")
	}
	qr, err := qrcode.New(link, qrcode.Medium)
	if err != nil {
		return nil, errors.New("链接过长，请直接复制链接")
	}
	return qr, nil
}

// The exact link goes in an authenticated POST body, never a URL or an external QR service.
func qrHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Link string `json:"link"`
	}
	if decode(r.Body, &req) != nil {
		http.Error(w, "无法读取订阅地址", 400)
		return
	}
	code, err := subscriptionCode(req.Link)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	reply(w, code.Bitmap())
}

func (m *menu) showSubscription(link string) {
	m.say("%s", link)
	code, err := subscriptionCode(link)
	if err != nil {
		m.say("%s", err)
		return
	}
	m.say("请用支持订阅扫码的客户端添加。二维码含密钥，请勿截图分享。")
	// Explicit colors keep the quiet zone white on both light and dark terminals.
	for _, row := range strings.Split(strings.TrimSuffix(code.ToSmallString(true), "\n"), "\n") {
		if m.terminal {
			m.say("\033[0;30;107m%s\033[0m", row)
		} else {
			m.say("%s", row)
		}
	}
}
