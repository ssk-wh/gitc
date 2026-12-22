// Package git 封装对系统 git 的调用：仓库发现、日志/引用/状态读取与各类操作。
// 所有命令都通过参数数组传递（不经 shell），并对子进程做整组取消。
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
	"sync"
	"time"

	"github.com/ssk-wh/gitc/internal/sanitize"
)

// MinVersion 是支持的最低 git 版本。
const MinVersion = "2.20"

// ErrNotRepoRoot 表示当前目录位于某个仓库的子目录中，但自身不是仓库根目录。
// gitc 不向上级目录寻找仓库，避免误把父级仓库当成当前项目。
var ErrNotRepoRoot = errors.New("当前目录不是 git 仓库（位于父级仓库的子目录中）")

// Repo 表示一个已发现的 git 仓库。
type Repo struct {
	Root      string // 工作区根目录
	GitDir    string // 当前 worktree 的 git 目录（状态文件所在）
	CommonDir string // 共享 git 目录（refs 所在）
	env       []string
	// remoteHost 非空时通过 ssh 在远端执行 git 命令。
	remoteHost string
	// remoteAuth 为远程仓库的认证信息（仅内存）。
	remoteAuth RemoteAuth
	// 远端 shell 探测结果（惰性探测，仅一次成功探测）。
	remoteMu       sync.Mutex
	remoteShell    RemoteShell
	remoteDetected bool
	// 可选的常驻会话（UI 建立），只读命令优先走会话。
	remoteSess *RemoteSession
	// OnCommand 在每次执行 git 子命令时回调（用于 UI 命令历史）。
	hookMu    sync.RWMutex
	OnCommand func(string)
}

// SetCommandHook 设置命令执行回调。
func (r *Repo) SetCommandHook(fn func(string)) {
	r.hookMu.Lock()
	r.OnCommand = fn
	r.hookMu.Unlock()
}

// commandHook 读取当前命令回调；缓存仓库可能被后台命令并发使用。
func (r *Repo) commandHook() func(string) {
	r.hookMu.RLock()
	fn := r.OnCommand
	r.hookMu.RUnlock()
	return fn
}

func (r *Repo) notify(args []string) {
	fn := r.commandHook()
	if fn == nil {
		return
	}
	line := "git " + sanitize.Command(args)
	fn(line)
}

// GitError 保留命令与输出，并在展示时脱敏。
type GitError struct {
	Args   []string
	Output string
	Err    error
}

func (e *GitError) Error() string {
	command := "git " + sanitize.Command(e.Args)
	cause := sanitize.Line(fmt.Sprint(e.Err))
	out := strings.TrimSpace(sanitize.Secrets(sanitize.Text(e.Output)))
	if out == "" {
		return fmt.Sprintf("%s: %s", command, cause)
	}
	return fmt.Sprintf("%s: %s\n%s", command, cause, out)
}

func (e *GitError) Unwrap() error { return e.Err }

