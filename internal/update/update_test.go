package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// TestMirrorHintWarnsThirdParty 镜像提示必须包含变量名与风险提醒。
func TestMirrorHintWarnsThirdParty(t *testing.T) {
	i18n.Set(i18n.Zh)
	zh := MirrorHint()
	if !strings.Contains(zh, "GITC_MIRROR") || !strings.Contains(zh, "第三方镜像非可信") {
		t.Fatalf("中文镜像提示缺少关键信息: %s", zh)
	}
	i18n.Set(i18n.En)
	en := MirrorHint()
	if !strings.Contains(en, "GITC_MIRROR") || !strings.Contains(strings.ToLower(en), "not trusted") {
		t.Fatalf("英文镜像提示缺少关键信息: %s", en)
	}
}

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.1.5", "v0.1.4", true},
		{"v0.1.5", "0.1.5", false},
		{"v0.2.0", "v0.1.9", true},
		{"v0.1.9", "v0.2.0", false},
		{"v0.1.5", "", true},
		{"v0.1.5-rc1", "v0.1.5", false},
	}
	for _, c := range cases {
		if got := isNewer(c.latest, c.current); got != c.want {
			t.Errorf("isNewer(%q,%q)=%v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	if got := assetName("windows", "amd64", "v1.2.3"); got != "gitc-v1.2.3-windows-amd64.exe" {
		t.Errorf("windows asset = %q", got)
	}
	if got := assetName("linux", "arm64", "v1.2.3"); got != "gitc-v1.2.3-linux-arm64.deb" {
		t.Errorf("linux asset = %q", got)
	}
	if got := assetName("darwin", "amd64", "v1.2.3"); got != "gitc-v1.2.3-darwin-amd64.pkg" {
		t.Errorf("darwin asset = %q", got)
	}
	if got := assetName("plan9", "amd64", "v1.2.3"); got != "" {
		t.Errorf("unsupported os should be empty, got %q", got)
	}
	if got := assetName("linux", "386", "v1.2.3"); got != "" {
		t.Errorf("unsupported arch should be empty, got %q", got)
	}
}

func TestTagFromURL(t *testing.T) {
	if got := tagFromURL("https://github.com/ssk-wh/gitc/releases/tag/v1.2.3"); got != "v1.2.3" {
		t.Errorf("tag = %q", got)
	}
	if got := tagFromURL("https://github.com/x/y/releases/latest"); got != "" {
		t.Errorf("no tag expected, got %q", got)
	}
}

func TestRunUpdatesExecutable(t *testing.T) {
	content := []byte("new-binary-content")
	tag := "v9.9.9"
	asset := assetName(runtime.GOOS, runtime.GOARCH, tag)
	if asset == "" {
		t.Skip("unsupported test platform")
	}
	sum := sha256.Sum256(content)
	var downloads int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ssk-wh/gitc/releases/latest":
			http.Redirect(w, r, "/ssk-wh/gitc/releases/tag/v9.9.9", http.StatusFound)
		case strings.HasSuffix(r.URL.Path, "/"+asset):
			downloads++
			w.Write(content)
		case strings.HasSuffix(r.URL.Path, "/SHA256SUMS"):
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	exe := filepath.Join(dir, "gitc")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		Repo:           "ssk-wh/gitc",
		Current:        "v0.1.0",
		ExePath:        exe,
		BaseURL:        srv.URL,
		APIBase:        srv.URL,
		Client:         srv.Client(),
		Out:            &out,
		NowStamp:       "test",
		ExtractPayload: func(_, dst string) error { return os.WriteFile(dst, content, 0o755) },
	})
	if err != nil {
		t.Fatalf("Run: %v\n%s", err, out.String())
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("可执行文件未替换: %q", got)
	}
	if downloads != 1 {
		t.Errorf("下载次数 = %d，期望 1", downloads)
	}
	if !strings.Contains(out.String(), "已更新到 v9.9.9") || !strings.Contains(out.String(), "SHA256 校验通过") {
		t.Errorf("输出缺少更新信息:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "下载") {
		t.Errorf("输出缺少下载进度:\n%s", out.String())
	}
}

