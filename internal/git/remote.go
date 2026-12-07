package git

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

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

// RemotePowerShell 通过 PowerShell -EncodedCommand 在远端执行脚本（UTF-16，避免引号/编码问题）。
func RemotePowerShell(ctx context.Context, host, password, script string) (string, error) {
	enc := encodePowerShell(script)
	return RemoteExec(ctx, host, password, "powershell -NoProfile -NonInteractive -EncodedCommand "+enc)
}

// encodePowerShell 把脚本编码为 PowerShell -EncodedCommand 需要的 UTF-16LE base64。
func encodePowerShell(script string) string {
	buf := make([]byte, 0, len(script)*2)
	for _, r := range script {
		if r > 0xFFFF {
			r -= 0x10000
			hi := 0xD800 + (r >> 10)
			lo := 0xDC00 + (r & 0x3FF)
			buf = append(buf, byte(hi), byte(hi>>8), byte(lo), byte(lo>>8))
			continue
		}
		buf = append(buf, byte(r), byte(r>>8))
	}
	return base64.StdEncoding.EncodeToString(buf)
}

const psPrefix = "$ProgressPreference='SilentlyContinue';$OutputEncoding=[Text.Encoding]::UTF8;[Console]::OutputEncoding=[Text.Encoding]::UTF8;"

// psQuote 用 PowerShell 单引号包裹字符串。
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// cmdQuote 用 cmd 双引号包裹参数。
// 双引号内 & | < > ( ) 均按字面处理；% 只在成对且变量已定义时展开，
// git 的格式串（%H/%P 等）都不会命中环境变量，保持原样即可。
func cmdQuote(s string) string {
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// wrapWindows 在 PowerShell 默认 shell 下用 cmd 执行命令。
func wrapWindows(sh RemoteShell, cmdline string) string {
	if sh.Pwsh {
		return "cmd /c " + psQuote(cmdline)
	}
	return cmdline
}

// isASCII 判断字符串是否全是 ASCII（非 ASCII 走 PowerShell，避免代码页问题）。
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// decodeWindowsOutput 按 Windows 代码页解码命令输出。
func decodeWindowsOutput(s string, sh RemoteShell) string {
	if sh.CodePage == 936 {
		if out, err := simplifiedchinese.GBK.NewDecoder().Bytes([]byte(s)); err == nil {
			return string(out)
		}
	}
	return s
}

// windowsGit 构造远端 Windows 上执行 git 的命令行（cmd 或 PowerShell）。
func windowsGit(sh RemoteShell, args []string) string {
	exe := sh.Git
	if exe == "" {
		exe = "git"
	}
	cmdline := cmdQuote(exe)
	for _, a := range args {
		cmdline += " " + cmdQuote(a)
	}
	if isASCII(cmdline) {
		return wrapWindows(sh, cmdline)
	}
	script := psPrefix + "& " + psQuote(exe)
	for _, a := range args {
		script += " " + psQuote(a)
	}
	script += "; exit $LASTEXITCODE"
	return "powershell -NoProfile -NonInteractive -EncodedCommand " + encodePowerShell(script)
}

// DetectRemote 探测远端类型（POSIX / Windows）、代码页与 git 路径。
func DetectRemote(ctx context.Context, host, password string) (RemoteShell, error) {
	var sh RemoteShell
	out, err := RemoteExec(ctx, host, password, "echo gitc-os:$env:OS:%OS%")
	if err != nil && isSSHConnectError(err) {
		return sh, err
	}
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "windows_nt:%os%"):
		sh = RemoteShell{Windows: true, Pwsh: true}
	case strings.Contains(lower, "$env:os:windows_nt"):
		sh = RemoteShell{Windows: true}
	default:
		// POSIX：确认基本命令可用。
		if _, err := RemoteExec(ctx, host, password, "printf '%s' ok"); err != nil {
			return RemoteShell{}, err
		}
		return RemoteShell{}, nil
	}

	// 控制台代码页（用于解码 cmd 输出）。
	if cpOut, err := RemoteExec(ctx, host, password, wrapWindows(sh, "chcp")); err == nil {
		sh.CodePage = parseCodePage(cpOut)
	}
	// git 位置：先看 PATH，再试常见安装目录。
	if _, err := RemoteExec(ctx, host, password, wrapWindows(sh, "git --version")); err == nil {
		sh.Git = "git"
	} else {
		candidates := []string{
			`C:\Program Files\Git\cmd\git.exe`,
			`C:\Program Files (x86)\Git\cmd\git.exe`,
			`%LOCALAPPDATA%\Programs\Git\cmd\git.exe`,
			`D:\tools\Git\cmd\git.exe`,
		}
		for _, p := range candidates {
			cmd := `if exist "` + p + `" echo GITC_GIT=` + p
			if out, err := RemoteExec(ctx, host, password, wrapWindows(sh, cmd)); err == nil {
				if i := strings.Index(out, "GITC_GIT="); i >= 0 {
					sh.Git = strings.TrimSpace(out[i+len("GITC_GIT="):])
					break
				}
			}
		}
	}
	if sh.Git == "" {
		return sh, ErrRemoteGitMissing
	}
	return sh, nil
}

