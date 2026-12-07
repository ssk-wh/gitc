package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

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
// 需要提前配置好免密登录（密钥或 ssh-agent）；连接失败会在首次读写时报错。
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
	full := []string{
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		r.remoteHost,
		"--",
		strings.Join(quoted, " "),
	}
	if isUserCommand(args) {
		r.notify(args)
	}
	c := exec.CommandContext(ctx, "ssh", full...)
	c.Env = r.env
	prepareProcess(c)
	c.Cancel = func() error {
		terminateTree(c)
		return nil
	}
	c.WaitDelay = 3 * time.Second
	return c
}
