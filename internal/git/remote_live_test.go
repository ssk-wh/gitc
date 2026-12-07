package git

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveWindowsListing 在真实 Windows 远端验证 home、目录列表（GBK 解码）与盘符。
func TestLiveWindowsListing(t *testing.T) {
	host, tmp := os.Getenv("GITC_LIVE_WIN"), os.Getenv("GITC_LIVE_WIN_TMP")
	if host == "" || tmp == "" {
		t.Skip("set GITC_LIVE_WIN and GITC_LIVE_WIN_TMP to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sh, err := DetectRemote(ctx, host, "")
	if err != nil && err != ErrRemoteGitMissing {
		t.Skipf("远端不可用: %v", err)
	}
	if !sh.Windows {
		t.Skip("远端不是 Windows")
	}
	home, err := RemoteHome(ctx, host, "", sh)
	if err != nil || !strings.HasPrefix(home, "C:/") {
		t.Fatalf("home = %q, err=%v", home, err)
	}
	dirs, err := RemoteListDirs(ctx, host, "", home, sh)
	if err != nil || len(dirs) == 0 {
		t.Fatalf("home 列表 = %v, err=%v", dirs, err)
	}

	name := "gitc测试目录"
	setup := "New-Item -ItemType Directory -Force -Path (Join-Path " + psQuote(tmp) + " " + psQuote(name) + ") | Out-Null"
	if _, err := RemotePowerShell(ctx, host, "", setup); err != nil {
		t.Fatalf("创建中文目录失败: %v", err)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = RemoteExec(c, host, "", "rmdir "+cmdQuote(tmp+name))
	}()
	dirs, err = RemoteListDirs(ctx, host, "", normalizeWindowsPath(tmp), sh)
	if err != nil {
		t.Fatalf("TEMP 列表失败: %v", err)
	}
	found := false
	for _, d := range dirs {
		if d == name {
			found = true
		}
	}
	if !found {
		t.Fatalf("中文目录未正确解码: %v", dirs)
	}

	rootDirs, err := RemoteListDirs(ctx, host, "", "C:/", sh)
	if err != nil {
		t.Fatalf("盘符根目录列表失败: %v", err)
	}
	hasUsers := false
	for _, d := range rootDirs {
		if d == "Users" {
			hasUsers = true
		}
	}
	if !hasUsers {
		t.Fatalf("C:/ 列表缺少 Users: %v", rootDirs)
	}
}

// TestLiveWindowsCommandQuoting 在真实 Windows 远端验证 cmd 参数转义与 PowerShell 兜底。
// 需要 GITC_LIVE_WIN=user@host 与 GITC_LIVE_WIN_TMP=C:\Users\x\AppData\Local\Temp\
func TestLiveWindowsCommandQuoting(t *testing.T) {
	host, tmp := os.Getenv("GITC_LIVE_WIN"), os.Getenv("GITC_LIVE_WIN_TMP")
	if host == "" || tmp == "" {
		t.Skip("set GITC_LIVE_WIN and GITC_LIVE_WIN_TMP to run")
	}
	if !strings.HasSuffix(tmp, `\`) {
		tmp += `\`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	sh, err := DetectRemote(ctx, host, "")
	if err != nil && err != ErrRemoteGitMissing {
		t.Skipf("远端不可用: %v", err)
	}
	if !sh.Windows {
		t.Skip("远端不是 Windows")
	}

	// 用一个 PowerShell 脚本充当"git"，打印收到的每个参数。
	script := tmp + `gitc-args.ps1`
	setup := psPrefix +
		"Set-Content -LiteralPath " + psQuote(script) + " -Encoding UTF8 " +
		"-Value '$i=0','foreach ($a in $args) { Write-Output (\"[$a]\") }'"
	if _, err := RemotePowerShell(ctx, host, "", setup); err != nil {
		t.Fatalf("准备参数打印脚本失败: %v", err)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = RemoteExec(c, host, "", "del /q "+cmdQuote(script))
	}()

	sh.Git = "powershell"
	base := []string{"-NoProfile", "-File", script}
	line := windowsGit(sh, append(append([]string{}, base...), "-C", "C:/my repo", "--format=%H"))
	if strings.Contains(line, "-EncodedCommand") {
		t.Fatalf("ASCII 参数应走 cmd: %s", line)
	}
	out, err := RemoteExec(ctx, host, "", line)
	if err != nil {
		t.Fatalf("执行失败: %v\n%s", err, out)
	}
	for _, want := range []string{"[C:/my repo]", "[--format=%H]"} {
		if !strings.Contains(out, want) {
			t.Fatalf("参数丢失 %q: %s", want, out)
		}
	}

	zhLine := windowsGit(sh, append(append([]string{}, base...), "-C", "C:/代码/仓库"))
	if !strings.Contains(zhLine, "-EncodedCommand") {
		t.Fatalf("中文参数应走 PowerShell: %s", zhLine)
	}
	out, err = RemoteExec(ctx, host, "", zhLine)
	if err != nil {
		t.Fatalf("中文参数执行失败: %v\n%s", err, out)
	}
	if !strings.Contains(out, "[C:/代码/仓库]") {
		t.Fatalf("中文参数被破坏: %s", out)
	}
}
