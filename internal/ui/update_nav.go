package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// move 按面板移动选择并触发对应的异步加载。
func (a *App) move(delta int) tea.Cmd {
	switch a.pane {
	case PaneProjects:
		a.restoreProjectPending = false
		a.projectSel += delta
		a.ensureProjectVisible()
		a.commitProjectSelection()
		a.persistWorkspaceSelection()
		return nil
	case PaneBranches:
		a.moveSidebar(delta)
		return a.selectBranchTip()
	case PaneChanges:
		return a.moveChange(delta)
	case PaneFiles:
		return a.moveFile(delta)
	case PaneContent:
		a.content.offset += delta
		a.clampContentScroll()
		return nil
	case PaneLog:
		a.cmdOffset -= delta
		a.clampCmdOffset()
		return nil
	case PaneInfo:
		a.infoOff += delta
		a.clampInfoOffset()
		return nil
	case PaneCommits:
		a.clearCommitSelection()
		a.graphSel += delta
		a.clampSelection()
		if c := a.selectedCommit(); c != nil {
			a.selHash = c.Hash
		}
		return a.loadFilesForSelection()
	default:
		a.clearCommitSelection()
		a.graphSel += delta
		a.clampSelection()
		if c := a.selectedCommit(); c != nil {
			a.selHash = c.Hash
		}
		return a.loadFilesForSelection()
	}
}

// extendCommitSelection 键盘 Shift+方向键扩展连续提交选择，等价鼠标 Ctrl+点击。
func (a *App) extendCommitSelection(delta int) tea.Cmd {
	if a.onDirtyRow() || a.totalRows() <= a.dirtyOffset() {
		return nil
	}
	return a.extendCommitSelectionTo(a.graphSel + delta)
}

// extendCommitSelectionTo 把多选活动行移动到 target 并保持锚点不变。
func (a *App) extendCommitSelectionTo(target int) tea.Cmd {
	if a.onDirtyRow() || a.totalRows() <= a.dirtyOffset() {
		return nil
	}
	if a.commitAnchor < 0 {
		a.commitAnchor = a.graphSel
	}
	minRow, maxRow := a.dirtyOffset(), a.totalRows()-1
	if target < minRow {
		target = minRow
	}
	if target > maxRow {
		target = maxRow
	}
	a.graphSel = target
	a.clampSelection()
	if c := a.selectedCommit(); c != nil {
		a.selHash = c.Hash
	} else {
		a.selHash = ""
	}
	return a.loadFilesForSelection()
}

// moveFile 在文件区移动并加载内容。
func (a *App) moveFile(delta int) tea.Cmd {
	if len(a.fileRows) == 0 {
		return nil
	}
	a.fileSel += delta
	if a.fileSel < 0 {
		a.fileSel = 0
	}
	if a.fileSel >= len(a.fileRows) {
		a.fileSel = len(a.fileRows) - 1
	}
	a.ensureFileVisible()
	if f := a.selectedFile(); f != nil {
		return a.loadFileContent(*f, a.filesOwner == "work")
	}
	if n := a.selectedFileNode(); n != nil && n.dir {
		a.content = detailModel{title: n.path + "/", lines: []string{i18n.S("（目录）按 Enter 展开/折叠", "(directory) press Enter to expand/collapse")}}
	}
	return nil
}

// moveChange 在左下改动区移动并加载内容。
func (a *App) moveChange(delta int) tea.Cmd {
	if len(a.changesRows) == 0 {
		return nil
	}
	a.changeSel += delta
	if a.changeSel < 0 {
		a.changeSel = 0
	}
	if a.changeSel >= len(a.changesRows) {
		a.changeSel = len(a.changesRows) - 1
	}
	a.ensureChangeVisible()
	if f := a.selectedChangeEntry(); f != nil {
		return a.loadFileContent(*f, true)
	}
	if n := a.selectedChangeNode(); n != nil && n.dir {
		a.content = detailModel{title: n.path + "/", lines: []string{i18n.S("（目录）按 Enter 展开/折叠", "(directory) press Enter to expand/collapse")}}
	}
	return nil
}

// rebuildLayout 用当前完整颜色映射重建提交图（分支着色）。
func (a *App) rebuildLayout() {
	b := graph.NewBuilder()
	b.SetColorOf(a.commitColor)
	for _, c := range a.commits {
		b.Add(graph.Commit{Hash: c.Hash, Parents: c.Parents})
	}
	a.builder = b
	a.layout = b.Layout()
	a.invalidateView()
}

// selectBranchTip 选中分支后，把提交区定位到其 tip 并加载文件。
func (a *App) selectBranchTip() tea.Cmd {
	it := a.selectedSideItem()
	if it == nil {
		return nil
	}
	target := it.ref.Target
	if it.kind == sideStash {
		target = it.stash.Hash
	}
	if target == "" {
		return nil
	}
	for i, c := range a.visibleCommits() {
		if c.Hash == target {
			a.graphSel = i + a.dirtyOffset()
			a.clampSelection()
			a.selHash = c.Hash
			return a.loadFilesForSelection()
		}
	}
	return nil
}

// moveToEdge 跳到当前面板首/尾。
func (a *App) moveToEdge(last bool) tea.Cmd {
	switch a.pane {
	case PaneProjects:
		rows := a.projectRows()
		if len(rows) > 0 {
			a.restoreProjectPending = false
			if last {
				a.projectSel = len(rows) - 1
			} else {
				a.projectSel = 0
			}
			a.ensureProjectVisible()
			a.commitProjectSelection()
			a.persistWorkspaceSelection()
		}
	case PaneBranches:
		if len(a.sideItems) > 0 {
			if last {
				a.sideSel = len(a.sideItems) - 1
			} else {
				a.sideSel = 0
			}
			a.sideSelKey = a.sideItems[a.sideSel].key
			a.ensureSideVisible()
			a.commitBranchSelection()
			a.persistWorkspaceSelection()
			return a.selectBranchTip()
		}
	case PaneChanges:
		if len(a.changesRows) > 0 {
			if last {
				a.changeSel = len(a.changesRows) - 1
			} else {
				a.changeSel = 0
			}
			a.ensureChangeVisible()
			if f := a.selectedChangeEntry(); f != nil {
				return a.loadFileContent(*f, true)
			}
		}
	case PaneFiles:
		if len(a.files) > 0 {
			if last {
				a.fileSel = len(a.files) - 1
			} else {
				a.fileSel = 0
			}
			a.ensureFileVisible()
			if f := a.selectedFile(); f != nil {
				return a.loadFileContent(*f, a.filesOwner == "work")
			}
		}
	case PaneContent:
		if last {
			a.content.offset = len(a.content.lines)
		} else {
			a.content.offset = 0
		}
		a.clampContentScroll()
	case PaneLog:
		if last {
			a.cmdOffset = 0
		} else {
			a.cmdOffset = len(a.commands)
		}
		a.clampCmdOffset()
	case PaneInfo:
		if last {
			a.infoOff = a.infoLineCount()
		} else {
			a.infoOff = 0
		}
		a.clampInfoOffset()
	default:
		a.graphSel = a.totalRows() - 1
		if !last {
			a.graphSel = 0
		}
		a.clampSelection()
		if c := a.selectedCommit(); c != nil {
			a.selHash = c.Hash
		}
		return a.loadFilesForSelection()
	}
	return nil
}
