package ui

import (
	"context"
	"errors"
	"reflect"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/stats"
)

// onAutoRefreshTickMsg 处理 autoRefreshTickMsg 消息。
func (a *App) onAutoRefreshTickMsg(m autoRefreshTickMsg) (tea.Model, tea.Cmd) {
	next := autoRefreshTickCmd()
	if a.busy {
		return a, next
	}
	a.autoTicks++
	cmds := []tea.Cmd{a.autoRefreshCmd(), next}
	if a.autoTicks%5 == 0 {
		cmds = append(cmds, a.loadWorktreesCmd())
	}
	return a, tea.Batch(cmds...)
}

// onRefreshMsg 处理 refreshMsg 消息。
func (a *App) onRefreshMsg(m refreshMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.refreshGen {
		return a, nil
	}
	status, refs, state, stashes := a.status, a.refs, a.state, a.stashes
	if m.statusErr == nil {
		status = m.status
		if m.quick {
			status.Untracked = a.status.Untracked
		}
	}
	if m.refsErr == nil {
		refs = m.refs
	}
	if m.stateErr == nil {
		state = m.state
	}
	if !m.quick && m.stashesErr == nil {
		stashes = m.stashes
	}
	if m.err != nil {
		msg := firstLine(m.err.Error())
		if !m.auto || a.refreshErr != msg {
			a.setToast(msg, true)
		}
		a.refreshErr = msg
	} else {
		a.refreshErr = ""
	}
	oldStatus := a.status
	oldRefs := a.refs
	oldState := a.state
	oldStashes := a.stashes
	statusChanged := !reflect.DeepEqual(oldStatus, status)
	refsChanged := !reflect.DeepEqual(oldRefs, refs)
	stateChanged := !reflect.DeepEqual(oldState, state)
	stashesChanged := !reflect.DeepEqual(oldStashes, stashes)
	same := !statusChanged && !refsChanged && !stateChanged && !stashesChanged
	if same {
		// 缓存恢复后的校验刷新/自动刷新未发现变化：不重建图布局、侧栏与改动区。
		if m.auto || !a.loadingLog {
			a.verifyAfterRestore = false
		}
		if m.quick {
			return a, a.refreshCmd(false)
		}
		return a, nil
	}
	oldOID := oldStatus.OID
	oldBranch := oldStatus.Branch
	oldDetached := oldStatus.Detached
	a.status = status
	if a.currentPath != "" {
		a.projectBranch[a.currentPath] = status.Branch
	}
	a.refs = refs
	a.state = state
	a.stashes = stashes
	if refsChanged {
		a.rebuildCommitColors()
		if len(a.commits) > 0 {
			a.rebuildLayout()
		}
	}
	if refsChanged || stashesChanged || status.Branch != oldBranch || status.Detached != oldDetached {
		a.rebuildSidebar()
	}
	if statusChanged {
		a.rebuildChanges()
		a.clampSelection()
	}
	a.invalidateView()
	var extra tea.Cmd
	if statusChanged && a.onDirtyRow() {
		extra = a.loadWorkingFiles()
	}
	checkChanges := m.auto || a.verifyAfterRestore
	if checkChanges && !a.loadingLog {
		a.verifyAfterRestore = false
		if status.OID != oldOID || status.Branch != oldBranch || !sameRefs(oldRefs, refs) {
			extra = tea.Batch(extra, a.reloadLogCmdPreserve())
		}
	}
	if m.quick {
		return a, tea.Batch(a.refreshCmd(false), extra)
	}
	return a, extra
}

