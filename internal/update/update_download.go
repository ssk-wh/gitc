package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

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
			last = &httpStatusError{code: resp.StatusCode}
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
			last = &httpStatusError{code: resp.StatusCode}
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
		var hs *httpStatusError
		if errors.As(err, &hs) && hs.code == http.StatusNotFound {
			return fmt.Errorf("安装包已下载，但校验文件 SHA256SUMS 尚未就绪（HTTP 404），发布流程可能仍在进行，请稍后重试")
		}
		return fmt.Errorf("安装包已下载，但下载校验文件 SHA256SUMS 失败: %w", err)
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