func TestRunAlreadyLatest(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ssk-wh/gitc/releases/latest" {
			http.Redirect(w, r, "/ssk-wh/gitc/releases/tag/v9.9.9", http.StatusFound)
			return
		}
		hits++
		http.NotFound(w, r)
	}))
	defer srv.Close()
	dir := t.TempDir()
	exe := filepath.Join(dir, "gitc")
	if err := os.WriteFile(exe, []byte("keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Run(context.Background(), Options{
		Repo: "ssk-wh/gitc", Current: "v9.9.9", ExePath: exe,
		BaseURL: srv.URL, APIBase: srv.URL, Client: srv.Client(), Out: &out,
	}); err != nil {
		t.Fatal(err)
	}
	if hits != 0 {
		t.Errorf("已是最新时不应下载，实际请求 %d 次", hits)
	}
	if got, _ := os.ReadFile(exe); string(got) != "keep" {
		t.Error("已是最新时不应修改可执行文件")
	}
	if !strings.Contains(out.String(), "已是最新版本") {
		t.Errorf("输出: %s", out.String())
	}
}

func TestRunDevVersionUpdates(t *testing.T) {
	content := []byte("dev-update")
	tag := "v2.0.0"
	asset := assetName(runtime.GOOS, runtime.GOARCH, tag)
	sum := sha256.Sum256(content)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ssk-wh/gitc/releases/latest":
			http.Redirect(w, r, "/ssk-wh/gitc/releases/tag/v2.0.0", http.StatusFound)
		case strings.HasSuffix(r.URL.Path, "/"+asset):
			w.Write(content)
		case strings.HasSuffix(r.URL.Path, "/SHA256SUMS"):
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "gitc")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	os.WriteFile(exe, []byte("dev"), 0o755)
	var out bytes.Buffer
	if err := Run(context.Background(), Options{
		Repo: "ssk-wh/gitc", Current: "", ExePath: exe,
		BaseURL: srv.URL, APIBase: srv.URL, Client: srv.Client(), Out: &out,
		ExtractPayload: func(_, dst string) error { return os.WriteFile(dst, content, 0o755) },
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "本地构建") {
		t.Errorf("输出: %s", out.String())
	}
	if got, _ := os.ReadFile(exe); string(got) != "dev-update" {
		t.Error("本地构建应可更新到最新版")
	}
}

func TestLatestTagFromHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ssk-wh/gitc/releases/latest" {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><script>var u = '/releases/tag/' + parts.slice(4).join('/');</script>`+
				`<link rel="canonical" href="https://github.com/ssk-wh/gitc/releases/tag/v3.1.4"></html>`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	tag, err := latestTag(context.Background(), Options{
		Repo: "ssk-wh/gitc", BaseURL: srv.URL, APIBase: srv.URL,
		Client: srv.Client(), Mirror: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if tag != "v3.1.4" {
		t.Fatalf("tag = %q, 期望 v3.1.4", tag)
	}
}

func TestLatestTagFromAtom(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ssk-wh/gitc/releases/latest":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><script>var u = '/releases/tag/' + parts.slice(4).join('/');</script></html>`)
		case "/ssk-wh/gitc/releases.atom":
			w.Header().Set("Content-Type", "application/atom+xml")
			fmt.Fprint(w, `<feed><entry><title>gitc v4.5.6</title><link href="https://github.com/ssk-wh/gitc/releases/tag/v4.5.6"/></entry></feed>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tag, err := latestTag(context.Background(), Options{
		Repo: "ssk-wh/gitc", BaseURL: srv.URL, APIBase: srv.URL,
		Client: srv.Client(), Mirror: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if tag != "v4.5.6" {
		t.Fatalf("tag = %q, 期望 v4.5.6", tag)
	}
}

// TestProgressWriterInteractiveSingleLine 终端下载进度应在同一行用 \r 刷新，
// 只在结束时换行；非终端只在结束时打印一行。
func TestProgressWriterInteractiveSingleLine(t *testing.T) {
	var out bytes.Buffer
	pw := &progressWriter{w: io.Discard, out: &out, total: 1000, interactive: true}
	_, _ = pw.Write(make([]byte, 100))
	pw.last = time.Time{}
	_, _ = pw.Write(make([]byte, 400))
	pw.done()
	s := out.String()
	if strings.Count(s, "\n") != 1 || !strings.HasSuffix(s, "\n") {
		t.Fatalf("交互进度应只在结束时换行一次: %q", s)
	}
	if strings.Count(s, "\r") < 3 {
		t.Fatalf("交互进度应使用 \\r 原地刷新: %q", s)
	}
	if strings.Contains(strings.TrimSuffix(s, "\n"), "\n") {
		t.Fatalf("交互进度中间不应换行: %q", s)
	}

	var plain bytes.Buffer
	pw2 := &progressWriter{w: io.Discard, out: &plain, total: 1000, interactive: false}
	_, _ = pw2.Write(make([]byte, 100))
	pw2.last = time.Time{}
	_, _ = pw2.Write(make([]byte, 400))
	pw2.done()
	ps := plain.String()
	if strings.Count(ps, "\n") != 1 || strings.Contains(ps, "\r") {
		t.Fatalf("非终端进度应只输出一行: %q", ps)
	}
}

// TestRunChecksumMissingDoesNotHintMirror 安装包已下载但 SHA256SUMS 404 时，
// 提示发布尚未就绪，不应归类为“无法访问 GitHub”。
func TestRunChecksumMissingDoesNotHintMirror(t *testing.T) {
	content := []byte("installer-content")
	tag := "v9.9.9"
	asset := assetName(runtime.GOOS, runtime.GOARCH, tag)
	if asset == "" {
		t.Skip("unsupported test platform")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ssk-wh/gitc/releases/latest":
			http.Redirect(w, r, "/ssk-wh/gitc/releases/tag/"+tag, http.StatusFound)
		case strings.HasSuffix(r.URL.Path, "/"+asset):
			w.Write(content)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	exe := filepath.Join(dir, "gitc")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		Repo: "ssk-wh/gitc", Current: "v0.1.0", ExePath: exe,
		BaseURL: srv.URL, APIBase: srv.URL, Client: srv.Client(), Out: &out,
	})
	if err == nil {
		t.Fatal("SHA256SUMS 404 应返回错误")
	}
	if ShouldHintMirror(err) {
		t.Fatalf("校验文件缺失不应提示镜像: %v", err)
	}
	for _, want := range []string{"安装包已下载", "SHA256SUMS", "HTTP 404", "稍后重试"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误信息缺少 %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "无法访问 GitHub") {
		t.Fatalf("错误信息不应包含网络不可达提示: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatalf("校验失败后不应替换可执行文件: %q", got)
	}
}

// TestRunAssetMissingDoesNotHintMirror 安装包本身 404 时提示等待上传，不提示镜像。
func TestRunAssetMissingDoesNotHintMirror(t *testing.T) {
	tag := "v9.9.9"
	asset := assetName(runtime.GOOS, runtime.GOARCH, tag)
	if asset == "" {
		t.Skip("unsupported test platform")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ssk-wh/gitc/releases/latest" {
			http.Redirect(w, r, "/ssk-wh/gitc/releases/tag/"+tag, http.StatusFound)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "gitc")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		Repo: "ssk-wh/gitc", Current: "v0.1.0", ExePath: exe,
		BaseURL: srv.URL, APIBase: srv.URL, Client: srv.Client(), Out: &out,
	})
	if err == nil {
		t.Fatal("安装包 404 应返回错误")
	}
	if ShouldHintMirror(err) {
		t.Fatalf("安装包 404 不应提示镜像: %v", err)
	}
	if !strings.Contains(err.Error(), "尚未上传完成") {
		t.Fatalf("安装包 404 文案异常: %v", err)
	}
}

// TestRunNetworkFailureHintsMirror 查询最新版本时网络不可达仍应输出镜像提示。
func TestRunNetworkFailureHintsMirror(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hj, ok := w.(http.Hijacker); ok {
			conn, _, _ := hj.Hijack()
			conn.Close()
		}
	}))
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "gitc")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		Repo: "ssk-wh/gitc", Current: "v0.1.0", ExePath: exe,
		BaseURL: srv.URL, APIBase: srv.URL, Client: srv.Client(), Out: &out,
	})
	if err == nil {
		t.Fatal("网络不可达应返回错误")
	}
	if !ShouldHintMirror(err) {
		t.Fatalf("网络不可达应提示镜像: %v", err)
	}
}

// TestRunChecksumMismatchDoesNotHintMirror 校验失败属于完整性错误，不提示镜像。
func TestRunChecksumMismatchDoesNotHintMirror(t *testing.T) {
	content := []byte("installer-content")
	tag := "v9.9.9"
	asset := assetName(runtime.GOOS, runtime.GOARCH, tag)
	if asset == "" {
		t.Skip("unsupported test platform")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ssk-wh/gitc/releases/latest":
			http.Redirect(w, r, "/ssk-wh/gitc/releases/tag/"+tag, http.StatusFound)
		case strings.HasSuffix(r.URL.Path, "/"+asset):
			w.Write(content)
		case strings.HasSuffix(r.URL.Path, "/SHA256SUMS"):
			fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "gitc")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(context.Background(), Options{
		Repo: "ssk-wh/gitc", Current: "v0.1.0", ExePath: exe,
		BaseURL: srv.URL, APIBase: srv.URL, Client: srv.Client(), Out: &out,
	})
	if err == nil {
		t.Fatal("校验和不匹配应返回错误")
	}
	if ShouldHintMirror(err) {
		t.Fatalf("校验和不匹配不应提示镜像: %v", err)
	}
}
