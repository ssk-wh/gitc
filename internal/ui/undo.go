package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/stats"
)

// undoEntry 是一次可撤销操作前的快照。
type undoEntry struct {
	Head   string    `json:"head"`
	Branch string    `json:"branch"`
	Name   string    `json:"name"`
	At     time.Time `json:"at"`
}

// undoConfigDir 可在测试中替换。
var undoConfigDir = os.UserConfigDir

type undoState struct {
	Entries []undoEntry `json:"entries"`
}

func undoPath() string {
	dir, err := undoConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "gitc", "undo.json")
}

// saveUndo 持久化撤销栈（失败静默）。
func (a *App) saveUndo() {
	p := undoPath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	b, err := json.Marshal(undoState{Entries: a.undoStack})
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, p)
}

// loadUndo 读取持久化的撤销栈（最多 20 条）。
func (a *App) loadUndo() {
	p := undoPath()
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var st undoState
	if json.Unmarshal(b, &st) != nil {
		return
	}
	if len(st.Entries) > 20 {
		st.Entries = st.Entries[len(st.Entries)-20:]
	}
	a.undoStack = st.Entries
}

// isUndoableOp 判断操作是否会改变 HEAD/工作区，值得记录快照。
// 取消暂存（reset HEAD）、冲突解决（checkout --ours/--theirs）和新建分支（checkout -b）
// 不改变 HEAD 历史，记录它们会导致撤销时误 reset --hard 丢改动。
func isUndoableOp(name string) bool {
	if name == "reset HEAD" {
		return false
	}
	if strings.HasPrefix(name, "checkout --ours") || strings.HasPrefix(name, "checkout --theirs") {
		return false
	}
	if strings.HasPrefix(name, "checkout -b") {
		return false
	}
	for _, p := range []string{"reset", "checkout", "revert", "merge", "rebase", "cherry-pick", "pull", "squash"} {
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
	a.confirm(fmt.Sprintf(i18n.S("撤销：%s", "undo: %s"), e.Name),
		fmt.Sprintf(i18n.S("将 reset --hard 回到 %s；当前未提交改动会自动备份到 stash", "reset --hard to %s; current uncommitted changes are backed up to stash"), shortSHA(e.Head)),
		"git reset --hard "+shortSHA(e.Head), true, func(a *App) tea.Cmd {
			stats.Record("undo", 0, true)
			a.undoStack = a.undoStack[:len(a.undoStack)-1]
			a.saveUndo()
			return a.backupAndReset(e.Head, e.Branch, "undo "+e.Name)
		})
	return nil
}

// backupAndReset 先把未提交改动备份到 stash，再（必要时切回原分支）reset --hard。
// branch 为空表示只回退当前分支。
func (a *App) backupAndReset(hash, branch, name string) tea.Cmd {
	dirty := a.status.Dirty()
	cur := a.status.Branch
	a.undoSuppress = true
	cmd := a.runOp(name, func(ctx context.Context) (string, error) {
		if dirty {
			if branch != "" && branch != cur {
				// 跨分支撤销需要清理工作区才能 checkout，用 stash push -u 同时完成备份与清理。
				if _, err := a.svc.RunGitArgs(ctx, []string{"stash", "push", "-u", "-m", "gitc undo backup"}); err != nil {
					return "", err
				}
			} else {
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
		}
		if branch != "" && branch != cur {
			if _, err := a.svc.RunGitArgs(ctx, []string{"checkout", branch}); err != nil {
				return "", err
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