// onLogBatchMsg 处理 logBatchMsg 消息。
func (a *App) onLogBatchMsg(m logBatchMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.logGen {
		return a, nil
	}
	if a.logPreserve {
		// 首批数据到达：用新流替换缓存画面
		a.logPreserve = false
		a.commits = nil
		a.commitColor = map[string]int{}
		a.builder = graph.NewBuilder()
		a.layout = a.builder.Layout()
		a.invalidateView()
	}
	a.loadingLog = !m.done
	if m.done {
		a.logFailed = m.err != nil
	}
	if len(m.commits) > 0 {
		first := a.builder.Len() == 0
		a.commits = append(a.commits, m.commits...)
		a.builder.SetColorOf(a.commitColor)
		for _, c := range m.commits {
			a.builder.Add(graph.Commit{Hash: c.Hash, Parents: c.Parents})
		}
		a.layout = a.builder.Layout()
		a.invalidateView()
		if len(a.commits) >= maxCommits && !m.done {
			a.truncated = true
		}
		// 颜色/分支排序较重：首批与结束（或用户刷新）时计算，流式过程中节流
		if first || m.done {
			a.rebuildCommitColors()
			a.rebuildSidebar()
		}
		if m.done {
			a.rebuildLayout()
		}
		a.restoreSelection()
	}
	extra := a.loadFilesForSelection()
	if m.err != nil && !errors.Is(m.err, context.Canceled) {
		a.setToast(firstLine(m.err.Error()), true)
	}
	if m.done {
		return a, extra
	}
	cmd := readBatchN(a.stream, a.logGen, 1000)
	if !a.ticking {
		a.ticking = true
		return a, tea.Batch(cmd, extra, spinnerTickCmd())
	}
	return a, tea.Batch(cmd, extra)
}

// onOpDoneMsg 处理 opDoneMsg 消息。
func (a *App) onOpDoneMsg(m opDoneMsg) (tea.Model, tea.Cmd) {
	if m.id != a.opID || !a.busy {
		return a, nil
	}
	a.busy = false
	a.taskName = ""
	a.opCancel = nil
	status := 1
	if m.err != nil {
		status = 2
	}
	var opCommands []commandEntry
	a.opStatus[m.id] = status
	a.activeOp.Store(0)
	for i := range a.commands {
		if a.commands[i].opID == m.id {
			a.commands[i].status = status
			opCommands = append(opCommands, a.commands[i])
		}
	}
	out := m.out
	if m.err == nil && len(a.opProgress) > 0 {
		progress := strings.Join(a.opProgress, string(rune(10)))
		if strings.TrimSpace(out) == "" {
			out = progress
		} else {
			out = strings.TrimRight(out, string(rune(10))) + string(rune(10)) + progress
		}
	}
	a.opProgress = nil
	a.logResult(m.name, opCommands, out, m.err)
	if errors.Is(m.err, context.Canceled) {
		a.setToast(i18n.S("已取消", "cancelled"), false)
	} else if m.err != nil {
		if strings.HasPrefix(m.name, "remove worktree") {
			a.pendingRemoveWorktreePath, a.pendingRemoveWorktreeProject = "", ""
		}
		// 失败/取消的操作不应留下误导性的撤销记录。
		if !a.undoSuppress && len(a.undoStack) > 0 {
			if e := a.undoStack[len(a.undoStack)-1]; e.Name == m.name {
				a.undoStack = a.undoStack[:len(a.undoStack)-1]
				a.saveUndo()
			}
		}
		a.setToast(firstLine(m.err.Error())+errorHint(m.err.Error()), true)
	} else {
		if strings.HasPrefix(m.name, "remove worktree") && a.pendingRemoveWorktreePath != "" {
			removed, project := a.pendingRemoveWorktreePath, a.pendingRemoveWorktreeProject
			a.pendingRemoveWorktreePath, a.pendingRemoveWorktreeProject = "", ""
			if cleanProjectPath(a.currentPath) == cleanProjectPath(removed) {
				a.setToast(i18n.S("已删除当前 worktree，切换回主项目", "deleted current worktree; switched back to main project"), false)
				if idx := a.projectIndex(project); idx >= 0 {
					if sw := a.switchProject(idx); sw != nil {
						return a, sw
					}
				}
			}
		}
		switch {
		case strings.HasPrefix(m.name, "squash"):
			// 合并只改本地，明确告知未推送且可撤销。
			a.setToast(i18n.S("已合并为本地提交（未推送），按 U 可撤销", "squashed into one local commit (not pushed); press U to undo"), false)
		default:
			switch {
			case strings.HasPrefix(m.name, "commit"):
				stats.Record("commit", 0, true)
			case strings.HasPrefix(m.name, "push"):
				stats.Record("push", 0, true)
			}
			a.setToast(i18n.S("完成: ", "done: ")+m.name, false)
		}
	}
	cmds := []tea.Cmd{a.refreshCmd(false), a.reloadLogCmd()}
	if strings.HasPrefix(m.name, "worktree") || strings.HasPrefix(m.name, "remove worktree") {
		// 锁定/移除/清理后立即刷新 worktree 列表，不必等定时轮询。
		cmds = append(cmds, a.loadWorktreesCmd())
	}
	return a, tea.Batch(cmds...)
}
