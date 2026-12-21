package git

import (
	"context"
	"encoding/base64"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
)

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
