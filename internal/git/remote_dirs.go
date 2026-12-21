package git

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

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
