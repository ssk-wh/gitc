package update

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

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
