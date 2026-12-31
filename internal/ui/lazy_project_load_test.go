package ui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/workspace"
)

// startupWorktreeSvc 为每个本地项目返回各自的 worktree 列表，并记录被打开的项目。
type startupWorktreeSvc struct {
	*fakeSvc
	wts map[string][]git.Worktree
}

func (f *startupWorktreeSvc) Worktrees(_ context.Context) ([]git.Worktree, error) {
	return f.wts[cleanProjectPath(f.root)], nil
}

// TestStartupLoadsWorktreesForCurrentProjectOnly 启动时只读取当前项目的 worktree，
// 不为其他项目打开仓库或执行 worktree 扫描。
func TestStartupLoadsWorktreesForCurrentProjectOnly(t *testing.T) {
	a, _ := newFakeApp(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	a.SetProjects([]string{dirA, dirB}, dirA)
	a.currentPath = cleanProjectPath(dirA)
	a.currentProjectPath = cleanProjectPath(dirA)
	wts := map[string][]git.Worktree{
		cleanProjectPath(dirA): {{Path: cleanProjectPath(dirA), Branch: "main", Main: true}},
		cleanProjectPath(dirB): {{Path: cleanProjectPath(dirB), Branch: "dev", Main: true}},
	}
	var opened []string
	a.openRepo = func(p string) (git.Service, error) {
		opened = append(opened, cleanProjectPath(p))
		return &startupWorktreeSvc{fakeSvc: &fakeSvc{root: p}, wts: wts}, nil
	}
	cmd := a.loadWorktreesCmd()
	if cmd == nil {
		t.Fatal("启动未返回当前项目 worktree 加载命令")
	}
	msg, ok := cmd().(worktreesMsg)
	if !ok {
		t.Fatalf("返回消息类型不对: %T", msg)
	}
	if len(opened) != 1 || opened[0] != cleanProjectPath(dirA) {
		t.Fatalf("启动只应打开当前项目 worktree，实际打开: %v", opened)
	}
	if _, exists := msg.list[cleanProjectPath(dirB)]; exists {
		t.Fatalf("非当前项目不应出现在 worktree 结果中: %+v", msg.list)
	}
	if _, exists := msg.list[cleanProjectPath(dirA)]; !exists {
		t.Fatalf("当前项目 worktree 结果缺失: %+v", msg.list)
	}
	a.Update(msg)
	if len(a.worktrees[cleanProjectPath(dirA)]) == 0 {
		t.Fatal("当前项目 worktree 未应用")
	}
	if _, exists := a.worktrees[cleanProjectPath(dirB)]; exists {
		t.Fatal("非当前项目 worktree 不应被缓存")
	}
}

// TestWorktreeLoadPerProjectDoesNotBlockSwitch 一个项目正在加载 worktree 时，
// 切换到另一个项目仍能启动目标项目加载；响应只解除本次涉及项目的加载状态。
func TestWorktreeLoadPerProjectDoesNotBlockSwitch(t *testing.T) {
	a, _ := newFakeApp(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	a.SetProjects([]string{dirA, dirB}, dirA)
	a.currentPath = cleanProjectPath(dirA)
	a.currentProjectPath = cleanProjectPath(dirA)
	wts := map[string][]git.Worktree{
		cleanProjectPath(dirA): {{Path: cleanProjectPath(dirA), Branch: "main", Main: true}},
		cleanProjectPath(dirB): {{Path: cleanProjectPath(dirB), Branch: "dev", Main: true}},
	}
	a.openRepo = func(p string) (git.Service, error) {
		return &startupWorktreeSvc{fakeSvc: &fakeSvc{root: p}, wts: wts}, nil
	}
	cmdA := a.loadWorktreesCmd()
	if cmdA == nil {
		t.Fatal("项目 A 首次加载未启动")
	}
	gen := a.worktreesGen
	// 模拟用户已切换到项目 B。
	a.currentPath = cleanProjectPath(dirB)
	a.currentProjectPath = cleanProjectPath(dirB)
	cmdB := a.loadWorktreesCmd()
	if cmdB == nil {
		t.Fatal("项目 A 加载中不应阻塞项目 B 加载")
	}
	// 项目 A 的过期响应只清理 A 的加载态，不影响 B。
	a.Update(worktreesMsg{gen: gen - 1, projects: []string{cleanProjectPath(dirA)}})
	if a.loadingWorktrees[cleanProjectPath(dirA)] {
		t.Fatal("过期响应未解除项目 A 加载状态")
	}
	if !a.loadingWorktrees[cleanProjectPath(dirB)] || !a.worktreesLoading {
		t.Fatal("项目 A 的过期响应错误解除了项目 B 加载状态")
	}
	// 项目 B 的响应正常应用。
	a.Update(cmdB())
	if len(a.worktrees[cleanProjectPath(dirB)]) == 0 {
		t.Fatal("项目 B worktree 未应用")
	}
}

// TestSwitchProjectLoadsTargetWorktreesAndCommits 点击切换到其他项目后，
// 才加载该项目的 worktree 与提交信息等完整内容。
func TestSwitchProjectLoadsTargetWorktreesAndCommits(t *testing.T) {
	a, _ := newFakeApp(t)
	dirA, dirB, dirWt := t.TempDir(), t.TempDir(), t.TempDir()
	a.SetProjects([]string{dirA, dirB}, dirA)
	a.currentPath = cleanProjectPath(dirA)
	a.currentProjectPath = cleanProjectPath(dirA)
	wts := map[string][]git.Worktree{
		cleanProjectPath(dirA): {{Path: cleanProjectPath(dirA), Branch: "main", Main: true}},
		cleanProjectPath(dirB): {
			{Path: cleanProjectPath(dirB), Branch: "dev", Main: true},
			{Path: cleanProjectPath(dirWt), Branch: "feature-b"},
		},
	}
	bCommits := []git.Commit{
		{Hash: "dddddddddddd4444", Short: "ddddddd", Author: "王五", When: time.Now(), Subject: "项目B专属提交"},
	}
	a.openRepo = func(p string) (git.Service, error) {
		root := cleanProjectPath(p)
		commits := sampleCommits()
		branch := "main"
		if root == cleanProjectPath(dirB) {
			commits = bCommits
			branch = "dev"
		}
		return &startupWorktreeSvc{
			fakeSvc: &fakeSvc{
				root:    p,
				commits: commits,
				refs:    selectionRefs(),
				status:  git.Status{Branch: branch, OID: "dddddddddddd4444"},
			},
			wts: wts,
		}, nil
	}
	if _, exists := a.worktrees[cleanProjectPath(dirB)]; exists {
		t.Fatal("切换前不应缓存项目 B worktree")
	}
	cmd := a.switchProject(a.projectIndex(cleanProjectPath(dirB)))
	if cmd == nil {
		t.Fatal("切换项目 B 未返回命令")
	}
	if a.currentPath != cleanProjectPath(dirB) {
		t.Fatalf("未切换到项目 B: %q", a.currentPath)
	}
	if !a.loadingWorktrees[cleanProjectPath(dirB)] {
		t.Fatal("切换到项目 B 后未启动其 worktree 加载")
	}
	pump(t, a, cmd)
	if len(a.worktrees[cleanProjectPath(dirB)]) != 2 {
		t.Fatalf("项目 B worktree 未加载: %+v", a.worktrees[cleanProjectPath(dirB)])
	}
	if _, exists := a.worktrees[cleanProjectPath(dirA)]; exists {
		t.Fatal("切换到项目 B 不应顺带扫描项目 A 的 worktree")
	}
	found := false
	for _, c := range a.commits {
		if c.Hash == "dddddddddddd4444" && c.Subject == "项目B专属提交" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("切换到项目 B 后未加载其提交信息: %+v", a.commits)
	}
}

// TestAddProjectDoesNotScanWorktrees 添加项目只补名称与分支，不触发 worktree 扫描。
func TestAddProjectDoesNotScanWorktrees(t *testing.T) {
	a, _ := newFakeApp(t)
	extra := t.TempDir()
	a.openRepo = func(p string) (git.Service, error) {
		return &fakeSvc{root: p, status: git.Status{Branch: "new"}}, nil
	}
	cmd := a.chooseProjectDir(extra)
	if cmd == nil {
		t.Fatal("添加项目未返回分支加载命令")
	}
	if a.worktreesLoading || len(a.loadingWorktrees) != 0 {
		t.Fatalf("添加项目不应启动 worktree 加载: loading=%v set=%+v", a.worktreesLoading, a.loadingWorktrees)
	}
	a.Update(cmd())
	if a.worktreesLoading || len(a.loadingWorktrees) != 0 {
		t.Fatalf("加载分支后不应启动 worktree 加载: loading=%v set=%+v", a.worktreesLoading, a.loadingWorktrees)
	}
}

// TestStartupWorktreeTargetsRestoreProject 启动只额外加载恢复选中行所属的项目，
// 且工作区记录 worktree 所属项目根路径供只加载该目标项目使用。
func TestStartupWorktreeTargetsRestoreProject(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	dirA := filepath.Join(base, "A")
	dirB := filepath.Join(base, "B")
	dirC := filepath.Join(base, "C")
	dirWt := filepath.Join(base, "B-wt")
	for _, d := range []string{dirA, dirB, dirC, dirWt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspace.Write(dirA, workspace.File{
		Version:      1,
		Projects:     []string{dirA, dirB, dirC},
		LastProject:  cleanProjectPath(dirB),
		LastWorktree: cleanProjectPath(dirB),
	}); err != nil {
		t.Fatal(err)
	}
	a := newStartupApp(t, dirA, selectionRefs())
	targets := append([]string(nil), a.worktreeLoadTargets()...)
	sort.Strings(targets)
	want := []string{cleanProjectPath(dirA), cleanProjectPath(dirB)}
	sort.Strings(want)
	if len(targets) != len(want) || targets[0] != want[0] || targets[1] != want[1] {
		t.Fatalf("启动 worktree 目标 = %v，期望 %v", targets, want)
	}

	// 非主 worktree 选中行：工作区记录所属项目根目录，启动只需加载该项目。
	if err := workspace.Write(dirA, workspace.File{
		Version:             1,
		Projects:            []string{dirA, dirB, dirC},
		LastProject:         cleanProjectPath(dirWt),
		LastWorktree:        cleanProjectPath(dirWt),
		LastWorktreeProject: cleanProjectPath(dirB),
	}); err != nil {
		t.Fatal(err)
	}
	a2 := newStartupApp(t, dirA, selectionRefs())
	targets = append([]string(nil), a2.worktreeLoadTargets()...)
	sort.Strings(targets)
	if len(targets) != len(want) || targets[0] != want[0] || targets[1] != want[1] {
		t.Fatalf("非主 worktree 启动目标 = %v，期望 %v", targets, want)
	}
	// 恢复后最终选中 worktree 行。
	a2.Update(worktreesMsg{
		gen:      a2.worktreesGen,
		projects: []string{cleanProjectPath(dirB)},
		list: map[string][]git.Worktree{
			cleanProjectPath(dirB): {
				{Path: cleanProjectPath(dirB), Branch: "main", Main: true},
				{Path: cleanProjectPath(dirWt), Branch: "track"},
			},
		},
	})
	rows := a2.projectRows()
	if a2.projectSel < 0 || a2.projectSel >= len(rows) || rows[a2.projectSel].worktree == nil {
		t.Fatalf("未恢复非主 worktree 选中行: sel=%d rows=%+v", a2.projectSel, rows)
	}
	if cleanProjectPath(rows[a2.projectSel].worktree.Path) != cleanProjectPath(dirWt) {
		t.Fatalf("恢复的 worktree 行 = %+v，期望 %q", rows[a2.projectSel].worktree, dirWt)
	}
	// 选中 worktree 行时持久化所属项目根路径。
	if got := a2.workspaceFile().LastWorktreeProject; got != cleanProjectPath(dirB) {
		t.Fatalf("持久化 last_worktree_project = %q，期望 %q", got, cleanProjectPath(dirB))
	}
}

// TestAutoRefreshWorktreesOnlyCurrent 定时刷新只刷新当前项目 worktree。
func TestAutoRefreshWorktreesOnlyCurrent(t *testing.T) {
	a, _ := newFakeApp(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	a.SetProjects([]string{dirA, dirB}, dirA)
	a.currentPath = cleanProjectPath(dirA)
	a.currentProjectPath = cleanProjectPath(dirA)
	a.autoTicks = 4 // 下一次 tick 触发第 5 次 worktree 刷新
	_, cmd := a.Update(autoRefreshTickMsg{})
	if cmd == nil {
		t.Fatal("定时刷新未返回命令")
	}
	if !a.loadingWorktrees[cleanProjectPath(dirA)] {
		t.Fatal("定时刷新未启动当前项目 worktree 加载")
	}
	if a.loadingWorktrees[cleanProjectPath(dirB)] {
		t.Fatal("定时刷新不应加载非当前项目 worktree")
	}
}
