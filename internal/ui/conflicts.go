package ui

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// conflictFiles 返回去重后的冲突文件列表。
func (a *App) conflictFiles() []string {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, list := range [][]git.FileChange{a.status.Staged, a.status.Unstaged} {
		for _, f := range list {
			if f.Unmerged && !seen[f.Path] {
				seen[f.Path] = true
				out = append(out, f.Path)
			}
		}
	}
	return out
}

// openConflictPanel 列出冲突文件，选择后提供 ours/theirs/标记解决。
func (a *App) openConflictPanel() tea.Cmd {
	files := a.conflictFiles()
	if len(files) == 0 {
		a.setToast(i18n.S("没有冲突文件", "no conflicted files"), false)
		return nil
	}
	choices := make([]choice, 0, len(files))
	for _, path := range files {
		p := path
		choices = append(choices, choice{
			submenu: true,
			label:   truncate(p, 50),
			action: func(a *App) tea.Cmd {
				a.chooseConflictResolution(p)
				return nil
			},
		})
	}
	a.choose(i18n.S("冲突文件（选择处理方式）", "conflicted files (choose resolution)"), choices)
	return nil
}

// chooseConflictResolution 对单个冲突文件列出处理方式。
func (a *App) chooseConflictResolution(path string) {
	a.choose(fmt.Sprintf(i18n.S("解决冲突 %s", "resolve %s"), truncate(path, 40)), []choice{
		{label: i18n.S("使用我方（ours）", "use ours"), action: func(a *App) tea.Cmd {
			return a.resolveConflict(path, "ours")
		}},
		{label: i18n.S("使用对方（theirs）", "use theirs"), action: func(a *App) tea.Cmd {
			return a.resolveConflict(path, "theirs")
		}},
		{label: i18n.S("标记已解决（git add）", "mark resolved (git add)"), action: func(a *App) tea.Cmd {
			return a.runOp("add "+path, func(ctx context.Context) (string, error) {
				return a.svc.RunGitArgs(ctx, []string{"add", "--", path})
			})
		}},
	})
}

// resolveConflict 用一侧内容覆盖冲突文件并暂存。
func (a *App) resolveConflict(path, side string) tea.Cmd {
	return a.runOp("checkout --"+side+" "+path, func(ctx context.Context) (string, error) {
		if _, err := a.svc.RunGitArgs(ctx, []string{"checkout", "--" + side, "--", path}); err != nil {
			return "", err
		}
		return a.svc.RunGitArgs(ctx, []string{"add", "--", path})
	})
}