var codePageRe = regexp.MustCompile(`(\d{3,5})\s*$`)

// parseCodePage 从 chcp 输出中提取代码页数字。
func parseCodePage(out string) int {
	m := codePageRe.FindStringSubmatch(strings.TrimSpace(out))
	if len(m) < 2 {
		return 0
	}
	n := 0
	for _, c := range m[1] {
		n = n*10 + int(c-'0')
	}
	return n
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
func RemoteHome(ctx context.Context, host, password string, sh RemoteShell) (string, error) {
	if sh.Windows {
		out, err := RemoteExec(ctx, host, password, wrapWindows(sh, "echo %USERPROFILE%"))
		if err != nil {
			return "", err
		}
		out = decodeWindowsOutput(out, sh)
		home := normalizeWindowsPath(firstLine(cleanRemoteOutput(out)))
		if home == "" {
			home = "C:/"
		}
		return home, nil
	}
	out, err := RemoteExec(ctx, host, password, `printf '%s' "$HOME"`)
	if err != nil {
		return "", err
	}
	home := cleanRemoteOutput(out)
	if !strings.HasPrefix(home, "/") {
		return "/", nil
	}
	return home, nil
}

// RemoteListDirs 列出远端目录下的子目录。
func RemoteListDirs(ctx context.Context, host, password, dir string, sh RemoteShell) ([]string, error) {
	if dir == "" {
		if sh.Windows {
			dir = "C:/"
		} else {
			dir = "/"
		}
	}
	if sh.Windows {
		return listWindowsDirs(ctx, host, password, dir, sh)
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

// listWindowsDirs 列出 Windows 远端目录（cmd 快路径；非 ASCII 路径走 PowerShell）。
func listWindowsDirs(ctx context.Context, host, password, dir string, sh RemoteShell) ([]string, error) {
	dir = normalizeWindowsPath(dir)
	if !isASCII(dir) {
		script := psPrefix + "$d=" + psQuote(toWindowsPath(dir)) + ";"
		script += "Get-ChildItem -LiteralPath $d -Directory -Force -ErrorAction Stop | ForEach-Object { $_.Name };"
		script += "if ($d -match '^[A-Za-z]:[\\\\/]?$') { Get-PSDrive -PSProvider FileSystem | ForEach-Object { $_.Name + ':' } }"
		out, err := RemotePowerShell(ctx, host, password, script)
		if err != nil {
			return nil, err
		}
		return parseWindowsDirList(out), nil
	}
	// cmd 的 for 与路径统一用反斜杠；盘符根目录为 C:\*。
	w := strings.TrimRight(cmdPath(dir), `\`)
	pattern := w + `\*`
	inner := `(for /d %i in (` + cmdQuote(pattern) + `) do @echo %~nxi)`
	// 先确认目录存在，否则 for /d 在缺失路径上仍返回 0，容易误判为空目录。
	cmdline := `if not exist ` + cmdQuote(w+`\`) + ` (echo GITC_NO_DIR & exit /b 2) else (` + inner + `)`
	out, err := RemoteExec(ctx, host, password, wrapWindows(sh, cmdline))
	if err != nil {
		if strings.Contains(out, "GITC_NO_DIR") {
			return nil, fmt.Errorf("远端目录不存在或无访问权限: %s", dir)
		}
		return nil, err
	}
	decoded := decodeWindowsOutput(out, sh)
	if msg := windowsListErrorMessage(decoded); msg != "" {
		return nil, fmt.Errorf("无法读取远端目录 %s: %s", dir, msg)
	}
	return parseWindowsDirList(decoded), nil
}

// RemoteDrives 返回 Windows 远端存在的盘符（C: D: ...）。
func RemoteDrives(ctx context.Context, host, password string, sh RemoteShell) ([]string, error) {
	if !sh.Windows {
		return nil, nil
	}
	cmdline := `(for %d in (A B C D E F G H) do @if exist %d:\ @echo %d:)`
	out, err := RemoteExec(ctx, host, password, wrapWindows(sh, cmdline))
	if err != nil {
		return nil, err
	}
	return parseWindowsDrives(decodeWindowsOutput(out, sh)), nil
}

// parseWindowsDrives 解析盘符列表（去重、排序）。
func parseWindowsDrives(out string) []string {
	var drives []string
	seen := map[string]bool{}
	for _, line := range strings.Split(out, string(rune(10))) {
		name := strings.ToUpper(strings.TrimSpace(strings.TrimRight(line, "\r")))
		if len(name) != 2 || name[1] != ':' || name[0] < 'A' || name[0] > 'Z' {
			continue
		}
		if !seen[name] {
			seen[name] = true
			drives = append(drives, name)
		}
	}
	sort.Strings(drives)
	return drives
}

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
		if r.OnCommand != nil {
			r.OnCommand("ssh " + r.remoteHost + ": git " + sanitize.Command(args))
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
