package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/config"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/workspace"
)

type worktreeFakeSvc struct {
	*fakeSvc
	wts map[string][]git.Worktree
}

func (f *worktreeFakeSvc) Worktrees(context.Context) ([]git.Worktree, error) {
	return f.wts[cleanProjectPath(f.root)], nil
}

func selectionRefs() []git.Ref {
	return []git.Ref{
		{Name: "main", FullName: "refs/heads/main", Kind: git.RefLocal, Target: "aaaaaaaaaaaa1111", Head: true},
		{Name: "feature/x", FullName: "refs/heads/feature/x", Kind: git.RefLocal, Target: "bbbbbbbbbbbb2222"},
		{Name: "origin/main", FullName: "refs/remotes/origin/main", Kind: git.RefRemote, Target: "aaaaaaaaaaaa1111"},
	}
}

func newStartupApp(t *testing.T, root string, refs []git.Ref) *App {
	t.Helper()
	f := &fakeSvc{root: root, refs: refs, status: git.Status{Branch: "main"}}
	a := New(f)
	a.SetConfig(config.File{})
	return a
}

// TestWorkspaceSelectionPersistAndRestore 多项目启动后切换项目行与分支选中项，
// 重启后恢复同一项目行与分支条目。
func TestWorkspaceSelectionPersistAndRestore(t *testing.T) {
	for _, tc := range []struct {
		name       string
		selectSide func(a *App)
		wantKey    string
	}{
		{
			name: "本地分支",
			selectSide: func(a *App) {
				a.pane = PaneBranches
				// feature/x 与 main 依名称排序，向下移动到 main。
				a.Update(tea.KeyMsg{Type: tea.KeyDown})
			},
			wantKey: "b:main",
		},
		{
			name: "远端分支",
			selectSide: func(a *App) {
				a.pane = PaneBranches
				a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
			},
			wantKey: "r:origin/main",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateConfig(t)
			dirA, dirB := t.TempDir(), t.TempDir()
			if err := workspace.Write(dirA, workspace.File{
				Version:  1,
				Projects: []string{dirA, dirB},
			}); err != nil {
				t.Fatal(err)
			}
			a1 := newStartupApp(t, dirA, selectionRefs())
			if len(a1.projects) != 2 {
				t.Fatalf("启动项目数 = %d", len(a1.projects))
			}
			pump(t, a1, a1.refreshCmd(false))

			// 选中第二个项目行（项目区高亮，不切换当前仓库）。
			a1.pane = PaneProjects
			a1.Update(tea.KeyMsg{Type: tea.KeyDown})
			if want := a1.findProjectRow(func(r projectRow) bool {
				return r.worktree == nil && r.project.Path == cleanProjectPath(dirB)
			}); a1.projectSel != want {
				t.Fatalf("项目选中行 = %d，期望 %d", a1.projectSel, want)
			}

			tc.selectSide(a1)
			if a1.sideSelKey != tc.wantKey {
				t.Fatalf("分支选中 key = %q，期望 %q", a1.sideSelKey, tc.wantKey)
			}

			// 重启：从 dirA 读取工作区，恢复上次项目行与分支条目。
			a2 := newStartupApp(t, dirA, selectionRefs())
			wantRow := a2.findProjectRow(func(r projectRow) bool {
				return r.worktree == nil && r.project.Path == cleanProjectPath(dirB)
			})
			if a2.projectSel != wantRow {
				t.Fatalf("重启后项目选中行 = %d，期望 %d", a2.projectSel, wantRow)
			}
			if a2.sideSelKey != tc.wantKey {
				t.Fatalf("重启后分支 key = %q，期望 %q", a2.sideSelKey, tc.wantKey)
			}
			pump(t, a2, a2.refreshCmd(false))
			if it := a2.selectedSideItem(); it == nil || it.key != tc.wantKey {
				t.Fatalf("重启后分支选中项 = %+v，期望 key %q", it, tc.wantKey)
			}
		})
	}
}

