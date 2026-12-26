package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mockResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}
func TestProvisionCF(t *testing.T) {
	m, _, log := menuFixture(t)
	if e := m.refresh(); e != nil {
		t.Fatal(e)
	}
	t.Setenv("CLOUDFLARE_API_TOKEN", "fake-operator-credential")
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	id := strings.Repeat("a", 32)
	var write, read string
	count := 0
	prev := http.DefaultTransport
	defer func() { http.DefaultTransport = prev }()
	http.DefaultTransport = fakeAdmin(func(r *http.Request) (*http.Response, error) {
		count++
		if r.URL.Host != "api.cloudflare.com" {
			if !strings.HasSuffix(r.URL.Host, ".testuser.workers.dev") {
				t.Fatal("unexpected destination")
			}
			switch r.Header.Get("Authorization") {
			case "", "Bearer " + write:
				return mockResponse(403, ""), nil
			case "Bearer " + read:
				return mockResponse(204, ""), nil
			default:
				t.Fatal("leaked provider token")
			}
		}
		if r.Header.Get("Authorization") != "Bearer fake-operator-credential" {
			t.Fatal("bad auth")
		}
		result := "{}"
		switch count {
		case 1:
			result = `[{"id":"` + id + `"}]`
		case 2:
			result = `{"subdomain":"testuser"}`
		case 3:
			if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/storage/kv/namespaces") {
				t.Fatal("bad KV route")
			}
			result = `{"id":"` + id + `"}`
		case 4:
			if r.Method != "PUT" || !strings.Contains(r.URL.Path, "/workers/scripts/ghe-") {
				t.Fatal("script path")
			}
			if e := r.ParseMultipartForm(1 << 20); e != nil {
				t.Fatal(e)
			}
			var meta struct {
				Bindings []map[string]string `json:"bindings"`
			}
			if e := json.Unmarshal([]byte(r.FormValue("metadata")), &meta); e != nil {
				t.Fatal(e)
			}
			write = meta.Bindings[1]["text"]
			read = meta.Bindings[2]["text"]
			if len(read) != 64 || read == write || len(write) != 64 {
				t.Fatal("secrets")
			}
			f, _, e := r.FormFile("worker.mjs")
			if e != nil {
				t.Fatal(e)
			}
			b, _ := io.ReadAll(f)
			f.Close()
			if string(b) != workerScript {
				t.Fatal("wrong script")
			}
		case 5:
			if !strings.HasSuffix(r.URL.Path, "/subdomain") {
				t.Fatal("missing public endpoint")
			}
		default:
			t.Fatal("unexpected API request")
		}
		return mockResponse(200, `{"success":true,"result":`+result+`}`), nil
	})
	if err := m.provision("cf", false, false); err != nil || count != 0 {
		t.Fatal("dry run contacted API")
	}
	if err := m.provision("cf", false, true); err != nil {
		t.Fatal(err)
	}
	if count != 8 {
		t.Fatal(count)
	}
	cfg, err := load(m.path)
	if err != nil || cfg.Cloud.ReadKey != read || cfg.Cloud.Key != write {
		t.Fatal("wrong local keys")
	}
	for _, s := range []string{write, read, "fake-operator-credential"} {
		if strings.Contains(log.String(), s) {
			t.Fatal("printed secret")
		}
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(m.path), "*.json"))
	if len(files) != 2 {
		t.Fatal(files)
	}
	for _, path := range files {
		b, e := os.ReadFile(path)
		if e != nil || strings.Contains(string(b), "fake-operator-credential") {
			t.Fatal("stored provider key")
		}
		if f, _ := os.Stat(path); f.Mode().Perm() != 0600 {
			t.Fatal("insecure file")
		}
	}
	if e := m.refresh(); e != nil {
		t.Fatal(e)
	}
	if e := m.provision("cf", false, true); e == nil || count != 8 {
		t.Fatal("duplicate deployment")
	}
}
func TestCloudRefusesAmbiguousAccount(t *testing.T) {
	p := provisioning{auth: providerAuth{Token: "secret-123"}, client: &http.Client{Transport: fakeAdmin(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" {
			t.Fatal("unexpected mutation")
		}
		return mockResponse(200, `{"success":true,"result":[{},{}]}`), nil
	})}}
	if p.createCF(context.Background()) == nil {
		t.Fatal("expected explicit account selection")
	}
}
func TestAWSProvision(t *testing.T) {
	p := provisioning{name: "ghe-test", cloud: Cloud{Key: token(), ReadKey: token()}, auth: providerAuth{Access: "AKIATEST", Secret: "fake", Region: "ap-southeast-1"}, output: io.Discard}
	endpoint := "https://example.execute-api.ap-southeast-1.amazonaws.com"
	p.client = &http.Client{Transport: fakeAdmin(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "cloudformation.ap-southeast-1.amazonaws.com" || r.Header.Get("Authorization") == "" {
			t.Fatal("invalid endpoint or missing signature")
		}
		b, _ := io.ReadAll(r.Body)
		params, _ := url.ParseQuery(string(b))
		action := params.Get("Action")
		var result string
		switch action {
		case "CreateStack":
			if !json.Valid([]byte(params.Get("TemplateBody"))) || strings.Contains(params.Get("TemplateBody"), p.cloud.Key) || !strings.Contains(string(b), "CAPABILITY_IAM") {
				t.Fatal("bad template")
			}
			result = "<StackId>ghe-test</StackId>"
		case "DescribeStacks":
			result = "<Stacks><member><StackStatus>CREATE_COMPLETE</StackStatus><Outputs><member><OutputKey>URL</OutputKey><OutputValue>" + endpoint + "</OutputValue></member></Outputs></member></Stacks>"
		default:
			t.Fatal("unknown request", action)
		}
		body := fmt.Sprintf("<%[1]sResponse><%[1]sResult>%[2]s</%[1]sResult></%[1]sResponse>", action, result)
		reply := mockResponse(200, body)
		reply.Header.Set("Content-Type", "text/xml")
		return reply, nil
	})}
	if e := p.createAWS(context.Background()); e != nil || p.cloud.URL != endpoint+"/" {
		t.Fatal(e)
	}
}
func TestCloudFormationModule(t *testing.T) {
	var template struct {
		Resources map[string]struct {
			Properties struct{ Code struct{ ZipFile string } }
		}
	}
	if e := json.Unmarshal([]byte(stackTemplate()), &template); e != nil {
		t.Fatal(e)
	}
	code := template.Resources["Worker"].Properties.Code.ZipFile
	if strings.Contains(code, "export ") || strings.Contains(code, "import ") || !strings.Contains(code, "exports.handler") {
		t.Fatal("not a CommonJS module")
	}
	if _, e := exec.LookPath("node"); e == nil {
		cmd := exec.Command("node", "--input-type=commonjs", "--check")
		cmd.Stdin = strings.NewReader(code)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(b))
		}
	}
}
