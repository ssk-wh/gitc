// Package update 实现 gitc 的自我更新：检测最新 Release、下载并替换当前可执行文件。
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/ssk-wh/gitc/internal/i18n"
)

const (
	defaultRepo   = "ssk-wh/gitc"
	defaultMirror = "" // 默认直连；需要镜像时显式设置 GITC_MIRROR
	timeout       = 5 * time.Minute
)

// MirrorHint 是网络失败时的镜像设置提示。
// 需要提示第三方镜像并非可信来源，提醒用户自行承担风险。
func MirrorHint() string {
	return i18n.S(
		"无法访问 GitHub？可设 GITC_MIRROR 使用镜像；第三方镜像非可信来源，请您注意风险",
		"GitHub unreachable? Set GITC_MIRROR to use a mirror; third-party mirrors are not trusted sources — please use them with caution",
	)
}

// Options 是更新参数。
type Options struct {
	Repo     string
	Current  string // 当前版本（Release 构建注入；空表示本地构建）
	GOOS     string
	GOARCH   string
	ExePath  string
	Mirror   string
	BaseURL  string // 默认 https://github.com，测试可覆盖
	APIBase  string // 默认 https://api.github.com
	Client   *http.Client
	Out      io.Writer
	NowStamp string // 旧文件后缀，测试可固定
	// ExtractPayload 从 Windows 安装器中解出 gitc 二进制（测试可替换）。
	ExtractPayload func(installer, out string) error
}

func (o *Options) fill() {
	if o.Repo == "" {
		o.Repo = defaultRepo
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = runtime.GOARCH
	}
	if o.Mirror == "" {
		o.Mirror = defaultMirror
	}
	if o.BaseURL == "" {
		o.BaseURL = "https://github.com"
	}
	if o.APIBase == "" {
		o.APIBase = "https://api.github.com"
	}
	if o.Client == nil {
		o.Client = NewHTTPClient(timeout)
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
	if o.NowStamp == "" {
		o.NowStamp = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if o.ExtractPayload == nil {
		goos := o.GOOS
		o.ExtractPayload = func(installer, out string) error {
			return extractInstallerPayload(goos, installer, out)
		}
	}
}

// Check 检测最新版本是否比 current 新；current 为空时不做检查。
func Check(ctx context.Context, current, repo, mirror string) (tag string, newer bool, err error) {
	if strings.TrimSpace(current) == "" {
		return "", false, nil
	}
	opts := Options{Repo: repo, Mirror: mirror, Current: current}
	opts.fill()
	tag, err = latestTag(ctx, opts)
	if err != nil {
		return "", false, err
	}
	return tag, isNewer(tag, current), nil
}

// Run 检测并安装最新版本。已是最新时直接返回。
func Run(ctx context.Context, opts Options) error {
	opts.fill()
	if opts.ExePath == "" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("无法定位当前可执行文件: %w", err)
		}
		opts.ExePath = exe
	}

	tag, err := latestTag(ctx, opts)
	if err != nil {
		return err
	}
	if tag == "" {
		return errors.New("无法获取最新版本号")
	}
	if opts.Current != "" {
		fmt.Fprintf(opts.Out, "当前版本 %s，最新版本 %s\n", normalize(opts.Current), tag)
		if !isNewer(tag, opts.Current) {
			fmt.Fprintf(opts.Out, "已是最新版本 %s\n", tag)
			return nil
		}
	} else {
		fmt.Fprintf(opts.Out, "当前为本地构建（未注入版本），最新版本 %s\n", tag)
	}

	asset := assetName(opts.GOOS, opts.GOARCH, tag)
	if asset == "" {
		return fmt.Errorf("不支持的平台: %s/%s", opts.GOOS, opts.GOARCH)
	}
	url := fmt.Sprintf("%s/%s/releases/download/%s/%s", opts.BaseURL, opts.Repo, tag, asset)
	fmt.Fprintf(opts.Out, "下载 %s …\n", asset)

	dir := filepath.Dir(opts.ExePath)
	tmp, err := os.CreateTemp(dir, ".gitc-update-*")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("安装目录 %s 不可写：请使用 `sudo %s --update`，或重新运行安装脚本安装到 ~/.local/bin", dir, filepath.Base(opts.ExePath))
		}
		return fmt.Errorf("无法在安装目录写入临时文件: %w", err)
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)
	if err := downloadFile(ctx, opts, url, tmpName); err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return fmt.Errorf("下载失败: 该版本的安装包可能尚未上传完成（HTTP 404），请稍后重试，或在 https://github.com/%s/releases/tag/%s 查看", opts.Repo, tag)
		}
		return fmt.Errorf("下载失败: %w", err)
	}

	sumURL := fmt.Sprintf("%s/%s/releases/download/%s/SHA256SUMS", opts.BaseURL, opts.Repo, tag)
	if err := verifySHA(ctx, opts, sumURL, asset, tmpName); err != nil {
		return err
	}
	fmt.Fprintln(opts.Out, "SHA256 校验通过")

	// 各平台下载到的都是安装包（Windows exe / Linux deb / macOS pkg），
	// 需要先解出真正的 gitc 二进制再替换自身。
	bin := tmpName + ".payload"
	if err := opts.ExtractPayload(tmpName, bin); err != nil {
		return fmt.Errorf("解压安装包失败: %w", err)
	}
	tmpName = bin
	defer os.Remove(bin)

	if err := os.Chmod(tmpName, 0o755); err != nil && runtime.GOOS != "windows" {
		return err
	}
	if err := replaceExecutable(opts.ExePath, tmpName, opts.NowStamp); err != nil {
		return fmt.Errorf("替换可执行文件失败: %w", err)
	}
	fmt.Fprintf(opts.Out, "已更新到 %s：%s\n重新启动 gitc 后生效。\n", tag, opts.ExePath)
	return nil
}

