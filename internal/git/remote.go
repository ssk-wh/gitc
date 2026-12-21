package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ssk-wh/gitc/internal/sanitize"
)

// ErrRemoteGitMissing 表示远端是 Windows 但没有找到可用的 git。
var ErrRemoteGitMissing = errors.New("远端未找到 git，请安装 Git for Windows 或把 git 加入 PATH")

// RemoteShell 描述远端 shell 环境。
type RemoteShell struct {
	Windows  bool // Windows 主机（默认 shell 为 cmd 或 PowerShell）
	Pwsh     bool // Windows 默认 shell 是 PowerShell
	CodePage int  // Windows 控制台代码页（936 表示 GBK）
	Git      string
}

// IsZero 判断是否尚未探测。
func (s RemoteShell) IsZero() bool { return !s.Windows && s.CodePage == 0 && s.Git == "" }

// RemoteAuth 是远程 SSH 认证信息，仅保存在内存中，不落盘。
type RemoteAuth struct {
	Password string
}

// SetRemoteAuth 设置远程仓库的认证方式。
func (r *Repo) SetRemoteAuth(a RemoteAuth) { r.remoteAuth = a }

// SetRemoteShell 设置已探测到的远端 shell 环境，避免重复探测。
func (r *Repo) SetRemoteShell(s RemoteShell) {
	r.remoteMu.Lock()
	r.remoteShell = s
	r.remoteDetected = true
	r.remoteMu.Unlock()
}

// IsRemoteSpec 判断项目路径是否为远程 SSH 规范：
//
//	git@host:/path
//	git@host:C:/path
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
	// 取第一个冒号：Windows 路径自带盘符冒号（C:/...），不能取最后一个。
	i := strings.Index(spec, ":")
	if i <= 0 || i == len(spec)-1 {
		return "", "", false
	}
	host, path = spec[:i], spec[i+1:]
	if !strings.Contains(host, "@") {
		return "", "", false
	}
	path = strings.ReplaceAll(path, "\\", "/")
	if !strings.HasPrefix(path, "/") && !isWindowsAbsPath(path) {
		return "", "", false
	}
	return host, path, true
}

// isWindowsAbsPath 判断是否为 C:/dir 形式。
func isWindowsAbsPath(p string) bool {
	if len(p) < 3 || p[1] != ':' {
		return false
	}
	c := p[0]
	if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
		return false
	}
	return p[2] == '/'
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
		return nil, fmt.Errorf("无效的远程仓库地址 %q（示例：git@host:/path 或 git@host:C:/path）", spec)
	}
	return &Repo{Root: path, remoteHost: host, env: os.Environ()}, nil
}

// shellQuote 用单引号包裹参数，供远端 POSIX shell 解析。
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

// RemoteExec 通过 ssh 在远端执行一条命令（POSIX shell 语法或 Windows shell 命令）。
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
	var outBuf, errBuf bytes.Buffer
	c.Stdout = &outBuf
	c.Stderr = &errBuf
	if err := c.Run(); err != nil {
		return outBuf.String(), &RemoteError{Host: host, Output: errBuf.String() + outBuf.String(), Err: err}
	}
	// 成功时只返回 stdout：Windows OpenSSH 会在关闭连接时把
	// "close - IO is still pending on closed socket" 等诊断写到 stderr，
	// 混进目录列表会被误当成条目。
	return outBuf.String(), nil
}
