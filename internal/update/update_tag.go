package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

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