// TestWorkspaceSelectionSwitchProjectPersists 切换当前项目后持久化新项目行。
func TestWorkspaceSelectionSwitchProjectPersists(t *testing.T) {
	isolateConfig(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	if err := workspace.Write(dirA, workspace.File{Version: 1, Projects: []string{dirA, dirB}}); err != nil {
		t.Fatal(err)
	}
	a := newStartupApp(t, dirA, selectionRefs())
	a.openRepo = func(p string) (git.Service, error) {
		return &fakeSvc{root: p, status: git.Status{Branch: "dev"}}, nil
	}
	_ = a.switchProject(a.projectIndex(cleanProjectPath(dirB)))
	if a.currentPath != cleanProjectPath(dirB) {
		t.Fatalf("未切换到项目 B: %q", a.currentPath)
	}
	ws, err := workspace.Load(dirA)
	if err != nil {
		t.Fatal(err)
	}
	if ws.LastProject != cleanProjectPath(dirB) || ws.LastWorktree != "" {
		t.Fatalf("切换项目未持久化: %+v", ws)
	}
}

// TestWorkspaceSelectionRestoreWorktreeRow 启动时恢复 worktree 行选中状态。
func TestWorkspaceSelectionRestoreWorktreeRow(t *testing.T) {
	isolateConfig(t)
	root, wt := t.TempDir(), t.TempDir()
	if err := workspace.Write(root, workspace.File{
		Version:      1,
		Projects:     []string{root},
		LastProject:  cleanProjectPath(wt),
		LastWorktree: cleanProjectPath(wt),
	}); err != nil {
		t.Fatal(err)
	}
	a := newStartupApp(t, root, selectionRefs())
	a.Update(worktreesMsg{gen: a.worktreesGen, list: map[string][]git.Worktree{
		cleanProjectPath(root): {
			{Path: cleanProjectPath(root), Branch: "main", Main: true},
			{Path: cleanProjectPath(wt), Branch: "wt-branch"},
		},
	}})
	rows := a.projectRows()
	if a.projectSel < 0 || a.projectSel >= len(rows) {
		t.Fatalf("项目选中行越界: %d/%d", a.projectSel, len(rows))
	}
	if rows[a.projectSel].worktree == nil || rows[a.projectSel].worktree.Path != cleanProjectPath(wt) {
		t.Fatalf("未恢复 worktree 行选中: sel=%d rows=%+v", a.projectSel, rows)
	}
}

// TestWorkspaceSelectionRestoreMainWorktreeOfOtherProject 当前打开第一个项目时，
// 仍应恢复上次选中的另一个项目的 main worktree 行（多项目 + 多 worktree 展开场景）。
func TestWorkspaceSelectionRestoreMainWorktreeOfOtherProject(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	dirA := filepath.Join(base, "projA")
	dirB := filepath.Join(base, "projB")
	dirWt := filepath.Join(base, "projB-track")
	dirC := filepath.Join(base, "projC")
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
	a.Update(worktreesMsg{gen: a.worktreesGen, list: map[string][]git.Worktree{
		cleanProjectPath(dirA): {{Path: cleanProjectPath(dirA), Branch: "main", Main: true}},
		cleanProjectPath(dirB): {
			{Path: cleanProjectPath(dirB), Branch: "main", Main: true},
			{Path: cleanProjectPath(dirWt), Branch: "track"},
		},
		cleanProjectPath(dirC): {{Path: cleanProjectPath(dirC), Branch: "main", Main: true}},
	}})
	rows := a.projectRows()
	if a.projectSel < 0 || a.projectSel >= len(rows) {
		t.Fatalf("项目选中行越界: %d/%d", a.projectSel, len(rows))
	}
	if rows[a.projectSel].worktree == nil || cleanProjectPath(rows[a.projectSel].worktree.Path) != cleanProjectPath(dirB) {
		t.Fatalf("未恢复 projB main worktree 行选中: sel=%d rows=%+v", a.projectSel, rows)
	}
}

// TestHoverAfterStartupKeepsRestoredSelection 启动恢复后鼠标停在项目区首行，
// 不得把恢复的选中行改回首行（悬停只做视觉高亮）。
func TestHoverAfterStartupKeepsRestoredSelection(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	dirA := filepath.Join(base, "projA")
	dirB := filepath.Join(base, "projB")
	dirWt := filepath.Join(base, "projB-track")
	for _, d := range []string{dirA, dirB, dirWt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspace.Write(dirA, workspace.File{
		Version:      1,
		Projects:     []string{dirA, dirB},
		LastProject:  cleanProjectPath(dirB),
		LastWorktree: cleanProjectPath(dirB),
	}); err != nil {
		t.Fatal(err)
	}
	a := newStartupApp(t, dirA, selectionRefs())
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.Update(worktreesMsg{gen: a.worktreesGen, list: map[string][]git.Worktree{
		cleanProjectPath(dirA): {{Path: cleanProjectPath(dirA), Branch: "main", Main: true}},
		cleanProjectPath(dirB): {
			{Path: cleanProjectPath(dirB), Branch: "main", Main: true},
			{Path: cleanProjectPath(dirWt), Branch: "track"},
		},
	}})
	want := a.projectSel
	rows := a.projectRows()
	if want < 0 || want >= len(rows) || rows[want].worktree == nil {
		t.Fatalf("启动未恢复到 worktree 行: sel=%d rows=%+v", want, rows)
	}
	var projBox paneBox
	for _, b := range a.paneBoxes() {
		if b.pane == PaneProjects {
			projBox = b
			break
		}
	}
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: projBox.x + 2, Y: projBox.y + 1})
	if a.projectSel != want {
		t.Fatalf("悬停首行改变了启动恢复的选中行: got=%d want=%d", a.projectSel, want)
	}
	if a.hoverProject != 0 {
		t.Fatalf("项目悬停行 = %d，期望 0", a.hoverProject)
	}
}