// assetName 返回当前平台对应的 Release 资产名。
func assetName(goos, goarch, tag string) string {
	switch goarch {
	case "amd64", "arm64":
	default:
		return ""
	}
	switch goos {
	case "windows":
		// Windows 的版本化产物是自包含安装器（内部嵌入 gitc）。
		return "gitc-" + tag + "-windows-" + goarch + ".exe"
	case "linux":
		return "gitc-" + tag + "-linux-" + goarch + ".deb"
	case "darwin":
		return "gitc-" + tag + "-darwin-" + goarch + ".pkg"
	}
	return ""
}

// extractInstallerPayload 从各平台安装包中解出 gitc 二进制。
func extractInstallerPayload(goos, installer, out string) error {
	switch goos {
	case "windows":
		c := exec.Command(installer, "--extract", out)
		c.WaitDelay = 5 * time.Second
		b, err := c.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(b)))
		}
		return nil
	case "linux":
		dir := out + ".dir"
		defer os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		c := exec.Command("dpkg-deb", "-x", installer, dir)
		if b, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("dpkg-deb: %v: %s", err, strings.TrimSpace(string(b)))
		}
		return copyPayload(filepath.Join(dir, "usr", "bin", "gitc"), out)
	case "darwin":
		dir := out + ".dir"
		defer os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		c := exec.Command("pkgutil", "--expand-full", installer, dir)
		if b, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("pkgutil: %v: %s", err, strings.TrimSpace(string(b)))
		}
		payload, err := findFile(dir, "gitc")
		if err != nil {
			return err
		}
		return copyPayload(payload, out)
	}
	return fmt.Errorf("不支持的平台: %s", goos)
}

// copyPayload 复制解出的二进制并赋予可执行权限。
func copyPayload(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, 0o755)
}

