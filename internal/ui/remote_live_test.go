package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// TestMain 让测试二进制也能充当 ssh 的 askpass 助手（与 gitc 主程序行为一致）。
func TestMain(m *testing.M) {
	if os.Getenv("GITC_SSH_ASKPASS") == "1" {
		fmt.Print(os.Getenv("GITC_SSH_PASSWORD"))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestLiveWindowsBrowseNavigation 在真实 Windows 远端验证 home → 上一级 → 盘符根 → D 盘。
func TestLiveWindowsBrowseNavigation(t *testing.T) {
	host := os.Getenv("GITC_LIVE_WIN")
	if host == "" {
		t.Skip("set GITC_LIVE_WIN=user@host to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sh, err := git.DetectRemote(ctx, host, "")
	if err != nil && err != git.ErrRemoteGitMissing {
		t.Skipf("远端不可用: %v", err)
	}
	if !sh.Windows {
		t.Skip("远端不是 Windows")
	}
	home, err := git.RemoteHome(ctx, host, "", sh)
	if err != nil {
		t.Fatalf("home 读取失败: %v", err)
	}
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.setRemoteShell(host, sh)

	load := func(dir string) {
		t.Helper()
		for _, msg := range execAll(a.openRemoteDirBrowser(host, "", dir)) {
			a.Update(msg)
		}
		if a.modal.err != "" {
			t.Fatalf("列出 %s 失败: %s", dir, a.modal.err)
		}
		if len(a.modal.dirs) == 0 {
			t.Fatalf("%s 没有任何目录", dir)
		}
	}
	load(home)
	if a.sessionFor(host) == nil {
		t.Fatal("未建立常驻会话")
	}
	// 复用会话后切换目录应在百毫秒级。
	start := time.Now()
	load(remoteParent(home))
	if d := time.Since(start); d > time.Second {
		t.Fatalf("切换目录过慢: %v", d)
	} else {
		t.Logf("复用会话切换目录: %v", d)
	}
	load("C:/")
	hasD := false
	for _, d := range a.modal.drives {
		if d == "D:" {
			hasD = true
		}
	}
	if hasD {
		load(remoteChild("C:/", "D:"))
	}
	a.CloseSessions()
}

// TestLiveWindowsProjectLoadSpeed 验证加入远程项目后，刷新与提交读取走常驻会话。
// 需要 GITC_LIVE_WIN=user@host 与 GITC_LIVE_WIN_REPO=D:/path/to/repo
func TestLiveWindowsProjectLoadSpeed(t *testing.T) {
	host, repoDir := os.Getenv("GITC_LIVE_WIN"), os.Getenv("GITC_LIVE_WIN_REPO")
	if host == "" || repoDir == "" {
		t.Skip("set GITC_LIVE_WIN and GITC_LIVE_WIN_REPO to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sh, err := git.DetectRemote(ctx, host, "")
	if err != nil {
		t.Fatalf("远端需要安装 git: %v", err)
	}
	if !sh.Windows {
		t.Skip("远端不是 Windows")
	}
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.setRemoteShell(host, sh)
	a.remoteGen++
	a.modal = &modal{
		kind: modalRemoteDir, host: host, dir: normalizeSlash(repoDir), isWindows: true,
		hover: -1, hoverDrive: -1, remoteGen: a.remoteGen,
	}
	// 建立会话并选择目录。
	for _, msg := range execAll(a.startRemoteSessionCmd(a.remoteGen, host, "")) {
		a.Update(msg)
	}
	if a.sessionFor(host) == nil {
		t.Fatal("会话未建立")
	}
	pm, ok := waitRemoteMsg(t, a.remotePick(normalizeSlash(repoDir))).(remotePickMsg)
	if !ok || pm.err != nil {
		t.Fatalf("校验仓库失败: %v", pm.err)
	}
	_ = a.handleRemotePickMsg(pm)
	if a.projectIndex(host+":"+normalizeSlash(repoDir)) < 0 {
		t.Fatalf("项目未加入: %v", a.ProjectPaths())
	}

	start := time.Now()
	msg := a.refreshCmd(true)()
	if rm, ok := msg.(refreshMsg); ok && rm.err != nil {
		t.Fatalf("刷新失败: %v", rm.err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("远程刷新过慢: %v", d)
	} else {
		t.Logf("远程刷新: %v", d)
	}

	start = time.Now()
	refs, err := a.svc.Refs(context.Background())
	if err != nil {
		t.Fatalf("refs 失败: %v", err)
	}
	if len(refs) == 0 {
		t.Fatal("没有引用")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("refs 过慢: %v", d)
	}
	a.CloseSessions()
}

func normalizeSlash(p string) string { return strings.ReplaceAll(p, `\`, "/") }

// TestLiveRemoteBrowseAndAdd 验证免密远端的浏览与加入项目（需 GITC_LIVE_SSH=user@host）。
func TestLiveRemoteBrowseAndAdd(t *testing.T) {
	host := os.Getenv("GITC_LIVE_SSH")
	if host == "" {
		t.Skip("set GITC_LIVE_SSH=user@host to run")
	}
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	cm, ok := remoteProbeCmd(host, "", "")().(remoteConnectMsg)
	if !ok || cm.err != nil {
		t.Skipf("无法连接 %s: %v", host, cm.err)
	}
	cmd := a.handleRemoteConnect(cm)
	if a.modal == nil || a.modal.kind != modalRemoteDir {
		t.Fatalf("未打开目录浏览: toast=%q", a.toast)
	}
	if cmd != nil {
		a.handleRemoteDirMsg(waitRemoteMsg(t, cmd).(remoteDirMsg))
	}
	// 逐级进入 <home>/code 下第一个 git 仓库。
	codeDir := a.modal.dir + "/code"
	if cmd := a.remoteEnterDir(codeDir); cmd != nil {
		a.handleRemoteDirMsg(waitRemoteMsg(t, cmd).(remoteDirMsg))
	}
	if a.modal.err != "" || len(a.modal.dirs) == 0 {
		t.Skipf("远端没有可浏览的目录: err=%q", a.modal.err)
	}
	pick := a.modal.dir + "/" + a.modal.dirs[0]
	pm, ok := waitRemoteMsg(t, a.remotePick(pick)).(remotePickMsg)
	if !ok || pm.err != nil {
		t.Skipf("%s 不是 git 仓库: %v", pick, pm.err)
	}
	_ = a.handleRemotePickMsg(pm)
	if a.modal != nil {
		t.Fatal("选择成功后应关闭目录浏览")
	}
	spec := host + ":" + strings.TrimSpace(pm.root)
	if a.projectIndex(spec) < 0 {
		t.Fatalf("远程项目未加入: %s（当前 %v）", spec, a.ProjectPaths())
	}
	t.Logf("added: %s", spec)
}

// TestLiveRemotePasswordFlow 验证"免密失败 → 输入密码 → 打开目录浏览"。
// 需要 GITC_LIVE_SSH_PW_HOST/GITC_LIVE_SSH_PW，且以无密钥的 HOME 运行才会触发密码分支。
func TestLiveRemotePasswordFlow(t *testing.T) {
	host, pw := os.Getenv("GITC_LIVE_SSH_PW_HOST"), os.Getenv("GITC_LIVE_SSH_PW")
	if host == "" || pw == "" {
		t.Skip("set GITC_LIVE_SSH_PW_HOST and GITC_LIVE_SSH_PW to run")
	}
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	first, ok := remoteProbeCmd(host, "", "")().(remoteConnectMsg)
	if !ok {
		t.Fatal("探测结果类型错误")
	}
	if !first.needPassword {
		t.Skipf("该主机免密可用，跳过密码流程（err=%v）", first.err)
	}
	second := remoteProbeCmd(host, "", pw)()
	_, _ = a.Update(second)
	if a.remotePass[host] != pw {
		t.Fatalf("密码未保存: toast=%q", a.toast)
	}
	if a.modal == nil || a.modal.kind != modalRemoteDir {
		t.Fatalf("密码成功后应打开目录浏览: toast=%q", a.toast)
	}
}

// TestLiveRemoteConnectFeedback 用真实 SSH 主机验证连接反馈文案。
// 需要手动设置 GITC_LIVE_SSH=user@host 才运行，避免 CI 依赖网络。
func TestLiveRemoteConnectFeedback(t *testing.T) {
	host := os.Getenv("GITC_LIVE_SSH")
	if host == "" {
		t.Skip("set GITC_LIVE_SSH=user@host to run")
	}
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.startRemoteConnect(host)
	msg := remoteProbeCmd(host, "", "")()
	_, _ = a.Update(msg)
	if a.toast == "" {
		t.Fatal("没有输出任何反馈")
	}
	t.Logf("toast: %s", a.toast)
	if strings.Contains(a.toast, "连接远程主机失败") || strings.Contains(a.toast, "Windows") ||
		strings.Contains(a.toast, "git") || strings.Contains(a.toast, "认证失败") ||
		strings.Contains(a.toast, "SSH 登录") {
		return
	}
	// 成功时应打开目录浏览或密码框。
	if a.modal != nil && (a.modal.kind == modalRemoteDir || a.modal.kind == modalInput) {
		return
	}
	t.Fatalf("未识别的反馈: %s", a.toast)
}

// waitRemoteMsg 执行命令（可能是 tea.Batch），返回其中的远程消息。
func waitRemoteMsg(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("命令为空")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c == nil {
				continue
			}
			m := c()
			switch m.(type) {
			case remoteDirMsg, remotePickMsg, remoteConnectMsg:
				return m
			}
		}
		t.Fatal("批处理中没有远程消息")
	}
	return msg
}

// execAll 执行命令（含 Batch）并返回所有非空消息。
func execAll(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			if c == nil {
				continue
			}
			if m := c(); m != nil {
				out = append(out, m)
			}
		}
		return out
	}
	if msg == nil {
		return nil
	}
	return []tea.Msg{msg}
}