// TestCommitBranchSelectionKeepsSavedWhenEmpty 侧栏重置后 sideSelKey 暂时为空时，
// 不应清空已保存的分支选中 key（避免切换项目/worktree 丢掉 last_branch）。
func TestCommitBranchSelectionKeepsSavedWhenEmpty(t *testing.T) {
	a, _ := newFakeApp(t)
	a.savedBranchKey = "t:v1.3.7"
	a.sideSelKey = ""
	a.commitBranchSelection()
	if a.savedBranchKey != "t:v1.3.7" {
		t.Fatalf("空 key 清空了已保存分支: %q", a.savedBranchKey)
	}
	a.sideSelKey = "b:dev"
	a.commitBranchSelection()
	if a.savedBranchKey != "b:dev" {
		t.Fatalf("显式分支未保存: %q", a.savedBranchKey)
	}
}

// TestSwitchToWorktreePersistsConfigAndWorkspace 切换到 worktree 后应更新
// 全局配置的 last_project（记录项目根目录，而非链接 worktree 路径），
// 并把选中 worktree 写入项目根的 workspace 文件。
func TestSwitchToWorktreePersistsConfigAndWorkspace(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	wt := filepath.Join(base, "proj-wt")
	for _, d := range []string{proj, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspace.Write(proj, workspace.File{Version: 1, Projects: []string{proj}}); err != nil {
		t.Fatal(err)
	}
	a := newStartupApp(t, proj, selectionRefs())
	a.openRepo = func(p string) (git.Service, error) {
		return &fakeSvc{root: p, refs: selectionRefs(), status: git.Status{Branch: "main"}}, nil
	}
	a.worktrees[cleanProjectPath(proj)] = []git.Worktree{
		{Path: cleanProjectPath(proj), Branch: "main", Main: true},
		{Path: cleanProjectPath(wt), Branch: "track"},
	}
	_ = a.switchToWorktree(cleanProjectPath(proj), cleanProjectPath(wt))
	if got := config.Load().LastProject; got != cleanProjectPath(proj) {
		t.Fatalf("切换 worktree 后配置 last_project = %q，期望项目根 %q", got, cleanProjectPath(proj))
	}
	ws, err := workspace.Load(proj)
	if err != nil {
		t.Fatal(err)
	}
	if ws.LastWorktree != cleanProjectPath(wt) {
		t.Fatalf("项目根 workspace 未记录选中 worktree: %+v", ws)
	}
	if _, err := os.Stat(filepath.Join(wt, workspace.Name)); err == nil {
		t.Fatalf("不应把 workspace 文件写进链接 worktree 根目录")
	}
}

// TestStartupFallbackSwitchesToRestoredWorktree 非仓库目录回退启动时，
// 若 workspace 记录的上次选中是另一项目的 worktree，启动后应切换当前仓库到该
// worktree，同时不把 worktree 路径当成新项目导致项目列表重复。
func TestStartupFallbackSwitchesToRestoredWorktree(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	dirA := filepath.Join(base, "projA")
	dirB := filepath.Join(base, "projB")
	wt := filepath.Join(base, "projB-wt")
	for _, d := range []string{dirA, dirB, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspace.Write(dirA, workspace.File{
		Version:      1,
		Projects:     []string{dirA, dirB},
		LastProject:  cleanProjectPath(wt),
		LastWorktree: cleanProjectPath(wt),
	}); err != nil {
		t.Fatal(err)
	}
	wts := map[string][]git.Worktree{
		cleanProjectPath(dirA): {{Path: cleanProjectPath(dirA), Branch: "main", Main: true}},
		cleanProjectPath(dirB): {
			{Path: cleanProjectPath(dirB), Branch: "main", Main: true},
			{Path: cleanProjectPath(wt), Branch: "track"},
		},
	}
	f := &fakeSvc{root: dirA, refs: selectionRefs(), status: git.Status{Branch: "main"}}
	a := New(f)
	a.SetStartupFallback(true)
	a.openRepo = func(p string) (git.Service, error) {
		return &worktreeFakeSvc{
			fakeSvc: &fakeSvc{root: p, refs: selectionRefs(), status: git.Status{Branch: "track"}},
			wts:     wts,
		}, nil
	}
	a.SetConfig(config.File{})
	var cmd tea.Cmd
	_, cmd = a.Update(worktreesMsg{gen: a.worktreesGen, list: map[string][]git.Worktree{
		cleanProjectPath(dirA): {{Path: cleanProjectPath(dirA), Branch: "main", Main: true}},
		cleanProjectPath(dirB): {
			{Path: cleanProjectPath(dirB), Branch: "main", Main: true},
			{Path: cleanProjectPath(wt), Branch: "track"},
		},
	}})
	pump(t, a, cmd)
	if a.currentPath != cleanProjectPath(wt) {
		t.Fatalf("回退启动后当前仓库 = %q，期望切换到 worktree %q", a.currentPath, cleanProjectPath(wt))
	}
	if len(a.projects) != 2 {
		t.Fatalf("项目列表不应把 worktree 当新项目: %+v", a.ProjectPaths())
	}
	if got := config.Load().LastProject; got != cleanProjectPath(dirB) {
		t.Fatalf("配置 last_project = %q，期望项目根 %q", got, cleanProjectPath(dirB))
	}
	rows := a.projectRows()
	if a.projectSel < 0 || a.projectSel >= len(rows) || rows[a.projectSel].worktree == nil || cleanProjectPath(rows[a.projectSel].worktree.Path) != cleanProjectPath(wt) {
		t.Fatalf("选中行未恢复到目标 worktree: sel=%d rows=%+v", a.projectSel, rows)
	}
}

// TestWorkspaceSelectionFallbacks 项目/worktree/分支被删除时平滑回退。
func TestWorkspaceSelectionFallbacks(t *testing.T) {
	t.Run("项目被删除回退当前项目", func(t *testing.T) {
		isolateConfig(t)
		dirA, dirB := t.TempDir(), t.TempDir()
		if err := workspace.Write(dirA, workspace.File{
			Version:     1,
			Projects:    []string{dirA},
			LastProject: cleanProjectPath(dirB),
		}); err != nil {
			t.Fatal(err)
		}
		a := newStartupApp(t, dirA, selectionRefs())
		if len(a.projects) != 1 || a.projectSel != 0 {
			t.Fatalf("应回退到当前项目: projects=%d sel=%d", len(a.projects), a.projectSel)
		}
	})

	t.Run("worktree 被删除回退父项目行", func(t *testing.T) {
		isolateConfig(t)
		root, other := t.TempDir(), t.TempDir()
		missing := filepath.Join(t.TempDir(), "gone-wt")
		if err := workspace.Write(root, workspace.File{
			Version:      1,
			Projects:     []string{root},
			LastProject:  cleanProjectPath(missing),
			LastWorktree: cleanProjectPath(missing),
		}); err != nil {
			t.Fatal(err)
		}
		a := newStartupApp(t, root, selectionRefs())
		a.Update(worktreesMsg{gen: a.worktreesGen, list: map[string][]git.Worktree{
			cleanProjectPath(root): {
				{Path: cleanProjectPath(root), Branch: "main", Main: true},
				{Path: cleanProjectPath(other), Branch: "other"},
			},
		}})
		rows := a.projectRows()
		if a.projectSel < 0 || a.projectSel >= len(rows) || rows[a.projectSel].worktree != nil {
			t.Fatalf("应回退到父项目节点行: sel=%d rows=%+v", a.projectSel, rows)
		}
	})

	t.Run("分支被删除回退当前分支", func(t *testing.T) {
		isolateConfig(t)
		root := t.TempDir()
		if err := workspace.Write(root, workspace.File{
			Version:    1,
			Projects:   []string{root},
			LastBranch: "b:deleted-branch",
		}); err != nil {
			t.Fatal(err)
		}
		a := newStartupApp(t, root, selectionRefs())
		pump(t, a, a.refreshCmd(false))
		if a.sideSelKey != "b:main" {
			t.Fatalf("已删除分支应回退到当前分支，实际 %q", a.sideSelKey)
		}
		if it := a.selectedSideItem(); it == nil || it.key != "b:main" {
			t.Fatalf("分支选中项无效: %+v", it)
		}
	})

	t.Run("workspace 损坏不报错", func(t *testing.T) {
		isolateConfig(t)
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, workspace.Name), []byte("{bad"), 0o644); err != nil {
			t.Fatal(err)
		}
		a := newStartupApp(t, root, selectionRefs())
		if len(a.projects) != 1 || a.projectSel != 0 {
			t.Fatalf("损坏 workspace 应回退当前项目: projects=%d sel=%d", len(a.projects), a.projectSel)
		}
	})
}

