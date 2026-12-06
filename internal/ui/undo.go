package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// undoEntry 是一次可撤销操作前的快照。
type undoEntry struct {
	head   string
	branch string
	name   string
	at     time.Time
}

// isUndoableOp 判断操作是否会改变 HEAD/工作区，值得记录快照。
func isUndoableOp(name string) bool {
	for _, p := range []string{"reset", "checkout", "revert", "merge", "rebase", "cherry-pick", "pull"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// undoLastOp 撤销最近一次可撤销操作（reset --hard 回到操作前的 HEAD）。
func (a *App) undoLastOp() tea.Cmd {
	if len(a.undoStack) == 0 {
		a.setToast(i18n.S("没有可撤销的操作", "nothing to undo"), false)
		return nil
	}
	e := a.undoStack[len(a.undoStack)-1]
	a.confirm(fmt.Sprintf(i18n.S("撤销：%s", "undo: %s"), e.name),
		fmt.Sprintf(i18n.S("将 reset --hard 回到 %s；当前未提交改动会自动备份到 stash", "reset --hard to %s; current uncommitted changes are backed up to stash"), shortSHA(e.head)),
		"git reset --hard "+shortSHA(e.head), true, func(a *App) tea.Cmd {
			a.undoStack = a.undoStack[:len(a.undoStack)-1]
			return a.backupAndReset(e.head, "undo "+e.name)
		})
	return nil
}

// backupAndReset 先把未提交改动备份到 stash，再 reset --hard 到指定提交。
func (a *App) backupAndReset(hash, name string) tea.Cmd {
	dirty := a.status.Dirty()
	a.undoSuppress = true
	cmd := a.runOp(name, func(ctx context.Context) (string, error) {
		if dirty {
			out, err := a.svc.RunGitArgs(ctx, []string{"stash", "create"})
			if err != nil {
				return "", err
			}
			if h := strings.TrimSpace(out); h != "" {
				if _, err := a.svc.RunGitArgs(ctx, []string{"stash", "store", "-m", "gitc undo backup", h}); err != nil {
					return "", err
				}
			}
		}
		return a.svc.RunGitArgs(ctx, []string{"reset", "--hard", hash})
	})
	a.undoSuppress = false
	return cmd
}

// reflogMsg 是读取到的 reflog 记录。
type reflogMsg struct {
	lines []string
	err   error
}

// openReflog 读取最近 20 条 reflog，供选择回退。
func (a *App) openReflog() tea.Cmd {
	svc := a.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		out, err := svc.RunGitArgs(ctx, []string{"reflog", "-n", "20", "--format=%h %gs"})
		var lines []string
		if err == nil {
			for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
				if strings.TrimSpace(l) != "" {
					lines = append(lines, l)
				}
			}
		}
		return reflogMsg{lines: lines, err: err}
	}
}
