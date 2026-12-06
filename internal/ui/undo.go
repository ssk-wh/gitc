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
		fmt.Sprintf(i18n.S("将 reset --hard 回到 %s，会丢弃当前未提交改动", "reset --hard to %s (discards uncommitted changes)"), shortSHA(e.head)),
		"git reset --hard "+shortSHA(e.head), true, func(a *App) tea.Cmd {
			a.undoStack = a.undoStack[:len(a.undoStack)-1]
			a.undoSuppress = true
			cmd := a.runOp("reset --hard "+shortSHA(e.head), func(ctx context.Context) (string, error) {
				return a.svc.RunGitArgs(ctx, []string{"reset", "--hard", e.head})
			})
			a.undoSuppress = false
			return cmd
		})
	return nil
}