// Open 在 dir 中查找仓库根目录并校验 git 版本。
func Open(dir string) (*Repo, error) {
	if dir == "" {
		dir = "."
	}
	abs, err := absPath(dir)
	if err != nil {
		return nil, err
	}
	// 先检查 git 是否可用及版本。
	verOut, err := exec.Command("git", "version").Output() //nolint:gosec // 固定命令
	if err != nil {
		return nil, fmt.Errorf("未找到可用的 git，请先安装 git >= %s: %w", MinVersion, err)
	}
	if ver := ParseVersion(string(verOut)); ver != "" && !VersionAtLeast(ver, MinVersion) {
		return nil, fmt.Errorf("git 版本过低（%s），需要 >= %s", ver, MinVersion)
	}

	r := &Repo{
		env: buildEnv(),
	}
	out, err := r.runRaw(context.Background(), abs, "rev-parse", "--show-toplevel", "--git-dir", "--git-common-dir")
	if err != nil {
		return nil, fmt.Errorf("当前目录不是 git 仓库: %w", err)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) < 3 {
		return nil, errors.New("无法解析仓库路径")
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	r.Root = lines[0]
	r.GitDir = resolvePath(r.Root, lines[1])
	r.CommonDir = resolvePath(r.Root, lines[2])
	if !sameDir(abs, r.Root) {
		return nil, fmt.Errorf("%w（仓库根目录：%s）", ErrNotRepoRoot, r.Root)
	}
	return r, nil
}

// sameDir 判断两个路径是否指向同一目录（兼容符号链接与大小写）。
func sameDir(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ai, err1 := os.Stat(a)
	bi, err2 := os.Stat(b)
	if err1 == nil && err2 == nil {
		return os.SameFile(ai, bi)
	}
	return false
}

// ParseVersion 从 "git version 2.43.0.windows.1" 提取 "2.43.0"。
func ParseVersion(s string) string {
	fields := strings.Fields(s)
	if len(fields) < 3 {
		return ""
	}
	v := fields[2]
	// 只保留数字与点
	var b strings.Builder
	for _, c := range v {
		if (c >= '0' && c <= '9') || c == '.' {
			b.WriteRune(c)
		} else {
			break
		}
	}
	return strings.Trim(b.String(), ".")
}

// VersionAtLeast 比较点分版本号。
func VersionAtLeast(v, min string) bool {
	pa := strings.Split(v, ".")
	pb := strings.Split(min, ".")
	for i := 0; i < len(pb); i++ {
		var a, b int
		if i < len(pa) {
			_, _ = fmt.Sscanf(pa[i], "%d", &a)
		}
		_, _ = fmt.Sscanf(pb[i], "%d", &b)
		if a != b {
			return a > b
		}
	}
	return true
}

// IsNotRepoError 判断错误是否确实是“当前目录不是 git 仓库”。
// 版本过低、缺少 git、权限（dubious ownership）等属于其它问题，不能当成非仓库。
func IsNotRepoError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNotRepoRoot) {
		return true
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "not a git repository") ||
		strings.Contains(s, "not a git dir")
}

func buildEnv() []string {
	env := os.Environ()
	// 去掉可能影响输出的变量后追加统一设置。
	drop := []string{"GIT_PAGER=", "GIT_TERMINAL_PROMPT=", "LC_ALL=", "LANG=", "GIT_OPTIONAL_LOCKS="}
	filtered := env[:0]
	for _, e := range env {
		skip := false
		for _, d := range drop {
			if strings.HasPrefix(e, d) {
				skip = true
				break
			}
		}
		if !skip {
			filtered = append(filtered, e)
		}
	}
	return append(filtered,
		"GIT_PAGER=cat",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"LC_ALL=C",
		"LANG=C",
	)
}

func absPath(p string) (string, error) {
	return filepath.Abs(p)
}

func resolvePath(base, p string) string {
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(base, p))
}

// cmd 构造 git 命令。readOnly 为 true 时附加 --no-optional-locks。
func (r *Repo) cmd(ctx context.Context, readOnly bool, args ...string) *exec.Cmd {
	if r.remoteHost != "" {
		return r.remoteCmd(ctx, readOnly, args...)
	}
	full := make([]string, 0, len(args)+4)
	full = append(full, "-C", r.Root, "--no-pager")
	if readOnly {
		full = append(full, "--no-optional-locks")
	}
	full = append(full, args...)
	if isUserCommand(args) {
		r.notify(args)
	}
	c := exec.CommandContext(ctx, "git", full...)
	c.Env = r.env
	prepareProcess(c)
	// 取消时整组终止，避免 ssh/git-remote-* 残留。
	c.Cancel = func() error {
		terminateTree(c)
		return nil
	}
	c.WaitDelay = 3 * time.Second
	return c
}

