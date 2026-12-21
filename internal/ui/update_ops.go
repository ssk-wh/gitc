package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// —— 各类动作 ——

func (a *App) fetch(prune bool) tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	name := "fetch"
	if prune {
		name = "fetch --prune"
	}
	return a.runProgressOp(name, func(ctx context.Context, progress func(string)) (string, error) {
		return a.svc.Fetch(ctx, prune, progress)
	})
}

func (a *App) pull() tea.Cmd {
	return a.pullWith(false)
}

// pullWith 拉取当前分支；rebase 为 true 时使用 git pull --rebase。
func (a *App) pullWith(rebase bool) tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	if a.status.Detached || a.status.Branch == "" {
		a.setToast(i18n.S("分离 HEAD 状态下无法拉取", "cannot pull on detached HEAD"), true)
		return nil
	}
	if a.status.Upstream == "" {
		// 没有上游时 git pull 可能按 remote 的默认 fetch 配置拉到别的分支，直接拒绝。
		a.setToast(i18n.S("当前分支没有上游分支，无法拉取；请先右键当前分支 → 设为当前分支上游",
			"branch has no upstream; right-click the branch and set upstream first"), true)
		return nil
	}
	name := "pull"
	if rebase {
		name = "pull --rebase"
	}
	return a.runProgressOp(name, func(ctx context.Context, progress func(string)) (string, error) {
		return a.svc.Pull(ctx, rebase, progress)
	})
}

func (a *App) push() tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	branch := a.status.Branch
	if a.status.Upstream == "" {
		local := branch
		if local == "" {
			local = "HEAD"
		}
		a.confirm(i18n.S("当前分支没有上游", "no upstream configured"),
			i18n.S("是否推送到 origin 并设置上游？", "Push to origin and set upstream?"),
			"git push -u origin "+local, false, func(a *App) tea.Cmd {
				return a.runProgressOp("push -u", func(ctx context.Context, progress func(string)) (string, error) {
					return a.svc.Push(ctx, git.PushOptions{SetUpstream: true}, branch, progress)
				})
			})
		return nil
	}
	return a.runProgressOp("push", func(ctx context.Context, progress func(string)) (string, error) {
		return a.svc.Push(ctx, git.PushOptions{}, branch, progress)
	})
}

func (a *App) pushTag(ref git.Ref) tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	a.confirm(i18n.S("推送标签 "+ref.Name, "push tag "+ref.Name),
		i18n.S("推送到 origin。", "Push to origin."),
		"git push origin refs/tags/"+ref.Name, false, func(a *App) tea.Cmd {
			return a.runProgressOp("push tag", func(ctx context.Context, progress func(string)) (string, error) {
				return a.svc.PushTag(ctx, "origin", ref.Name, progress)
			})
		})
	return nil
}

func (a *App) runProgressOp(name string, fn func(ctx context.Context, progress func(string)) (string, error)) tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	a.busy = true
	a.opID++
	id := a.opID
	a.activeOp.Store(int64(id))
	a.opProgress = nil
	a.taskName = name
	msgs := a.msgs
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	a.opCancel = cancel
	return tea.Batch(func() tea.Msg {
		if err := ctx.Err(); err != nil {
			cancel()
			return opDoneMsg{id: id, name: name, err: err}
		}
		progress := func(line string) {
			select {
			case msgs <- progressMsg{id: id, line: line}:
			default:
			}
		}
		out, err := fn(ctx, progress)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		cancel()
		return opDoneMsg{id: id, name: name, out: out, err: err}
	}, spinnerTickCmd())
}

func (a *App) stashPrompt() tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	if !a.status.Dirty() {
		a.setToast(i18n.S("工作区没有改动", "no local changes"), false)
		return nil
	}
	a.prompt(i18n.S("stash 消息（可留空）", "stash message (optional)"), "", "", func(a *App, v string) tea.Cmd {
		msg := strings.TrimSpace(v)
		return a.runOp("stash", func(ctx context.Context) (string, error) {
			return a.svc.Stash(ctx, msg, true)
		})
	})
	return nil
}

func (a *App) commitPrompt(amend bool) tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	if !amend && len(a.status.Staged) == 0 {
		a.setToast(i18n.S("没有已暂存的改动（空格键暂存文件）", "nothing staged (press space on a file)"), true)
		return nil
	}
	initial := ""
	title := i18n.S("提交信息（Ctrl+S 提交，Esc 取消）", "commit message (Ctrl+S commit, Esc cancel)")
	if amend {
		title = i18n.S("amend（留空保留原提交信息）", "amend (leave empty to keep message)")
	}
	a.promptText(title, i18n.S("标题", "subject"), initial, func(a *App, v string) tea.Cmd {
		msg := strings.TrimRight(v, "\n")
		if strings.TrimSpace(msg) == "" && !amend {
			a.setToast(i18n.S("提交信息不能为空", "commit message required"), true)
			return nil
		}
		return a.runOp("commit", func(ctx context.Context) (string, error) {
			return a.svc.Commit(ctx, msg, amend)
		})
	})
	return nil
}

func (a *App) openStateMenu() {
	kind := a.state.Kind
	label := map[string]string{
		git.StateMerge:      "merge",
		git.StateRebase:     "rebase",
		git.StateCherryPick: "cherry-pick",
		git.StateRevert:     "revert",
	}[kind]
	a.choose(fmt.Sprintf(i18n.S("%s 进行中", "%s in progress"), label), []choice{
		{label: i18n.S("继续（continue）", "continue"), desc: i18n.S("解决冲突并暂存后继续", "resolve & stage, then continue"), action: func(a *App) tea.Cmd {
			return a.runOp(label+" --continue", func(ctx context.Context) (string, error) {
				return a.svc.ContinueOperation(ctx, kind)
			})
		}},
		{label: i18n.S("终止（abort）", "abort"), desc: i18n.S("回到操作前的状态", "return to the previous state"), action: func(a *App) tea.Cmd {
			a.confirm(i18n.S("确认终止 "+label, "confirm abort "+label), i18n.S("将放弃本次操作。", "This abandons the operation."),
				"git "+label+" --abort", true, func(a *App) tea.Cmd {
					return a.runOp(label+" --abort", func(ctx context.Context) (string, error) {
						return a.svc.AbortOperation(ctx, kind)
					})
				})
			return nil
		}},
	})
}

// openSearchInline 进入行内搜索（`/`），结果实时展示在主列表。
func (a *App) openSearchInline() {
	a.clearCommitSelection()
	a.searchGen++
	a.searching = false
	a.searchActive = true
	a.searchResults = nil
	a.searchQuery = ""
	ti := newTextInput(i18n.S("输入 hash 或提交信息", "hash or commit message"))
	ti.SetValue(a.filter)
	ti.CursorEnd()
	a.searchInput = ti
}
