package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

//go:embed sing-box-release.json
var pinned []byte

const releasesAPI = "https://api.github.com/repos/SagerNet/sing-box/releases/latest"
const archiveLimit = 96 << 20
const binaryLimit = 192 << 20

var stable = regexp.MustCompile(`^v[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

type asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}
type release struct {
	Tag    string  `json:"tag_name"`
	Draft  bool    `json:"draft"`
	Pre    bool    `json:"prerelease"`
	Assets []asset `json:"assets"`
}

// Use the running kernel to pick the native Linux build. Some OpenWrt
// kernels report "mips" for both endiannesses, so consult the Go ABI too.
func nativeTarget(system, machine, abi, arm string) string {
	if system != "linux" {
		return system + "-" + abi
	}
	arch := abi
	switch strings.ToLower(machine) {
	case "amd64", "x86_64":
		arch = "amd64"
	case "i386", "i486", "i586", "i686", "x86":
		arch = "386"
	case "aarch64", "arm64":
		arch = "arm64"
	case "armv8l", "armv7l", "armv7":
		arch = "armv7"
	case "armv6l", "armv6":
		arch = "armv6"
	case "armv5l", "armv5tel", "armv5tejl":
		arch = "armv5"
	case "riscv64":
		arch = "riscv64"
	case "loongarch64", "loong64":
		arch = "loong64"
	case "mips", "mipsel", "mipsle", "mips64", "mips64el", "mips64le":
		// Stay on the firmware ABI for MIPS64 kernels running a 32-bit userland.
		if strings.HasPrefix(abi, "mips") {
			arch = abi
		}
	}
	switch arch {
	case "arm":
		arch = "armv5"
		if len(arm) > 0 && strings.Contains("567", arm[:1]) {
			arch = "armv" + arm[:1]
		}
	case "mips", "mipsle", "mips64", "mips64le":
		arch += "-softfloat"
	}
	return "linux-" + arch
}

var detectPlatform = func() string {
	arm := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, v := range info.Settings {
			if v.Key == "GOARM" {
				arm = v.Value
			}
		}
	}
	return nativeTarget(runtime.GOOS, kernelMachine(), runtime.GOARCH, arm)
}
var localPlatform = detectPlatform()

func platform() string { return localPlatform }
func (r release) match(target string) (asset, error) {
	if !stable.MatchString(r.Tag) || r.Draft || r.Pre {
		return asset{}, errors.New("发布版本无效")
	}
	name := "sing-box-" + r.Tag[1:] + "-" + target + ".tar.gz"
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		d, e := hex.DecodeString(strings.TrimPrefix(a.Digest, "sha256:"))
		if e == nil && len(d) == 32 && strings.HasPrefix(a.Digest, "sha256:") && a.Size > 0 && a.Size <= archiveLimit {
			return a, nil
		}
	}
	return asset{}, errors.New("缺少与本机架构匹配的官方文件或摘要")
}
func newer(tag, prior string) bool {
	if prior == "" {
		return true
	}
	var a, b [3]int
	fmt.Sscanf(tag, "v%d.%d.%d", &a[0], &a[1], &a[2])
	fmt.Sscanf(prior, "v%d.%d.%d", &b[0], &b[1], &b[2])
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
func getHTTPS(ctx context.Context, url string) (io.ReadCloser, error) {
	client := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || r.URL.User != nil {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "GoHomeEasy")
	res, e := client.Do(req)
	if e != nil {
		return nil, errors.New("无法连接下载源，请检查网络、时钟及 CA 证书")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("下载源 HTTP %d", res.StatusCode)
	}
	return res.Body, nil
}
func latest(ctx context.Context) (release, bool) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var r release
	if body, e := getHTTPS(ctx, releasesAPI); e == nil {
		defer body.Close()
		if json.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&r) == nil && stable.MatchString(r.Tag) && !r.Pre && !r.Draft {
			return r, true
		}
	}
	// A mirror never supplies the expected digest, even if GitHub is unreachable.
	r = release{}
	json.Unmarshal(pinned, &r)
	return r, false
}
func archiveURL(tag string, a asset, source string) string {
	u := "https://github.com/SagerNet/sing-box/releases/download/" + tag + "/" + a.Name
	if source == "cn" {
		return "https://ghproxy.net/" + u
	}
	return u
}
func download(ctx context.Context, dir, source, prior string) (string, string, bool, error) {
	r, online := latest(ctx)
	if !newer(r.Tag, prior) {
		return "", prior, online, nil
	}
	a, e := r.match(platform())
	if e != nil {
		return "", "", online, e
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	body, e := getHTTPS(ctx, archiveURL(r.Tag, a, source))
	if e != nil {
		return "", "", online, e
	}
	defer body.Close()
	path, e := unpackVerified(body, dir, a)
	return path, r.Tag, online, e
}

// Stream a single named member into a non-executable temporary file. Hash
// the entire compressed response, including bytes following that member.
func unpackVerified(body io.Reader, dir string, a asset) (string, error) {
	if a.Size <= 0 || a.Size > archiveLimit {
		return "", errors.New("无效下载大小")
	}
	hash := sha256.New()
	limited := &io.LimitedReader{R: body, N: a.Size + 1}
	stream := io.TeeReader(limited, hash)
	path, err := extract(stream, dir, a.Name)
	if err != nil {
		return "", err
	}
	valid := false
	defer func() {
		if !valid {
			os.Remove(path)
		}
	}()
	if _, err = io.Copy(io.Discard, stream); err != nil || limited.N != 1 {
		return "", errors.New("下载不完整或大小异常")
	}
	if "sha256:"+hex.EncodeToString(hash.Sum(nil)) != a.Digest {
		return "", errors.New("官方 SHA-256 校验失败，已拒绝安装")
	}
	if err = os.Chmod(path, 0700); err != nil {
		return "", err
	}
	valid = true
	return path, nil
}
func extract(src io.Reader, dir, name string) (string, error) {
	gz, e := gzip.NewReader(src)
	if e != nil {
		return "", e
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, binaryLimit+4<<20))
	for {
		h, e := tr.Next()
		if e != nil {
			return "", errors.New("压缩包中缺少 sing-box")
		}
		if h.Name != strings.TrimSuffix(name, ".tar.gz")+"/sing-box" {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size < 1 || h.Size > binaryLimit {
			return "", errors.New("归档条目无效")
		}
		if !spaceFor(dir, h.Size) {
			return "", fmt.Errorf("安装新核心需要约 %d MiB 可用空间（含 8 MiB 余量），可改用系统已有的 sing-box", (h.Size+(1<<20)-1)/(1<<20)+8)
		}
		f, e := os.CreateTemp(dir, ".candidate-*")
		if e != nil {
			return "", e
		}
		_, e = io.CopyN(f, tr, h.Size)
		if e == nil {
			e = f.Sync()
		}
		if err := f.Close(); e == nil {
			e = err
		}
		if e != nil {
			os.Remove(f.Name())
			return "", e
		}
		return f.Name(), nil
	}
}
func checksum(path string) string {
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
func cached(dir string) (string, string) {
	b, e := os.ReadFile(filepath.Join(dir, "current"))
	if e != nil {
		return "", ""
	}
	tag, sum, _ := strings.Cut(string(b), " ")
	if !stable.MatchString(tag) || len(sum) != 64 {
		return "", ""
	}
	path := filepath.Join(dir, "sing-box-"+tag)
	if checksum(path) != sum {
		return "", ""
	}
	return path, tag
}
func installBox(dir, path, tag string) (string, error) {
	digest := checksum(path)
	if digest == "" {
		return "", errors.New("文件校验失败")
	}
	f, e := os.CreateTemp(dir, ".current-*")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(tag + " " + digest)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	dest := filepath.Join(dir, "sing-box-"+tag)
	if e == nil {
		e = os.Rename(path, dest)
	}
	if e == nil {
		e = os.Rename(f.Name(), filepath.Join(dir, "current"))
	}
	return dest, e
}
