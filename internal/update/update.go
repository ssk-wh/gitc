package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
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
		return withMirrorHint(err)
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
		var hs *httpStatusError
		if errors.As(err, &hs) && hs.code == http.StatusNotFound {
			return fmt.Errorf("下载失败: 该版本的安装包可能尚未上传完成（HTTP 404），请稍后重试，或在 https://github.com/%s/releases/tag/%s 查看", opts.Repo, tag)
		}
		return withMirrorHint(fmt.Errorf("下载失败: %w", err))
	}

	sumURL := fmt.Sprintf("%s/%s/releases/download/%s/SHA256SUMS", opts.BaseURL, opts.Repo, tag)
	if err := verifySHA(ctx, opts, sumURL, asset, tmpName); err != nil {
		// 安装包已下载成功，此后失败与“无法访问 GitHub”无关，不附带镜像提示。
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
