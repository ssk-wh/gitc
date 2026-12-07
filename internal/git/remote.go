package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ssk-wh/gitc/internal/sanitize"
)

// ErrRemoteWindows 表示远端是 Windows 主机，当前只支持 POSIX 远端。
var ErrRemoteWindows = errors.New("远程主机是 Windows，暂不支持；请使用 Linux/macOS 远端")

// RemoteAuth 是远程 SSH 认证信息，仅保存在内存中，不落盘。
type RemoteAuth struct {
	Password string
}

// SetRemoteAuth 设置远程仓库的认证方式。
func (r *Repo) SetRemoteAuth(a RemoteAuth) { r.remoteAuth = a }

// IsRemoteSpec 判断项目路径是否为远程 SSH 规范：
//
//	git@host:/path
//	ssh://git@host/path
func IsRemoteSpec(spec string) bool {
	_, _, ok := ParseRemoteSpec(spec)
	return ok
}

// ParseRemoteSpec 解析远程仓库地址，返回 ssh 主机与远端仓库路径。
func ParseRemoteSpec(spec string) (host, path string, ok bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", "", false
	}
	if strings.HasPrefix(spec, "ssh://") {
		rest := strings.TrimPrefix(spec, "ssh://")
		i := strings.Index(rest, "/")
		if i <= 0 || i == len(rest)-1 {
			return "", "", false
		}
		return rest[:i], "/" + rest[i+1:], true
	}
	i := strings.LastIndex(spec, ":")
	if i <= 0 || i == len(spec)-1 {
		return "", "", false
	}
	host, path = spec[:i], spec[i+1:]
	if !strings.Contains(host, "@") || !strings.HasPrefix(path, "/") {
		return "", "", false
	}
	return host, path, true
}

// RemoteLabel 返回远程项目的展示名（host:目录名）。
func RemoteLabel(spec string) (string, bool) {
	host, p, ok := ParseRemoteSpec(spec)
	if !ok {
		return "", false
	}
	base := filepath.Base(p)
	if base == "/" || base == "." || base == "" {
		base = p
	}
	return host + ":" + base, true
}

// RemoteSpec 返回远程仓库的 ssh 规范；本地仓库返回空。
func (r *Repo) RemoteSpec() string {
	if r.remoteHost == "" {
		return ""
	}
	return r.remoteHost + ":" + r.Root
}

// OpenLocation 按地址打开仓库：ssh 规范走远程，其余按本地目录处理。
func OpenLocation(spec string) (*Repo, error) {
	if IsRemoteSpec(spec) {
		return OpenRemote(spec)
	}
	return Open(spec)
}

// OpenRemote 打开一个远程仓库（所有 git 命令通过 ssh 在远端执行）。
// 免密登录（密钥或 ssh-agent）可直接使用；需要密码时通过 SetRemoteAuth 注入。
func OpenRemote(spec string) (*Repo, error) {
	host, path, ok := ParseRemoteSpec(spec)
	if !ok {
		return nil, fmt.Errorf("无效的远程仓库地址 %q（示例：git@host:/path 或 ssh://git@host/path）", spec)
	}
	return &Repo{Root: path, remoteHost: host, env: os.Environ()}, nil
}

// shellQuote 用单引号包裹参数，供远端 shell 解析。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// remoteSSHArgs 构造 ssh 参数（不含远端命令）。
func remoteSSHArgs(host string, withPassword bool) []string {
	args := []string{
		"-T",
		"-o", "ConnectTimeout=10",
		// 首次连接自动记录主机密钥，之后仍校验，避免非交互场景卡在确认提示。
		"-o", "StrictHostKeyChecking=accept-new",
	}
	if withPassword {
		args = append(args,
			"-o", "NumberOfPasswordPrompts=1",
			"-o", "PreferredAuthentications=publickey,password,keyboard-interactive",
		)
	} else {
		args = append(args, "-o", "BatchMode=yes")
	}
	return append(args, host, "--")
}

// remoteEnv 在需要密码时注入 SSH_ASKPASS 环境，让非交互 ssh 能读取内存中的密码。
func remoteEnv(base []string, password string) []string {
	if password == "" {
		return base
	}
	env := append([]string(nil), base...)
	if exe, err := os.Executable(); err == nil {
		env = append(env,
			"SSH_ASKPASS="+exe,
			"SSH_ASKPASS_REQUIRE=force",
		)
	}
	if os.Getenv("DISPLAY") == "" {
		env = append(env, "DISPLAY=:0")
	}
	return append(env,
		"GITC_SSH_ASKPASS=1",
		"GITC_SSH_PASSWORD="+password,
	)
}