// TestWorkspaceStartupLayoutShowsAllProjects 启动时（尺寸消息到达前）恢复项目选中，
// 尺寸到达后项目列表必须完整显示，不应因过期的 projectOff 隐藏前面的项目。
func TestWorkspaceStartupLayoutShowsAllProjects(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	dirs := []string{
		filepath.Join(base, "ProjA"),
		filepath.Join(base, "ProjB"),
		filepath.Join(base, "ProjC"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspace.Write(dirs[0], workspace.File{
		Version:     1,
		Projects:    dirs,
		LastProject: cleanProjectPath(dirs[1]),
	}); err != nil {
		t.Fatal(err)
	}
	f := &fakeSvc{root: dirs[0], refs: selectionRefs(), status: git.Status{Branch: "main"}}
	a := New(f)
	a.SetConfig(config.File{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	rows := a.projectRows()
	if len(rows) != 3 {
		t.Fatalf("项目行数 = %d，期望 3", len(rows))
	}
	if a.projectSel != 1 {
		t.Fatalf("启动后项目选中行 = %d，期望 1", a.projectSel)
	}
	if a.projectOff != 0 {
		t.Fatalf("项目列表滚动偏移 = %d，应为 0（全部可见）", a.projectOff)
	}
	panel := a.viewProjectsPanel(50, 8)
	for _, name := range []string{"ProjA", "ProjB", "ProjC"} {
		if !strings.Contains(panel, name) {
			t.Fatalf("项目列表缺少 %s（未完整显示）:\n%s", name, panel)
		}
	}
}

// TestWorkspaceRestoreBranchVisible 恢复的分支选中项在列表底部时，首次重建侧栏后应滚入可视区。
func TestWorkspaceRestoreBranchVisible(t *testing.T) {
	isolateConfig(t)
	root := t.TempDir()
	refs := make([]git.Ref, 0, 25)
	for i := 0; i < 25; i++ {
		name := fmt.Sprintf("b%02d", i)
		refs = append(refs, git.Ref{Name: name, FullName: "refs/heads/" + name, Kind: git.RefLocal, Target: "aaaaaaaaaaaa1111"})
	}
	refs[0].Head = true
	if err := workspace.Write(root, workspace.File{
		Version:    1,
		Projects:   []string{root},
		LastBranch: "b:b24",
	}); err != nil {
		t.Fatal(err)
	}
	f := &fakeSvc{root: root, refs: refs, status: git.Status{Branch: "b00"}}
	a := New(f)
	a.SetConfig(config.File{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	pump(t, a, a.refreshCmd(false))
	if a.sideSelKey != "b:b24" {
		t.Fatalf("恢复的分支 key = %q，期望 b:b24", a.sideSelKey)
	}
	lines := a.sidebarLines()
	idx := -1
	for i, ln := range lines {
		if ln.itemIdx == a.sideSel && ln.itemIdx >= 0 {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("未找到选中分支行: key=%q items=%+v", a.sideSelKey, a.sideItems)
	}
	h := a.branchViewHeight()
	if idx < a.sideOff || idx >= a.sideOff+h {
		t.Fatalf("恢复的选中分支不可见: line=%d off=%d h=%d", idx, a.sideOff, h)
	}
	panel := a.viewBranchesPanel(50, h+1)
	if !strings.Contains(panel, "b24") {
		t.Fatalf("分支面板未显示恢复的选中项:\n%s", panel)
	}
}

// TestHoverDoesNotPollutePersistedSelection 鼠标悬停只做视觉高亮，
// 不得改变实时选中项，也不得覆盖持久化的“上次项目/分支”
// （避免启动后鼠标停在列表上或划过高亮覆盖恢复的选中项）。
func TestHoverDoesNotPollutePersistedSelection(t *testing.T) {
	isolateConfig(t)
	base := t.TempDir()
	dirA, dirB := filepath.Join(base, "A"), filepath.Join(base, "B")
	for _, d := range []string{dirA, dirB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspace.Write(dirA, workspace.File{Version: 1, Projects: []string{dirA, dirB}}); err != nil {
		t.Fatal(err)
	}
	f := &fakeSvc{root: dirA, refs: selectionRefs(), status: git.Status{Branch: "main"}}
	a := New(f)
	a.SetConfig(config.File{})
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	pump(t, a, a.refreshCmd(false))
	boxes := map[Pane]paneBox{}
	for _, b := range a.paneBoxes() {
		boxes[b.pane] = b
	}

	// 显式选择项目行 0 与分支 0 并持久化。
	a.pane = PaneProjects
	a.projectSel = 0
	a.commitProjectSelection()
	a.pane = PaneBranches
	a.sideOff = 0
	a.sideSel = 0
	a.sideSelKey = a.sideItems[0].key
	a.commitBranchSelection()
	a.persistWorkspaceSelection()
	savedBranch := a.savedBranchKey

	// 悬停项目第 2 行：只设置悬停高亮，选中项和持久化都保持原项目。
	projBox := boxes[PaneProjects]
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: projBox.x + 2, Y: projBox.y + 1 + 1})
	if a.projectSel != 0 {
		t.Fatalf("悬停不应改变项目选中行: %d", a.projectSel)
	}
	if a.hoverProject != 1 {
		t.Fatalf("项目悬停行 = %d，期望 1", a.hoverProject)
	}
	a.persistWorkspaceSelection()
	if ws, err := workspace.Load(dirA); err != nil || ws.LastProject != cleanProjectPath(dirA) {
		t.Fatalf("悬停污染了持久化项目: ws=%+v err=%v", ws, err)
	}

	// 悬停分支另一项：选中项和持久化仍保留显式选中的分支。
	brBox := boxes[PaneBranches]
	lines := a.sidebarLines()
	target := -1
	hoverItem := -1
	for i, ln := range lines {
		if ln.itemIdx >= 0 && ln.itemIdx != a.sideSel && ln.itemIdx-a.sideOff >= 0 && ln.itemIdx-a.sideOff < brBox.h-1 {
			target = i - a.sideOff // 相对 sideOff 的行号
			hoverItem = ln.itemIdx
			break
		}
	}
	if target >= 0 {
		a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: brBox.x + 2, Y: brBox.y + 1 + target})
		if a.sideSel != 0 {
			t.Fatalf("悬停不应改变分支选中项: %d", a.sideSel)
		}
		if a.hoverSide != hoverItem {
			t.Fatalf("分支悬停项 = %d，期望 %d", a.hoverSide, hoverItem)
		}
		a.persistWorkspaceSelection()
		if ws, err := workspace.Load(dirA); err != nil || ws.LastBranch != savedBranch {
			t.Fatalf("悬停污染了持久化分支: ws=%+v err=%v saved=%q", ws, err, savedBranch)
		}
	}
}
