package git

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveWindowsSession 验证常驻 PowerShell 会话：目录/盘符/中文路径与切换耗时。
func TestLiveWindowsSession(t *testing.T) {
	host, tmp := os.Getenv("GITC_LIVE_WIN"), os.Getenv("GITC_LIVE_WIN_TMP")
	if host == "" || tmp == "" {
		t.Skip("set GITC_LIVE_WIN and GITC_LIVE_WIN_TMP to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sh, err := DetectRemote(ctx, host, "")
	if err != nil {
		t.Fatalf("探测失败（需要远端安装 git）: %v", err)
	}
	if !sh.Windows {
		t.Skip("远端不是 Windows")
	}
	sess, err := OpenRemoteSession(host, "", sh)
	if err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	defer sess.Close()

	if dirs, err := sess.ListDirs("C:/"); err != nil || len(dirs) == 0 {
		t.Fatalf("C:/ 列表失败: %v %v", dirs, err)
	}
	drives, err := sess.Drives()
	if err != nil || len(drives) == 0 {
		t.Fatalf("盘符失败: %v %v", drives, err)
	}

	name := "gitc会话测试"
	setup := "New-Item -ItemType Directory -Force -Path (Join-Path " + psQuote(tmp) + " " + psQuote(name) + ") | Out-Null"
	if _, err := RemotePowerShell(ctx, host, "", setup); err != nil {
		t.Fatalf("创建中文目录失败: %v", err)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = RemoteExec(c, host, "", "rmdir "+cmdQuote(tmp+name))
	}()
	dirs, err := sess.ListDirs(normalizeWindowsPath(tmp))
	if err != nil {
		t.Fatalf("列 TEMP 失败: %v", err)
	}
	found := false
	for _, d := range dirs {
		if d == name {
			found = true
		}
	}
	if !found {
		t.Fatalf("中文目录丢失: %v", dirs)
	}

	home, _ := RemoteHome(ctx, host, "", sh)
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := sess.ListDirs(home); err != nil {
			t.Fatalf("复用会话列表失败: %v", err)
		}
	}
	t.Logf("复用会话 3 次列目录耗时 %v（单次约 %v）", time.Since(start), time.Since(start)/3)
}

// TestLiveWindowsRemoteRepo 在真实 Windows 远端验证 git 命令（状态/引用/日志）经 ssh 执行。
// 需要 GITC_LIVE_WIN=user@host 与 GITC_LIVE_WIN_REPO=D:/path/to/repo
func TestLiveWindowsRemoteRepo(t *testing.T) {
	host, repoDir := os.Getenv("GITC_LIVE_WIN"), os.Getenv("GITC_LIVE_WIN_REPO")
	if host == "" || repoDir == "" {
		t.Skip("set GITC_LIVE_WIN and GITC_LIVE_WIN_REPO to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sh, err := DetectRemote(ctx, host, "")
	if err != nil {
		t.Fatalf("探测失败（需要远端安装 git）: %v", err)
	}
	if !sh.Windows {
		t.Skip("远端不是 Windows")
	}
	r, err := OpenRemote(host + ":" + repoDir)
	if err != nil {
		t.Fatal(err)
	}
	r.SetRemoteShell(sh)

	root, err := RemoteGitRoot(ctx, host, "", repoDir, sh)
	if err != nil {
		t.Fatalf("仓库根目录: %v", err)
	}
	if root != normalizeWindowsPath(repoDir) {
		t.Fatalf("根目录 = %q", root)
	}
	refs, err := r.Refs(ctx)
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	st, err := r.Status(ctx, true)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	commits := 0
	if err := r.StreamLog(ctx, 5, func(c Commit) bool { commits++; return true }); err != nil {
		t.Fatalf("log: %v", err)
	}
	if commits == 0 {
		t.Fatal("没有读到提交")
	}
	t.Logf("refs=%d branch=%q commits=%d changes=%d", len(refs), st.Branch, commits, st.Total())
}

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
	// 非 ASCII 路径走 PowerShell 分支。
	if _, err := RemoteListDirs(ctx, host, "", normalizeWindowsPath(tmp)+name, sh); err != nil {
		t.Fatalf("中文路径列表失败: %v", err)
	}
	// 含空格路径走 cmd 分支。
	if _, err := RemoteListDirs(ctx, host, "", "C:/Program Files", sh); err != nil {
		t.Fatalf("含空格路径列表失败: %v", err)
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

	// 上一级目录（C:/Users）也要能正常列出。
	parent := home[:strings.LastIndex(home, "/")]
	if parent == "" {
		parent = "C:"
	}
	upDirs, err := RemoteListDirs(ctx, host, "", parent, sh)
	if err != nil || len(upDirs) == 0 {
		t.Fatalf("上一级 %s 列表失败: %v %v", parent, upDirs, err)
	}

	rootDirs, err := RemoteListDirs(ctx, host, "", "C:/", sh)
	if err != nil {
		t.Fatalf("盘符根目录列表失败: %v", err)
	}
	seen := map[string]bool{}
	hasUsers := false
	for _, d := range rootDirs {
		if seen[d] {
			t.Fatalf("根目录出现重复条目 %q: %v", d, rootDirs)
		}
		seen[d] = true
		if d == "Users" {
			hasUsers = true
		}
	}
	if !hasUsers {
		t.Fatalf("C:/ 列表缺少 Users: %v", rootDirs)
	}
	// 盘符单独提供（界面顶部标签）。
	drives, err := RemoteDrives(ctx, host, "", sh)
	if err != nil || len(drives) == 0 {
		t.Fatalf("盘符列表失败: %v %v", drives, err)
	}
	hasD := false
	for _, d := range drives {
		if d == "D:" {
			hasD = true
		}
	}
	if hasD {
		dDirs, err := RemoteListDirs(ctx, host, "", "D:/", sh)
		if err != nil || len(dDirs) == 0 {
			t.Fatalf("D:/ 列表失败: %v %v", dDirs, err)
		}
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
