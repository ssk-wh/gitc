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