func (r *Repo) run(ctx context.Context, readOnly bool, args ...string) (string, error) {
	if r.remoteHost != "" && sessionEligible(args) {
		if sess := r.session(); sess != nil {
			full := args
			if readOnly {
				full = append([]string{"--no-optional-locks"}, args...)
			}
			out, err := sess.Git(r.Root, full)
			var ge *GitError
			if err == nil || errors.As(err, &ge) {
				return out, err
			}
			// 会话传输层故障：丢弃会话并退回一次性 ssh。
			r.clearSession()
		}
	}
	c := r.cmd(ctx, readOnly, args...)
	var outBuf, errBuf bytes.Buffer
	c.Stdout = &outBuf
	c.Stderr = &errBuf
	err := c.Run()
	if err != nil {
		return outBuf.String(), &GitError{Args: args, Output: errBuf.String() + outBuf.String(), Err: err}
	}
	return outBuf.String(), nil
}

// SetRemoteSession 绑定常驻会话，只读命令优先复用它。
func (r *Repo) SetRemoteSession(s *RemoteSession) {
	r.remoteMu.Lock()
	r.remoteSess = s
	r.remoteMu.Unlock()
}

func (r *Repo) session() *RemoteSession {
	r.remoteMu.Lock()
	defer r.remoteMu.Unlock()
	return r.remoteSess
}

func (r *Repo) clearSession() {
	r.remoteMu.Lock()
	r.remoteSess = nil
	r.remoteMu.Unlock()
}

// sessionEligible 判断命令是否适合走常驻会话（只读、无 stdin、输出适中）。
func sessionEligible(args []string) bool {
	switch gitSubcommand(args) {
	case "status", "for-each-ref", "rev-parse", "symbolic-ref", "log", "show", "diff",
		"cat-file", "stash", "worktree", "describe", "config", "ls-files", "rev-list":
		return true
	}
	return false
}

func (r *Repo) runInput(ctx context.Context, input string, args ...string) (string, error) {
	c := r.cmd(ctx, false, args...)
	c.Stdin = strings.NewReader(input)
	var outBuf, errBuf bytes.Buffer
	c.Stdout = &outBuf
	c.Stderr = &errBuf
	err := c.Run()
	if err != nil {
		return outBuf.String(), &GitError{Args: args, Output: errBuf.String() + outBuf.String(), Err: err}
	}
	return outBuf.String(), nil
}

// runRaw 用于未建立 Repo 时的仓库发现。
func (r *Repo) runRaw(ctx context.Context, dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir, "--no-pager"}, args...)
	c := exec.CommandContext(ctx, "git", full...)
	c.Env = r.env
	prepareProcess(c)
	c.Cancel = func() error {
		terminateTree(c)
		return nil
	}
	c.WaitDelay = 3 * time.Second
	out, err := c.CombinedOutput()
	if err != nil {
		return string(out), &GitError{Args: args, Output: string(out), Err: err}
	}
	return string(out), nil
}

// Name 返回仓库目录名。
func (r *Repo) Name() string {
	name := filepath.Base(filepath.Clean(r.Root))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "repo"
	}
	return name
}

// gitSubcommand 跳过 -c 等全局选项，返回真正的子命令。
func gitSubcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-c" {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a
	}
	return ""
}

// isUserCommand 只记录用户主动触发的写操作，避免自动刷新命令刷屏。
func isUserCommand(args []string) bool {
	sub := gitSubcommand(args)
	switch sub {
	case "add", "rm", "mv", "commit", "merge", "rebase", "cherry-pick", "revert",
		"reset", "checkout", "switch", "branch", "tag", "clean", "restore",
		"push", "pull", "fetch":
		return true
	case "worktree":
		// worktree list 是只读查询（后台定时刷新会调用），不写入命令历史。
		for i := 0; i < len(args); i++ {
			if args[i] != "worktree" {
				continue
			}
			for _, a := range args[i+1:] {
				if strings.HasPrefix(a, "-") {
					continue
				}
				return a != "list"
			}
			return false
		}
		return false
	case "stash":
		// 只记录 stash 的写操作
		for i := 0; i < len(args); i++ {
			switch args[i] {
			case "push", "apply", "pop", "drop", "clear", "save":
				return true
			}
		}
	}
	return false
}
