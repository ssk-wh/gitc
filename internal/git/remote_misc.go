package git

import (
	"context"
	"errors"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/ssk-wh/gitc/internal/sanitize"
)

// isSSHNoiseLine 过滤 OpenSSH/PowerShell 写到输出流里的诊断噪声。
func isSSHNoiseLine(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "still pending on closed socket") ||
		strings.HasPrefix(line, "#< CLIXML") ||
		strings.Contains(lower, "close - io is still pending")
}

// cleanRemoteOutput 去掉诊断噪声行并返回首尾去空白的文本。
func cleanRemoteOutput(s string) string {
	var keep []string
	for _, line := range strings.Split(s, string(rune(10))) {
		if !isSSHNoiseLine(line) {
			keep = append(keep, line)
		}
	}
	return strings.TrimSpace(strings.Join(keep, string(rune(10))))
}

// windowsListErrorMessage 识别 cmd 常见的目录读取错误行，避免把报错当成目录名。
func windowsListErrorMessage(out string) string {
	lower := strings.ToLower(out)
	for _, needle := range []string{
		"系统找不到指定的路径", "拒绝访问", "文件名、目录名或卷标语法不正确",
		"the system cannot find the path", "access is denied",
		"the filename, directory name, or volume label syntax is incorrect",
	} {
		if strings.Contains(lower, needle) {
			return firstLine(out)
		}
	}
	return ""
}

// parseWindowsDirList 解析目录名列表（名称以 : 结尾的盘符保留）。
func parseWindowsDirList(out string) []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		dirs = append(dirs, name)
	}
	for _, line := range strings.Split(out, string(rune(10))) {
		name := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if name == "" || strings.HasPrefix(name, ".") || isSSHNoiseLine(name) {
			continue
		}
		// 盘符由界面顶部的标签页提供，不再混进目录列表。
		if strings.HasSuffix(name, ":") && len(name) == 2 {
			continue
		}
		add(name)
	}
	sort.Strings(dirs)
	return dirs
}

// RemoteGitRoot 返回远端目录所在仓库的根目录（用于校验所选目录）。
func RemoteGitRoot(ctx context.Context, host, password, dir string, sh RemoteShell) (string, error) {
	if sh.Windows {
		args := []string{"-c", "core.quotepath=false", "-C", toWindowsPath(dir), "rev-parse", "--show-toplevel"}
		out, err := RemoteExec(ctx, host, password, windowsGit(sh, args))
		if err != nil {
			return "", err
		}
		root := normalizeWindowsPath(firstLine(cleanRemoteOutput(out)))
		if root == "" {
			return "", errors.New("无法确定远端 git 仓库根目录")
		}
		return root, nil
	}
	out, err := RemoteExec(ctx, host, password, "git -c "+shellQuote("core.quotepath=false")+" -C "+shellQuote(dir)+" rev-parse --show-toplevel")
	if err != nil {
		return "", err
	}
	root := firstLine(cleanRemoteOutput(out))
	if root == "" {
		return "", errors.New("无法确定远端 git 仓库根目录")
	}
	return root, nil
}

// firstLine 返回字符串的第一行。
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

// normalizeWindowsPath 统一为 C:/dir 形式。
func normalizeWindowsPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, "\\", "/")
	if len(p) >= 2 && p[1] == ':' {
		p = strings.ToUpper(p[:1]) + p[1:]
	}
	return p
}

// toWindowsPath 把 C:/dir 转成统一的正斜杠形式（git 接受）。
func toWindowsPath(p string) string { return normalizeWindowsPath(p) }

// cmdPath 把 C:/dir 转成 cmd 习惯的反斜杠形式。
func cmdPath(p string) string {
	return strings.ReplaceAll(normalizeWindowsPath(p), "/", `\`)
}

// isWindowsDriveRoot 判断是否为盘符根目录。
func isWindowsDriveRoot(p string) bool {
	p = strings.TrimRight(normalizeWindowsPath(p), "/")
	return len(p) == 2 && p[1] == ':'
}

// ensureRemote 惰性探测远端 shell（每个 Repo 只尝试一次成功探测）。
func (r *Repo) ensureRemote(ctx context.Context) {
	if r.remoteHost == "" {
		return
	}
	r.remoteMu.Lock()
	done := r.remoteDetected
	r.remoteMu.Unlock()
	if done {
		return
	}
	dctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sh, err := DetectRemote(dctx, r.remoteHost, r.remoteAuth.Password)
	if err != nil {
		return // 下次命令重试探测
	}
	r.remoteMu.Lock()
	r.remoteShell = sh
	r.remoteDetected = true
	r.remoteMu.Unlock()
}

// remoteCmd 构造通过 ssh 执行的 git 命令。
func (r *Repo) remoteCmd(ctx context.Context, readOnly bool, args ...string) *exec.Cmd {
	r.ensureRemote(ctx)
	r.remoteMu.Lock()
	sh := r.remoteShell
	r.remoteMu.Unlock()

	var command string
	if sh.Windows {
		gitArgs := []string{"-C", toWindowsPath(r.Root), "--no-pager"}
		if readOnly {
			gitArgs = append(gitArgs, "--no-optional-locks")
		}
		gitArgs = append(gitArgs, args...)
		command = windowsGit(sh, gitArgs)
	} else {
		gitArgs := []string{"git", "-C", r.Root, "--no-pager"}
		if readOnly {
			gitArgs = append(gitArgs, "--no-optional-locks")
		}
		gitArgs = append(gitArgs, args...)
		quoted := make([]string, 0, len(gitArgs))
		for _, a := range gitArgs {
			quoted = append(quoted, shellQuote(a))
		}
		command = strings.Join(quoted, " ")
	}
	if isUserCommand(args) {
		// 命令历史里标明这是远端命令，避免和本地操作混淆。
		if fn := r.commandHook(); fn != nil {
			fn("ssh " + r.remoteHost + ": git " + sanitize.Command(args))
		}
	}
	full := remoteSSHArgs(r.remoteHost, r.remoteAuth.Password != "")
	full = append(full, command)
	c := exec.CommandContext(ctx, "ssh", full...)
	c.Env = remoteEnv(r.env, r.remoteAuth.Password)
	prepareProcess(c)
	c.Cancel = func() error {
		terminateTree(c)
		return nil
	}
	c.WaitDelay = 3 * time.Second
	return c
}
