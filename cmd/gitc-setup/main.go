// gitc-setup 是 Windows 双击安装器：下载最新的 gitc.exe 并安装到用户目录。
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ssk-wh/gitc/internal/i18n"
)

var version = "dev"

func main() {
	var (
		dir     = flag.String("dir", "", "安装目录（默认 %LOCALAPPDATA%\\gitc\\bin）")
		dryRun  = flag.Bool("dry-run", false, "只下载并校验，不安装")
		silent  = flag.Bool("silent", false, "静默安装（不等待回车）")
		extract = flag.String("extract", "", "把内置的 gitc 二进制解出到指定路径（供自动更新使用）")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "gitc-setup %s\n\n双击运行即可安装 gitc。\n\n", version)
		flag.PrintDefaults()
	}
	flag.Parse()
	i18n.Set(i18n.Detect())

	if *extract != "" {
		if len(embeddedPayload) == 0 {
			fatal(i18n.S("当前安装器没有内置二进制", "this installer has no embedded payload"))
		}
		if err := extractPayload(embeddedPayload, *extract); err != nil {
			fatal(err.Error())
		}
		return
	}

	if runtime.GOOS != "windows" {
		fatal(i18n.S("gitc-setup 只支持 Windows；其他平台请使用 install 脚本", "gitc-setup is for Windows; use the install script elsewhere"))
	}
	repo := envOr("GITC_REPO", "ssk-wh/gitc")
	arch := runtime.GOARCH
	if arch != "amd64" && arch != "arm64" {
		fatal(fmt.Sprintf("unsupported arch: %s", arch))
	}
	asset := fmt.Sprintf("gitc-windows-%s.exe", arch)
	tag := os.Getenv("GITC_VERSION")
	base := fmt.Sprintf("https://github.com/%s/releases/latest/download", repo)
	if tag != "" {
		base = fmt.Sprintf("https://github.com/%s/releases/download/%s", repo, tag)
	}

	tmpDir, err := os.MkdirTemp("", "gitc-setup-*")
	if err != nil {
		fatal(err.Error())
	}
	defer os.RemoveAll(tmpDir)
	tmpFile := filepath.Join(tmpDir, "gitc.exe")

	if len(embeddedPayload) > 0 {
		say(i18n.S("使用内置安装包", "using embedded package"))
		if err := extractPayload(embeddedPayload, tmpFile); err != nil {
			fatal(err.Error())
		}
	} else {
		say(i18n.S("正在下载 ", "downloading ") + asset + " …")
		if err := fetch(base+"/"+asset, tmpFile); err != nil {
			fatal(i18n.S("下载失败: ", "download failed: ") + err.Error())
		}
		sums := filepath.Join(tmpDir, "SHA256SUMS")
		if err := fetch(base+"/SHA256SUMS", sums); err == nil {
			if err := verifySHA(sums, asset, tmpFile); err != nil {
				fatal(err.Error())
			}
			say(i18n.S("SHA256 校验通过", "SHA256 verified"))
		} else {
			say(i18n.S("警告: 未获取到 SHA256SUMS，跳过校验", "warning: SHA256SUMS unavailable, skipping verification"))
		}
	}

	if *dryRun {
		say(i18n.S("试运行完成，未安装任何文件", "dry run complete; nothing installed"))
		if !*silent {
			pause()
		}
		return
	}

	installDir := *dir
	if installDir == "" {
		installDir = os.Getenv("GITC_INSTALL_DIR")
	}
	if installDir == "" {
		installDir = defaultInstallDir()
	}
	if installDir == "" {
		fatal(i18n.S("无法确定安装目录", "cannot determine install directory"))
	}
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		fatal(i18n.S("创建安装目录失败: ", "create install dir failed: ") + err.Error())
	}
	target := filepath.Join(installDir, "gitc.exe")
	if err := copyFile(tmpFile, target); err != nil {
		fatal(i18n.S("写入失败（gitc 是否正在运行？）: ", "write failed (is gitc running?): ") + err.Error())
	}
	say(i18n.S("已安装: ", "installed: ") + target)

	if *dir == "" && os.Getenv("GITC_INSTALL_DIR") == "" {
		if added, err := ensureUserPath(installDir); err != nil {
			say(i18n.S("更新 PATH 失败: ", "update PATH failed: ") + err.Error())
		} else if added {
			say(i18n.S("已把安装目录加入用户 PATH，请重新打开终端", "added install dir to user PATH; open a new terminal"))
		}
	}
	say(i18n.S("完成。打开新终端后运行 gitc", "done. open a new terminal and run gitc"))
	if !*silent {
		pause()
	}
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func say(s string) { fmt.Println(s) }

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, i18n.S("错误: ", "error: ")+msg)
	pause()
	os.Exit(1)
}

// pause 在双击运行时保留窗口，避免一闪而过。
func pause() {
	fi, err := os.Stdin.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return
	}
	fmt.Print(i18n.S("按回车退出…", "press Enter to exit…"))
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

// fetch 下载 url 到 dst；失败时尝试 GITC_MIRROR 前缀。
// 使用 Windows 自带 PowerShell 下载，避免把 net/http 与 TLS 打进安装器（约省 1 MB）。
func fetch(url, dst string) error {
	err := fetchOnce(url, dst)
	if err == nil {
		return nil
	}
	mirror := strings.TrimSpace(os.Getenv("GITC_MIRROR"))
	if mirror == "" {
		return err
	}
	say(i18n.S("直连失败，尝试镜像…", "direct download failed, trying mirror…"))
	return fetchOnce(strings.TrimRight(mirror, "/")+"/"+url, dst)
}

func fetchOnce(url, dst string) error {
	const script = `$ErrorActionPreference='Stop';$ProgressPreference='SilentlyContinue';` +
		`[Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12;` +
		`Invoke-WebRequest -UseBasicParsing -Uri $env:GITC_DL_URL -OutFile $env:GITC_DL_DST`
	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	// 通过环境变量传参，避免 URL/路径中的特殊字符被 PowerShell 解析。
	cmd.Env = append(os.Environ(), "GITC_DL_URL="+url, "GITC_DL_DST="+dst)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	fi, err := os.Stat(dst)
	if err != nil {
		return err
	}
	say(fmt.Sprintf("  %s (%.1f MB)", url, float64(fi.Size())/(1<<20)))
	return nil
}

// verifySHA 校验下载文件的 SHA256。
func verifySHA(sumsPath, asset, file string) error {
	data, err := os.ReadFile(sumsPath)
	if err != nil {
		return err
	}
	expected := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == asset {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	if expected == "" {
		return fmt.Errorf("SHA256SUMS 中没有 %s", asset)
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
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expected {
		return fmt.Errorf("SHA256 校验失败: want %s, got %s", expected, actual)
	}
	return nil
}

// extractPayload 把内嵌的 gzip 压缩 gitc 二进制解压写入 dst。
func extractPayload(data []byte, dst string) error {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("内置安装包损坏: %w", err)
	}
	defer zr.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, zr); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
