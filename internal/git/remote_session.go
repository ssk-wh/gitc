package git

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// RemoteSession 是 Windows 远端上常驻的一条 PowerShell 会话。
// 目录浏览复用同一条 ssh 连接，避免每切一级目录都重新握手和启动 PowerShell。
type RemoteSession struct {
	host     string
	password string
	sh       RemoteShell

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader

	errMu  sync.Mutex
	errBuf string

	mu   sync.Mutex // 串行化命令
	seq  int
	dead bool

	closeOnce sync.Once
}

const sessionInitTimeout = 20 * time.Second

// OpenRemoteSession 建立常驻 PowerShell 会话（仅 Windows 远端）。
func OpenRemoteSession(host, password string, sh RemoteShell) (*RemoteSession, error) {
	if !sh.Windows {
		return nil, errors.New("仅 Windows 远端支持常驻会话")
	}
	args := remoteSSHArgs(host, password != "")
	args = append(args, wrapWindows(sh, "powershell -NoProfile -NonInteractive -Command -"))
	c := exec.CommandContext(context.Background(), "ssh", args...)
	c.Env = remoteEnv(os.Environ(), password)
	prepareProcess(c)
	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := c.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	s := &RemoteSession{
		host: host, password: password, sh: sh,
		cmd: c, stdin: stdin, stdout: bufio.NewReaderSize(stdout, 64*1024),
	}
	go s.drainStderr(stderr)
	go func() { _ = c.Wait() }()

	if _, err := s.Exec(sessionInitScript(), sessionInitTimeout); err != nil {
		s.Close()
		return nil, fmt.Errorf("启动远端会话失败: %w", err)
	}
	return s, nil
}

// sessionInitScript 关闭进度输出并统一 UTF-8 输出。
func sessionInitScript() string {
	return "$ProgressPreference='SilentlyContinue';" +
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8;" +
		"$OutputEncoding=[Text.Encoding]::UTF8;" +
		"Write-Output '__GITC_SESSION_READY__'"
}

func (s *RemoteSession) drainStderr(r io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			s.errMu.Lock()
			s.errBuf += string(buf[:n])
			if len(s.errBuf) > 8192 {
				s.errBuf = s.errBuf[len(s.errBuf)-8192:]
			}
			s.errMu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (s *RemoteSession) stderrTail() string {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return strings.TrimSpace(s.errBuf)
}

// Exec 发送一段 PowerShell 脚本并读取到结束标记。
func (s *RemoteSession) Exec(script string, timeout time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead {
		return "", errors.New("远端会话已关闭")
	}
	s.seq++
	marker := fmt.Sprintf("__GITC_DONE_%d_%d__", os.Getpid(), s.seq)
	payload := script + "\nWrite-Output '" + marker + "'\n"
	if _, err := io.WriteString(s.stdin, payload); err != nil {
		s.markDead()
		return "", fmt.Errorf("写入远端会话失败: %w", err)
	}

	type result struct {
		lines []string
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		var lines []string
		for {
			line, err := s.stdout.ReadString('\n')
			if err != nil {
				ch <- result{err: err}
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == marker {
				ch <- result{lines: lines}
				return
			}
			lines = append(lines, line)
		}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			s.markDead()
			msg := s.stderrTail()
			if msg != "" {
				return strings.Join(r.lines, "\n"), fmt.Errorf("远端会话中断: %v\n%s", r.err, msg)
			}
			return strings.Join(r.lines, "\n"), fmt.Errorf("远端会话中断: %w", r.err)
		}
		return strings.Join(r.lines, "\n"), nil
	case <-time.After(timeout):
		s.markDead()
		s.Close()
		return "", errors.New("远端命令超时")
	}
}

func (s *RemoteSession) markDead() {
	s.dead = true
}

// Close 关闭会话（幂等）。
func (s *RemoteSession) Close() {
	s.closeOnce.Do(func() {
		s.dead = true
		_ = s.stdin.Close()
		terminateTree(s.cmd)
	})
}

// Alive 判断会话是否仍可用。
func (s *RemoteSession) Alive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.dead
}

// base64Path 返回 UTF-8 路径的 base64，避免 PowerShell stdin 的代码页问题。
func base64Path(p string) string {
	return base64.StdEncoding.EncodeToString([]byte(p))
}

// pathExpr 返回从 base64 还原路径的 PowerShell 表达式。
func pathExpr(p string) string {
	return "[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + base64Path(p) + "'))"
}