// RemoteNeedsPassword 判断连接失败是否因为缺少交互式认证。
func RemoteNeedsPassword(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "permission denied") ||
		strings.Contains(s, "no more authentication methods") ||
		strings.Contains(s, "no supported authentication methods")
}

// RemoteError 是 ssh（非 git 子命令）执行失败的错误，展示为 ssh host: ...。
type RemoteError struct {
	Host   string
	Output string
	Err    error
}

func (e *RemoteError) Error() string {
	cause := sanitize.Line(fmt.Sprint(e.Err))
	out := strings.TrimSpace(sanitize.Secrets(sanitize.Text(e.Output)))
	if out == "" {
		return fmt.Sprintf("ssh %s: %s", e.Host, cause)
	}
	return fmt.Sprintf("ssh %s: %s\n%s", e.Host, cause, out)
}

func (e *RemoteError) Unwrap() error { return e.Err }

// RemoteExec 通过 ssh 在远端执行一条 shell 命令（列目录、探测仓库等）。
func RemoteExec(ctx context.Context, host, password, command string) (string, error) {
	args := remoteSSHArgs(host, password != "")
	args = append(args, command)
	c := exec.CommandContext(ctx, "ssh", args...)
	c.Env = remoteEnv(os.Environ(), password)
	prepareProcess(c)
	c.Cancel = func() error {
		terminateTree(c)
		return nil
	}
	c.WaitDelay = 3 * time.Second
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	if err := c.Run(); err != nil {
		return out.String(), &RemoteError{Host: host, Output: out.String(), Err: err}
	}
	return out.String(), nil
}

// RemoteOS 探测远端 shell 类型："windows" 或 "posix"。
// 用 cmd 特有的 %OS% 展开做判断，POSIX 远端会原样输出或报错。
func RemoteOS(ctx context.Context, host, password string) (string, error) {
	out, err := RemoteExec(ctx, host, password, "cmd /c echo %OS%")
	if err == nil && strings.Contains(out, "Windows_NT") {
		return "windows", nil
	}
	// 网络层失败没必要再探测一次，避免超时等待翻倍。
	if err != nil && isSSHConnectError(err) {
		return "", err
	}
	if _, err := RemoteExec(ctx, host, password, "printf '%s' ok"); err != nil {
		return "", err
	}
	return "posix", nil
}

// isSSHConnectError 判断错误是否发生在建立连接阶段（而不是命令不存在）。
func isSSHConnectError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, needle := range []string{
		"connection timed out", "connection refused", "no route to host",
		"network is unreachable", "could not resolve hostname",
		"connection closed", "connection reset", "operation timed out",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

// RemoteHome 返回远端用户的 home 目录。
func RemoteHome(ctx context.Context, host, password string) (string, error) {
	out, err := RemoteExec(ctx, host, password, `printf '%s' "$HOME"`)
	if err != nil {
		return "", err
	}
	home := strings.TrimSpace(out)
	if !strings.HasPrefix(home, "/") {
		return "/", nil
	}
	return home, nil
}

// RemoteListDirs 列出远端目录下的子目录（隐藏目录不展示）。
func RemoteListDirs(ctx context.Context, host, password, dir string) ([]string, error) {
	if dir == "" {
		dir = "/"
	}
	out, err := RemoteExec(ctx, host, password, "cd "+shellQuote(dir)+" && ls -1Ap")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, line := range strings.Split(out, string(rune(10))) {
		line = strings.TrimRight(line, "\r")
		if !strings.HasSuffix(line, "/") {
			continue
		}
		name := strings.TrimSuffix(line, "/")
		if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
			continue
		}
		dirs = append(dirs, name)
	}
	sort.Strings(dirs)
	return dirs, nil
}

// RemoteGitRoot 返回远端目录所在仓库的根目录（用于校验所选目录）。
func RemoteGitRoot(ctx context.Context, host, password, dir string) (string, error) {
	out, err := RemoteExec(ctx, host, password, "git -C "+shellQuote(dir)+" rev-parse --show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// remoteCmd 构造通过 ssh 执行的 git 命令。
func (r *Repo) remoteCmd(ctx context.Context, readOnly bool, args ...string) *exec.Cmd {
	gitArgs := []string{"git", "-C", r.Root, "--no-pager"}
	if readOnly {
		gitArgs = append(gitArgs, "--no-optional-locks")
	}
	gitArgs = append(gitArgs, args...)
	quoted := make([]string, 0, len(gitArgs))
	for _, a := range gitArgs {
		quoted = append(quoted, shellQuote(a))
	}
	full := remoteSSHArgs(r.remoteHost, r.remoteAuth.Password != "")
	full = append(full, strings.Join(quoted, " "))
	if isUserCommand(args) {
		r.notify(args)
	}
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
