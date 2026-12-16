package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/config"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/workspace"
)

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