// ListDirs 列出远端目录的子目录（复用会话）。
func (s *RemoteSession) ListDirs(dir string) ([]string, error) {
	if dir == "" {
		dir = "C:/"
	}
	// 注意：会话脚本必须保持纯 ASCII。PowerShell stdin 按控制台代码页解码，
	// 非 ASCII 字符（尤其奇数个 UTF-8 字节）可能吞掉后面的引号导致命令卡住。
	script := "$d=" + pathExpr(toWindowsPath(dir)) + ";" +
		"try {" +
		"if (-not (Test-Path -LiteralPath $d)) { throw 'GITC_DIR_NOT_FOUND' };" +
		"Get-ChildItem -LiteralPath $d -Directory -Force -ErrorAction Stop | ForEach-Object { $_.Name }" +
		"} catch { Write-Output 'GITC_ERR'; Write-Output $_.Exception.Message }"
	out, err := s.Exec(script, 15*time.Second)
	if err != nil {
		return nil, err
	}
	var dirs []string
	lines := strings.Split(out, string(rune(10)))
	if len(lines) > 0 && lines[0] == "GITC_ERR" {
		msg := ""
		if len(lines) > 1 {
			msg = strings.TrimSpace(lines[1])
		}
		if msg == "" {
			msg = "无法读取目录"
		}
		if msg == "GITC_DIR_NOT_FOUND" {
			msg = "目录不存在或无访问权限"
		}
		return nil, fmt.Errorf("%s: %s", msg, dir)
	}
	seen := map[string]bool{}
	for _, line := range lines {
		name := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if name == "" || strings.HasPrefix(name, ".") || isSSHNoiseLine(name) || seen[name] {
			continue
		}
		if len(name) == 2 && name[1] == ':' {
			continue
		}
		seen[name] = true
		dirs = append(dirs, name)
	}
	sort.Strings(dirs)
	return dirs, nil
}

// Git 在会话中执行一次 git 命令（参数经 base64 传递，避免引号/编码问题）。
func (s *RemoteSession) Git(repoRoot string, args []string) (string, error) {
	gitExe := s.sh.Git
	if gitExe == "" {
		gitExe = "git"
	}
	var b strings.Builder
	b.WriteString("$d=" + pathExpr(toWindowsPath(repoRoot)) + ";")
	b.WriteString("$a=@();")
	for _, a := range args {
		b.WriteString("$a+=(" + pathExpr(a) + ");")
	}
	b.WriteString("& " + psQuote(gitExe) + " -C $d --no-pager @a 2>&1;")
	b.WriteString("$c=$LASTEXITCODE;Write-Output ('GITC_EXIT=' + $c)")
	out, err := s.Exec(b.String(), 90*time.Second)
	if err != nil {
		return out, err
	}
	// 结束标记可能紧跟在 -z 输出的 NUL 之后（同一行），按最后一次出现截取。
	const exitMark = "GITC_EXIT="
	idx := strings.LastIndex(out, exitMark)
	if idx < 0 {
		return out, errors.New("远端会话未返回退出码")
	}
	code := 0
	for _, ch := range out[idx+len(exitMark):] {
		if ch < '0' || ch > '9' {
			break
		}
		code = code*10 + int(ch-'0')
	}
	// 只去掉换行，保留 -z 输出末尾的 NUL。
	body := strings.TrimRight(out[:idx], "\r\n")
	if code != 0 {
		return body, &GitError{Args: args, Output: body, Err: fmt.Errorf("exit status %d", code)}
	}
	return body, nil
}

// State 检测远端仓库是否处于 merge/rebase/cherry-pick/revert 中。
func (s *RemoteSession) State(repoRoot string) (string, error) {
	gitExe := s.sh.Git
	if gitExe == "" {
		gitExe = "git"
	}
	// 普通仓库直接看 .git 目录，避免再启动一次 git 进程。
	script := "$d=" + pathExpr(toWindowsPath(repoRoot)) + ";" +
		"$gd=Join-Path $d '.git';" +
		"if (Test-Path -LiteralPath $gd -PathType Container) { $g=$gd } " +
		"else { $g=(& " + psQuote(gitExe) + " -C $d rev-parse --absolute-git-dir 2>$null).Trim() };" +
		"if (-not $g) { '' }" +
		"elseif (Test-Path (Join-Path $g 'rebase-merge')) { '" + StateRebase + "' }" +
		"elseif (Test-Path (Join-Path $g 'rebase-apply')) { '" + StateRebase + "' }" +
		"elseif (Test-Path (Join-Path $g 'MERGE_HEAD')) { '" + StateMerge + "' }" +
		"elseif (Test-Path (Join-Path $g 'CHERRY_PICK_HEAD')) { '" + StateCherryPick + "' }" +
		"elseif (Test-Path (Join-Path $g 'REVERT_HEAD')) { '" + StateRevert + "' }" +
		"else { '' }"
	out, err := s.Exec(script, 20*time.Second)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Drives 返回远端盘符（复用会话）。
func (s *RemoteSession) Drives() ([]string, error) {
	script := "try { Get-PSDrive -PSProvider FileSystem | ForEach-Object { $_.Name + ':' } }" +
		" catch { Write-Output 'GITC_ERR'; Write-Output $_.Exception.Message }"
	out, err := s.Exec(script, 15*time.Second)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(out, string(rune(10)))
	if len(lines) > 0 && lines[0] == "GITC_ERR" {
		return nil, errors.New("无法读取远端盘符")
	}
	return parseWindowsDrives(out), nil
}
