package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type deploymentRequest struct {
	Provider string       `json:"provider"`
	Auth     providerAuth `json:"auth"`
	Confirm  bool         `json:"confirm"`
}

type deploymentStatus struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	Running bool   `json:"running"`
	Success bool   `json:"success"`
}

func (a *App) startDeployment(w http.ResponseWriter, r *http.Request) {
	var request deploymentRequest
	if decode(r.Body, &request) != nil || !request.Confirm {
		http.Error(w, "请确认创建资源、费用和同步范围", 400)
		return
	}
	auth := request.Auth
	switch request.Provider {
	case "cf":
		if strings.TrimSpace(auth.Token) == "" || !clean(auth.Token, 1024) || (auth.Account != "" && !cfID.MatchString(auth.Account)) {
			http.Error(w, "请检查 API Token 和 32 位 Account ID", 400)
			return
		}
	case "aws":
		if strings.TrimSpace(auth.Access) == "" || strings.TrimSpace(auth.Secret) == "" || !awsRegion.MatchString(auth.Region) || !clean(auth.Access, 128) || !clean(auth.Secret, 256) || (strings.HasPrefix(auth.Access, "ASIA") && auth.Session == "") {
			http.Error(w, "请检查 AWS 商用区域和访问密钥，临时凭据需要 Session Token", 400)
			return
		}
	default:
		http.Error(w, "请选择 AWS 或 Cloudflare", 400)
		return
	}
	a.Lock()
	defer a.Unlock()
	if a.deployment.Running || a.cfg.Cloud.URL != "" || r.Header.Get("If-Match") != a.rev {
		http.Error(w, "部署进行中、已有云端或配置已变化。请刷新检查，避免重复开通", 409)
		return
	}
	name := "ghe-" + token()[:16]
	a.deployment = deploymentStatus{Name: name, Running: true, Message: "正在创建云端，请勿重复提交"}
	reply(w, a.deployment)
	go a.deploy(request, name)
}

// Only fixed program messages, never request bodies or provider credentials.
type progress struct{ app *App }

func (p progress) Write(msg []byte) (int, error) {
	p.app.Lock()
	defer p.app.Unlock()
	p.app.deployment.Message = strings.TrimSpace(string(msg))
	return len(msg), nil
}
func (a *App) deploy(req deploymentRequest, name string) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
	defer cancel()
	p := provisioning{name: name, cloud: Cloud{Key: token(), ReadKey: token()}, auth: req.Auth, client: cloudClient(), output: progress{a}}
	err := p.create(ctx, req.Provider, filepath.Join(filepath.Dir(a.path), name+".json"))
	if err == nil {
		err = a.change("", func(c *Config) error {
			if c.Cloud.URL != "" {
				return errors.New("已连接其他云端，未覆盖现有设置")
			}
			c.Cloud = p.cloud
			return nil
		})
	}
	a.Lock()
	defer a.Unlock()
	a.deployment.Running = false
	a.deployment.Success = err == nil
	a.deployment.Message = "已验证并连接云端"
	if err != nil {
		a.deployment.Message = err.Error() + "。请先检查同名资源和配置目录中的 " + name + ".json，避免重复创建"
	}
}

func (p *provisioning) create(ctx context.Context, provider, path string) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return errors.New("无法保存本机记录，请检查配置目录权限")
	}
	defer f.Close()
	write := func() error {
		b, _ := json.Marshal(p.cloud)
		if _, err := f.WriteAt(b, 0); err != nil {
			return err
		}
		if err := f.Truncate(int64(len(b))); err != nil {
			return err
		}
		return f.Sync()
	}
	if write() != nil {
		return errors.New("无法保存本机记录，尚未创建资源")
	}
	if provider == "cf" {
		e = p.createCF(ctx)
	} else {
		e = p.createAWS(ctx)
	}
	p.auth = providerAuth{}
	if write() != nil {
		return errors.New("无法更新本机记录，请检查剩余空间")
	}
	if e != nil {
		return e
	}
	fmt.Fprintln(p.output, "正在验证 HTTPS 地址和读取权限…")
	return p.verify(ctx)
}
