package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscreds "github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
)

//go:embed GoHomeEasy_CF_SS.js
var workerScript string

//go:embed GoHomeEasy_AWS_SS.js
var lambdaScript string

//go:embed cloud/stack.json
var stackJSON string

type providerAuth struct {
	Token, Account, Region, Access, Secret, Session string
}
type provisioning struct {
	name   string
	cloud  Cloud
	auth   providerAuth
	client *http.Client
	output io.Writer
}

func cloudClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func (p *provisioning) cf(ctx context.Context, method, path, kind string, body io.Reader, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, "https://api.cloudflare.com/client/v4/accounts"+path, body)
	if e != nil {
		return errors.New("Cloudflare 请求参数无效")
	}
	req.Header.Set("Authorization", "Bearer "+p.auth.Token)
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	res, e := p.client.Do(req)
	if e != nil {
		return errors.New("无法连接 Cloudflare API，请检查网络和时间")
	}
	defer res.Body.Close()
	var reply struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
		Errors  []struct {
			Code int `json:"code"`
		} `json:"errors"`
	}
	e = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&reply)
	if res.StatusCode/100 != 2 || e != nil || !reply.Success {
		code := 0
		if len(reply.Errors) > 0 {
			code = reply.Errors[0].Code
		}
		return fmt.Errorf("Cloudflare HTTP %d，错误码 %d，请检查令牌权限和账号设置", res.StatusCode, code)
	}
	if out != nil {
		return json.Unmarshal(reply.Result, out)
	}
	return nil
}
func (p *provisioning) workerBody(namespace string) (string, io.Reader, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	meta := map[string]any{"main_module": "worker.mjs", "compatibility_date": "2025-04-01",
		"bindings": []map[string]string{
			{"type": "kv_namespace", "name": "KV_NAMESPACE", "namespace_id": namespace},
			{"type": "secret_text", "name": "SECRET_KEY", "text": p.cloud.Key},
			{"type": "secret_text", "name": "READ_KEY", "text": p.cloud.ReadKey},
		}}
	b, _ := json.Marshal(meta)
	if e := w.WriteField("metadata", string(b)); e != nil {
		return "", nil, e
	}
	part, e := w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="worker.mjs"; filename="worker.mjs"`}, "Content-Type": {"application/javascript+module"}})
	if e != nil {
		return "", nil, e
	}
	if _, e = io.WriteString(part, workerScript); e != nil {
		return "", nil, e
	}
	if e = w.Close(); e != nil {
		return "", nil, e
	}
	return w.FormDataContentType(), &buf, nil
}

var cfID = regexp.MustCompile("^[a-fA-F0-9]{32}$")

func (p *provisioning) createCF(ctx context.Context) error {
	if p.auth.Token == "" {
		return errors.New("缺少 Cloudflare API Token")
	}
	account := p.auth.Account
	if account == "" {
		var list []struct {
			ID string `json:"id"`
		}
		if e := p.cf(ctx, "GET", "?per_page=2", "", nil, &list); e != nil {
			return fmt.Errorf("%w。也可手填 Account ID，跳过账号查询", e)
		}
		if len(list) != 1 {
			return errors.New("令牌可访问的账号不是唯一的，请在部署时指定 Account ID")
		}
		account = list[0].ID
	}
	if !cfID.MatchString(account) {
		return errors.New("Account ID 格式不正确")
	}
	root := "/" + account
	var sub struct {
		Subdomain string `json:"subdomain"`
	}
	if e := p.cf(ctx, "GET", root+"/workers/subdomain", "", nil, &sub); e != nil {
		return fmt.Errorf("%w。请先在 Workers 控制台启用 workers.dev", e)
	}
	if !labelPattern.MatchString(sub.Subdomain) {
		return errors.New("请先在 Workers 控制台启用 workers.dev")
	}
	p.cloud.URL = "https://" + p.name + "." + sub.Subdomain + ".workers.dev/"
	var kv struct {
		ID string `json:"id"`
	}
	title, _ := json.Marshal(map[string]string{"title": p.name})
	if e := p.cf(ctx, "POST", root+"/storage/kv/namespaces", "application/json", bytes.NewReader(title), &kv); e != nil {
		return e
	}
	if !cfID.MatchString(kv.ID) {
		return errors.New("没有取得有效的 KV 标识")
	}
	fmt.Fprintln(p.output, "✓ 已创建 KV，正在部署 Worker")
	kind, body, e := p.workerBody(kv.ID)
	if e != nil {
		return e
	}
	script := root + "/workers/scripts/" + p.name
	if e = p.cf(ctx, "PUT", script, kind, body, nil); e != nil {
		return e
	}
	return p.cf(ctx, "POST", script+"/subdomain", "application/json", strings.NewReader(`{"enabled":true,"previews_enabled":false}`), nil)
}
func stackTemplate() string {
	// Lambda inline .js is CommonJS. Keep the deployed logic identical to the standalone module.
	s := strings.Replace(lambdaScript, `import { DynamoDBClient } from "@aws-sdk/client-dynamodb";`, `const { DynamoDBClient } = require("@aws-sdk/client-dynamodb");`, 1)
	s = strings.Replace(s, `import { DynamoDBDocumentClient, GetCommand, UpdateCommand } from "@aws-sdk/lib-dynamodb";`, `const { DynamoDBDocumentClient, GetCommand, UpdateCommand } = require("@aws-sdk/lib-dynamodb");`, 1)
	s = strings.Replace(s, "export async function handler(event)", "exports.handler = async function(event)", 1)
	code, _ := json.Marshal(s)
	return strings.Replace(stackJSON, `"__CODE__"`, string(code), 1)
}

var awsRegion = regexp.MustCompile("^(us|eu|af|ap|ca|me|sa|il|mx)-[a-z]+-[1-9]$")

func (p *provisioning) createAWS(ctx context.Context) error {
	a := p.auth
	if a.Access == "" || a.Secret == "" || !awsRegion.MatchString(a.Region) {
		return errors.New("请检查 AWS 访问密钥、私密密钥和商用区域名称")
	}
	client := cloudformation.New(cloudformation.Options{Region: a.Region, HTTPClient: p.client, Credentials: awscreds.NewStaticCredentialsProvider(a.Access, a.Secret, a.Session)})
	out, err := client.CreateStack(ctx, &cloudformation.CreateStackInput{
		StackName: aws.String(p.name), TemplateBody: aws.String(stackTemplate()),
		Capabilities: []types.Capability{types.CapabilityCapabilityIam},
		Parameters:   []types.Parameter{{ParameterKey: aws.String("WriteKey"), ParameterValue: aws.String(p.cloud.Key)}, {ParameterKey: aws.String("ReadKey"), ParameterValue: aws.String(p.cloud.ReadKey)}},
	})
	if err != nil {
		return errors.New("AWS 创建请求未确认，请在 CloudFormation 检查同名堆栈、凭据、区域与权限")
	}
	fmt.Fprintln(p.output, "✓ AWS 已受理。正在等待 CloudFormation，可能需要几分钟。")
	input := &cloudformation.DescribeStacksInput{StackName: out.StackId}
	waiter := cloudformation.NewStackCreateCompleteWaiter(client)
	if err = waiter.Wait(ctx, input, 12*time.Minute); err != nil {
		return errors.New("未确认部署成功，请在 AWS CloudFormation 查看堆栈事件。超时后资源可能仍在创建")
	}
	state, err := client.DescribeStacks(ctx, input)
	if err != nil || len(state.Stacks) != 1 {
		return errors.New("无法读取 CloudFormation 输出")
	}
	for _, item := range state.Stacks[0].Outputs {
		if aws.ToString(item.OutputKey) == "URL" {
			u, e := url.Parse(aws.ToString(item.OutputValue))
			if e == nil && u.Scheme == "https" && u.User == nil && strings.HasSuffix(u.Host, ".execute-api."+a.Region+".amazonaws.com") {
				p.cloud.URL = strings.TrimRight(u.String(), "/") + "/"
				return nil
			}
		}
	}
	return errors.New("未获得有效的 AWS HTTPS 入口")
}
func (p *provisioning) verify(ctx context.Context) error {
	for i := 0; i < 8; i++ {
		if i != 0 && !pause(ctx, 3*time.Second) {
			break
		}
		good := true
		for _, test := range []struct {
			key    string
			status int
		}{{"", 403}, {p.cloud.Key, 403}, {p.cloud.ReadKey, 204}} {
			req, e := http.NewRequestWithContext(ctx, "GET", p.cloud.URL, nil)
			if e != nil {
				return e
			}
			if test.key != "" {
				req.Header.Set("Authorization", "Bearer "+test.key)
			}
			res, err := p.client.Do(req)
			if err != nil {
				good = false
				break
			}
			res.Body.Close()
			if res.StatusCode != test.status {
				good = false
				break
			}
		}
		if good {
			return nil
		}
	}
	return errors.New("云端已创建，读取权限或连通性尚未通过检查。没有发送家庭节点，请检查地址后手动连接")
}

// Credentials for deployment never go to the local daemon or the receipt.
// The receipt contains only the generated subscription keys and endpoint.
func (m *menu) provision(provider string, interactive, apply bool) error {
	if provider != "cf" && provider != "aws" {
		return errors.New("请选择 cf 或 aws")
	}
	var auth providerAuth
	if provider == "cf" {
		m.say("将新建一个 Cloudflare Worker 和一个 KV 空间，并启用 workers.dev 访问。")
	} else {
		m.say("将新建一个 AWS CloudFormation 堆栈，内含 HTTP API、Lambda、DynamoDB 表和限定于该表的角色。")
	}
	m.say("可能产生费用。检查通过后，会将可用节点和代理凭据同步到这个新地址。")
	if !apply {
		m.say("预览结束。未读取云凭据，未创建资源。")
		return nil
	}
	if m.offline != nil {
		return m.offline
	}
	if m.cfg.Cloud.URL != "" {
		return errors.New("已有上报地址。为避免重复部署，请先确认是否需要新实例，再在菜单 4 断开旧连接")
	}
	if interactive {
		if !m.terminal {
			return errors.New("交互部署需要终端。自动化请使用 deploy 子命令")
		}
		if provider == "cf" {
			auth.Account = m.line("Account ID（令牌只管理一个账号且可读账号信息时可留空）", "", false)
			auth.Token = m.line("Cloudflare API Token（不回显）", "", true)
		} else {
			auth.Region = m.line("AWS 区域", "ap-southeast-1", false)
			if _, err := exec.LookPath("aws"); err == nil && m.confirm("使用本机已登录的 AWS CLI 身份？") {
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				data, err := exec.CommandContext(ctx, "aws", "configure", "export-credentials", "--format", "process").Output()
				var temp struct{ AccessKeyId, SecretAccessKey, SessionToken string }
				if err != nil || json.Unmarshal(data, &temp) != nil {
					return errors.New("无法获取 AWS CLI 凭据，请先登录或手动输入")
				}
				auth.Access = temp.AccessKeyId
				auth.Secret = temp.SecretAccessKey
				auth.Session = temp.SessionToken
			} else {
				auth.Access = m.line("Access Key ID（不回显）", "", true)
				auth.Secret = m.line("Secret Access Key（不回显）", "", true)
				auth.Session = m.line("Session Token（临时凭据必填，否则回车）", "", true)
			}
		}
		if !m.confirm("确认新建云端资源并连接本机？") {
			return nil
		}
	} else {
		auth = providerAuth{Token: os.Getenv("CLOUDFLARE_API_TOKEN"), Account: os.Getenv("CLOUDFLARE_ACCOUNT_ID"), Region: os.Getenv("AWS_REGION"), Access: os.Getenv("AWS_ACCESS_KEY_ID"), Secret: os.Getenv("AWS_SECRET_ACCESS_KEY"), Session: os.Getenv("AWS_SESSION_TOKEN")}
	}
	p := provisioning{name: "ghe-" + token()[:16], cloud: Cloud{Key: token(), ReadKey: token()}, auth: auth, client: cloudClient(), output: m.output}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	path := filepath.Join(filepath.Dir(m.path), p.name+".json")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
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
	if e = write(); e != nil {
		return e
	}
	m.say("资源名 %s · 连接信息保存在 %s，请勿公开。", p.name, path)
	if provider == "cf" {
		e = p.createCF(ctx)
	} else {
		e = p.createAWS(ctx)
	}
	if err := write(); err != nil {
		return err
	}
	if e != nil {
		return fmt.Errorf("%w。请先核对云端是否有同名资源，避免重复创建", e)
	}
	m.say("正在验证 HTTPS 地址和读取权限…")
	if e = p.verify(ctx); e != nil {
		return e
	}
	if e = m.change("PUT", "cloud", p.cloud); e != nil {
		return fmt.Errorf("已创建云端，连接本机失败，可用 gohomeeasy cloud < %s 重试。%w", path, e)
	}
	m.say("✓ 云端连接成功。等待状态变为已同步，再选 5 → 1 生成手机订阅。")
	return nil
}