// findFile 在目录中查找指定文件名。
func findFile(root, name string) (string, error) {
	var found string
	err := filepath.Walk(root, func(p string, info fs.FileInfo, err error) error {
		if err != nil || found != "" || info == nil || info.IsDir() {
			return nil
		}
		if info.Name() == name {
			found = p
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("安装包中未找到 %s", name)
	}
	return found, nil
}

func normalize(v string) string {
	v = strings.TrimSpace(v)
	if v != "" && !strings.HasPrefix(v, "v") {
		return "v" + v
	}
	return v
}

// isNewer 判断 latest 是否比 current 新；current 为空表示本地构建，视为可更新。
func isNewer(latest, current string) bool {
	if current == "" {
		return true
	}
	lv, cv := parseVersion(latest), parseVersion(current)
	for i := 0; i < len(lv) || i < len(cv); i++ {
		var a, b int
		if i < len(lv) {
			a = lv[i]
		}
		if i < len(cv) {
			b = cv[i]
		}
		if a != b {
			return a > b
		}
	}
	return false
}

func parseVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, r := range p {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		out = append(out, n)
	}
	return out
}

// 只接受 GitHub tag 常见字符，避免把页面 JS 片段（如 '/releases/tag/' + ...）当成 tag。
var tagRe = regexp.MustCompile(`/releases/tag/([A-Za-z0-9][A-Za-z0-9._-]*)`)

// latestTag 通过 releases/latest 的 302 或发布页 HTML 获取 tag，API 仅作兜底。
func latestTag(ctx context.Context, opts Options) (string, error) {
	u := fmt.Sprintf("%s/%s/releases/latest", opts.BaseURL, opts.Repo)
	noRedirect := *opts.Client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var last error
	for _, candidate := range withMirror(u, opts.Mirror) {
		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, candidate, nil)
		req.Header.Set("User-Agent", "gitc-updater")
		resp, err := noRedirect.Do(req)
		if err != nil {
			cancel()
			last = err
			continue
		}
		if tag := tagFromURL(resp.Header.Get("Location")); tag != "" {
			resp.Body.Close()
			cancel()
			return tag, nil
		}
		// 镜像会直接返回发布页 HTML（200），从页面里提取 tag
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		cancel()
		if m := tagRe.FindSubmatch(body); len(m) == 2 {
			return string(m[1]), nil
		}
		last = fmt.Errorf("HTTP %d 且未找到版本号", resp.StatusCode)
	}
	// Atom feed 兜底（页面可能被挑战页替代）
	atomURL := fmt.Sprintf("%s/%s/releases.atom", opts.BaseURL, opts.Repo)
	for _, candidate := range withMirror(atomURL, opts.Mirror) {
		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		data, err := fetchBytes(reqCtx, opts, candidate)
		cancel()
		if err != nil {
			last = err
			continue
		}
		if m := tagRe.FindSubmatch(data); len(m) == 2 {
			return string(m[1]), nil
		}
	}
	// API 兜底
	api := fmt.Sprintf("%s/repos/%s/releases/latest", opts.APIBase, opts.Repo)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	req.Header.Set("User-Agent", "gitc-updater")
	resp, err := opts.Client.Do(req)
	if err != nil {
		if last != nil {
			return "", fmt.Errorf("查询最新版本失败: %w", last)
		}
		return "", fmt.Errorf("查询最新版本失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if last != nil {
			return "", fmt.Errorf("查询最新版本失败: %w（API HTTP %d）", last, resp.StatusCode)
		}
		return "", fmt.Errorf("查询最新版本失败: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", fmt.Errorf("解析最新版本失败: %w", err)
	}
	return body.Tag, nil
}

func tagFromURL(loc string) string {
	i := strings.Index(loc, "/tag/")
	if i < 0 {
		return ""
	}
	tag := loc[i+len("/tag/"):]
	if j := strings.IndexAny(tag, "/?#"); j >= 0 {
		tag = tag[:j]
	}
	return tag
}

func withMirror(u, mirror string) []string {
	out := []string{u}
	if mirror != "" {
		out = append(out, mirror+u)
	}
	return out
}

type progressWriter struct {
	w           io.Writer
	out         io.Writer
	total       int64
	written     int64
	last        time.Time
	interactive bool // 终端输出：同一行用 \r 覆盖刷新；非终端只在结束时打印一行
	lastWidth   int  // 上次输出的显示宽度，用于清除残留字符
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.written += int64(n)
	if p.total > 0 && (p.last.IsZero() || time.Since(p.last) >= 100*time.Millisecond) {
		p.print(false)
		p.last = time.Now()
	}
	return n, err
}

// progressText 生成当前进度文本。
func (p *progressWriter) progressText() string {
	if p.total > 0 {
		return fmt.Sprintf("下载 %5.1f%%  %s / %s", 100*float64(p.written)/float64(p.total), humanBytes(p.written), humanBytes(p.total))
	}
	return fmt.Sprintf("下载 %s", humanBytes(p.written))
}

// displayWidth 计算终端显示宽度（中文等宽字符按 2 列）。
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if r >= 0x2e80 {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func (p *progressWriter) print(final bool) {
	line := p.progressText()
	if !p.interactive {
		if final {
			fmt.Fprintln(p.out, line)
		}
		return
	}
	width := displayWidth(line)
	pad := p.lastWidth - width
	if pad < 0 {
		pad = 0
	}
	if width > p.lastWidth {
		p.lastWidth = width
	}
	if final {
		fmt.Fprint(p.out, "\r"+line+strings.Repeat(" ", pad)+"\n")
		return
	}
	fmt.Fprint(p.out, "\r"+line+strings.Repeat(" ", pad))
}

func (p *progressWriter) done() {
	if p.written > 0 {
		p.print(true)
	}
}

// isTerminalWriter 判断输出是否为交互式终端（字符设备）。
func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	i := -1
	for v >= unit && i+1 < len(units) {
		v /= unit
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// downloadFile 下载资产到目标文件，按 Content-Length 显示进度。
func downloadFile(ctx context.Context, opts Options, url, dst string) error {
	var last error
	for _, candidate := range withMirror(url, opts.Mirror) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, candidate, nil)
		req.Header.Set("User-Agent", "gitc-updater")
		resp, err := opts.Client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			last = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		f, err := os.Create(dst)
		if err != nil {
			resp.Body.Close()
			return err
		}
		pw := &progressWriter{w: f, out: opts.Out, total: resp.ContentLength, interactive: isTerminalWriter(opts.Out)}
		_, copyErr := io.Copy(pw, resp.Body)
		resp.Body.Close()
		closeErr := f.Close()
		if copyErr == nil && closeErr == nil {
			pw.done()
			return nil
		}
		if copyErr != nil {
			last = copyErr
		} else {
			last = closeErr
		}
	}
	if last == nil {
		last = errors.New("下载失败")
	}
	return last
}

func fetchBytes(ctx context.Context, opts Options, url string) ([]byte, error) {
	var last error
	for _, candidate := range withMirror(url, opts.Mirror) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, candidate, nil)
		req.Header.Set("User-Agent", "gitc-updater")
		resp, err := opts.Client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			last = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
		resp.Body.Close()
		if err == nil {
			return data, nil
		}
		last = err
	}
	if last == nil {
		last = errors.New("下载失败")
	}
	return nil, last
}

func verifySHA(ctx context.Context, opts Options, sumURL, asset, file string) error {
	data, err := fetchBytes(ctx, opts, sumURL)
	if err != nil {
		return fmt.Errorf("下载 SHA256SUMS 失败: %w", err)
	}
	want := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == asset {
			want = strings.ToLower(fields[0])
			break
		}
	}
	if want == "" {
		return fmt.Errorf("SHA256SUMS 中缺少 %s", asset)
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return errors.New("SHA256 校验失败")
	}
	return nil
}

// replaceExecutable 用新文件替换当前可执行文件。Windows 允许重命名正在运行的 exe。
func replaceExecutable(exe, newFile, stamp string) error {
	old := exe + ".old-" + stamp
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(newFile, exe); err != nil {
		_ = os.Rename(old, exe)
		return err
	}
	// 旧文件可能因仍被运行中的进程占用而无法立即删除，忽略即可。
	_ = os.Remove(old)
	return nil
}
