package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// handleInfoKey 处理提交信息区按键。
func (a *App) handleInfoKey(k tea.KeyMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "enter":
		if c := a.selectedCommit(); c != nil && !a.onDirtyRow() {
			return a.openCommitDetail(c.Hash), true
		}
		return nil, true
	case "b":
		a.openInfoHeaderMenu()
		return nil, true
	}
	return nil, false
}

// handleLogKey 处理命令历史区按键。
func (a *App) handleLogKey(k tea.KeyMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "b":
		a.openCommandsHeaderMenu()
		return nil, true
	}
	return nil, false
}

// handleChangesKey 处理左下工作区改动区按键。
func (a *App) handleChangesKey(k tea.KeyMsg) (tea.Cmd, bool) {
	f := a.selectedChangeEntry()
	n := a.selectedChangeNode()
	switch k.String() {
	case "enter":
		if n != nil && n.dir {
			a.toggleChangeDir(n)
			return nil, true
		}
		if f != nil {
			return a.openWorkingFileDiff(*f), true
		}
		return nil, true
	case " ":
		if n != nil && n.dir {
			a.toggleChangeDir(n)
			return nil, true
		}
		if f == nil {
			return nil, true
		}
		if a.busy {
			return a.busyToast(), true
		}
		if f.staged {
			path := f.path
			return a.runOp("unstage "+path, func(ctx context.Context) (string, error) {
				return a.svc.Unstage(ctx, path)
			}), true
		}
		path := f.path
		return a.runOp("stage "+path, func(ctx context.Context) (string, error) {
			return a.svc.Stage(ctx, path)
		}), true
	case "d":
		if f != nil {
			return a.discardFilePrompt(*f), true
		}
	case "D":
		a.discardAllPrompt()
		return nil, true
	case "b":
		return a.openContextMenu(), true
	}
	return nil, false
}

// handleFilesKey 处理文件区按键。
func (a *App) handleFilesKey(k tea.KeyMsg) (tea.Cmd, bool) {
	f := a.selectedFile()
	n := a.selectedFileNode()
	switch k.String() {
	case "enter":
		if n != nil && n.dir {
			a.toggleFileDir(n)
			return nil, true
		}
		if f != nil {
			if a.filesOwner == "work" {
				return a.openWorkingFileDiff(*f), true
			}
			sha := strings.TrimPrefix(a.filesOwner, "c:")
			return a.openCommitFileDiff(sha, f.status+" "+f.path, f.path), true
		}
		a.pane = PaneContent
		a.clampContentScroll()
		return nil, true
	case " ":
		if n != nil && n.dir {
			a.toggleFileDir(n)
			return nil, true
		}
		if f == nil || a.filesOwner != "work" {
			a.setToast(i18n.S("只能暂存工作区文件", "only working-tree files can be staged"), true)
			return nil, true
		}
		if a.busy {
			return a.busyToast(), true
		}
		if f.staged {
			path := f.path
			return a.runOp("unstage "+path, func(ctx context.Context) (string, error) {
				return a.svc.Unstage(ctx, path)
			}), true
		}
		path := f.path
		return a.runOp("stage "+path, func(ctx context.Context) (string, error) {
			return a.svc.Stage(ctx, path)
		}), true
	case "d":
		if f != nil && a.filesOwner == "work" {
			return a.discardFilePrompt(*f), true
		}
	case "D":
		if a.filesOwner == "work" {
			a.discardAllPrompt()
			return nil, true
		}
	case "b":
		return a.openContextMenu(), true
	case "+", "=":
		a.expandAllDirs(true)
		return nil, true
	case "-":
		a.expandAllDirs(false)
		return nil, true
	}
	return nil, false
}

// handleGraphKey 处理图区按键。
func (a *App) handleGraphKey(k tea.KeyMsg) (cmd tea.Cmd, handled bool) {
	switch k.String() {
	case "shift+up":
		return a.extendCommitSelection(-1), true
	case "shift+down":
		return a.extendCommitSelection(1), true
	case "shift+home":
		return a.extendCommitSelectionTo(a.dirtyOffset()), true
	case "shift+end":
		return a.extendCommitSelectionTo(a.totalRows() - 1), true
	case "enter":
		if a.onDirtyRow() {
			a.pane = PaneFiles
			a.ensureFileVisible()
			return nil, true
		}
		c := a.selectedCommit()
		if c == nil {
			return nil, true
		}
		return a.openCommitDetail(c.Hash), true
	case "y":
		c := a.selectedCommit()
		if c != nil {
			return a.copyToClipboard(c.Hash), true
		}
		return nil, true
	case "C":
		c := a.selectedCommit()
		if c == nil {
			return nil, true
		}
		a.confirm(i18n.S("摘取提交", "cherry-pick commit"),
			fmt.Sprintf("%s %s", c.Short, c.Subject),
			"git cherry-pick "+c.Hash, false,
			func(a *App) tea.Cmd {
				return a.runOp("cherry-pick", func(ctx context.Context) (string, error) {
					return a.svc.CherryPick(ctx, c.Hash)
				})
			})
		return nil, true
	case "V":
		c := a.selectedCommit()
		if c == nil {
			return nil, true
		}
		a.confirm(i18n.S("撤销提交", "revert commit"),
			fmt.Sprintf("%s %s", c.Short, c.Subject),
			"git revert --no-edit "+c.Hash, false,
			func(a *App) tea.Cmd {
				return a.runOp("revert", func(ctx context.Context) (string, error) {
					return a.svc.Revert(ctx, c.Hash)
				})
			})
		return nil, true
	case "X":
		c := a.selectedCommit()
		if c == nil {
			return nil, true
		}
		a.choose(i18n.S("重置当前分支到 "+c.Short, "reset current branch to "+c.Short), []choice{
			{submenu: true, label: i18n.S("软重置", "soft"), desc: i18n.S("保留索引与工作区", "keep index and worktree"), action: func(a *App) tea.Cmd {
				return a.doReset(c.Hash, git.ResetSoft)
			}},
			{submenu: true, label: i18n.S("混合重置", "mixed"), desc: i18n.S("保留工作区，清空索引", "keep worktree, reset index"), action: func(a *App) tea.Cmd {
				return a.doReset(c.Hash, git.ResetMixed)
			}},
			{submenu: true, label: i18n.S("硬重置", "hard"), desc: i18n.S("丢弃索引与工作区改动（危险）", "discard all changes (dangerous)"), action: func(a *App) tea.Cmd {
				return a.doReset(c.Hash, git.ResetHard)
			}},
		})
		return nil, true
	case "t":
		c := a.selectedCommit()
		if c == nil {
			return nil, true
		}
		a.tagPrompt(c)
		return nil, true
	case "b":
		return a.openContextMenu(), true
	case " ":
		if a.onDirtyRow() {
			return a.openContextMenu(), true
		}
		return nil, true
	case "d":
		if a.onDirtyRow() {
			return a.openContextMenu(), true
		}
		return nil, true
	case "n":
		c := a.selectedCommit()
		if c != nil {
			a.newBranchPrompt(c.Hash)
			return nil, true
		}
		return nil, true
	}
	return nil, false
}
