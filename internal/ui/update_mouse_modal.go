package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// anchorMenu 为键盘打开的菜单设置锚点（靠近当前面板）。
func (a *App) anchorMenu() {
	b, ok := a.paneBoxOf(a.pane)
	if !ok {
		return
	}
	// 与鼠标右键一致：菜单锚点落在当前选中行上。
	x := b.x + 2
	y := b.y + 1
	switch a.pane {
	case PaneProjects:
		y += a.projectSel - a.projectOff
	case PaneBranches:
		for i, ln := range a.sidebarLines() {
			if ln.itemIdx == a.sideSel {
				y += i - a.sideOff
				break
			}
		}
	case PaneChanges:
		y += a.changeSel - a.changeOff
	case PaneCommits:
		y += a.graphSel - a.graphOff
	case PaneFiles:
		y += a.fileSel - a.fileOff
	}
	if y < b.y+1 {
		y = b.y + 1
	}
	if max := b.y + b.h - 2; y > max {
		y = max
	}
	a.modalAnchorX, a.modalAnchorY = x, y
}

// mouseClick 选中鼠标所在行；right 为 true 时只选中不执行双击动作。
// activateProjectRow 展开/折叠项目节点或切换到 worktree。
func (a *App) activateProjectRow() tea.Cmd {
	rows := a.projectRows()
	if a.projectSel < 0 || a.projectSel >= len(rows) {
		return nil
	}
	r := rows[a.projectSel]
	if r.worktree != nil {
		if worktreeInvalid(*r.worktree) {
			a.setToast(i18n.S("worktree 已失效：目录或 git 元数据不存在，可按 b 打开菜单清理记录", "worktree is invalid: directory or git metadata is missing; press b to prune"), true)
			return nil
		}
		return a.switchToWorktree(r.project.Path, r.worktree.Path)
	}
	if len(a.worktrees[r.project.Path]) > 1 {
		a.toggleProjectExpanded(r.project.Path)
		return nil
	}
	return a.switchProject(a.projectIndex(r.project.Path))
}

func (a *App) mouseClick(m tea.MouseMsg, right bool) (tea.Cmd, bool) {
	pane, row, ok := a.hitTest(m.X, m.Y)
	if !ok {
		return nil, false
	}
	a.pane = pane
	switch pane {
	case PaneBranches:
		a.ensureSideVisible()
		lines := a.sidebarLines()
		idx := a.sideOff + row
		if idx < 0 || idx >= len(lines) {
			return nil, true
		}
		ln := lines[idx]
		if ln.itemIdx < 0 {
			if !right {
				a.toggleSection(ln.section)
			}
			return nil, true
		}
		a.sideSel = ln.itemIdx
		a.sideSelKey = a.sideItems[a.sideSel].key
		if it := a.sideItems[a.sideSel]; it.kind == sideProject {
			if !right {
				return a.switchProject(a.projectIndex(it.project.Path)), true
			}
			return nil, true
		}
		a.commitBranchSelection()
		a.persistWorkspaceSelection()
		cmd := a.selectBranchTip()
		if !right && a.isDoubleClick("side:"+a.sideSelKey) {
			return a.sidebarEnter(&a.sideItems[a.sideSel]), true
		}
		return cmd, true
	case PaneProjects:
		if row < 0 {
			return nil, true
		}
		rows := a.projectRows()
		idx := a.projectOff + row
		if idx < 0 || idx >= len(rows) {
			return nil, true
		}
		a.pane = PaneProjects
		a.restoreProjectPending = false
		a.projectSel = idx
		a.ensureProjectVisible()
		a.commitProjectSelection()
		a.persistWorkspaceSelection()
		if right {
			// 菜单统一由外层右键处理，避免重复打开
			return nil, true
		}
		return a.activateProjectRow(), true
	case PaneCommits:
		if row < 0 {
			// 只有左键点击标题栏才打开分支筛选；点边框/右键不弹菜单
			if b, ok := a.paneBoxOf(PaneCommits); right && ok && m.Y == b.y {
				a.modalAnchorX, a.modalAnchorY = m.X, m.Y
				a.openBranchFilterMenu()
			}
			return nil, true
		}
		idx := a.graphOff + row
		if idx < 0 || idx >= a.totalRows() {
			return nil, true
		}
		switch {
		case idx < a.dirtyOffset():
			// 未提交行不参与多选
			a.clearCommitSelection()
			a.graphSel = idx
		case m.Ctrl && !right:
			if a.commitAnchor < 0 {
				anchor := a.graphSel
				if anchor < a.dirtyOffset() || anchor >= a.totalRows() || anchor == idx {
					anchor = idx
				}
				a.commitAnchor = anchor
			}
			a.graphSel = idx
		case right && a.commitAnchor >= 0 && a.rowInCommitSelection(idx):
			// 右键点在已选区间内：保留区间，不改变活动行
		default:
			a.clearCommitSelection()
			a.graphSel = idx
		}
		a.clampSelection()
		cmd := a.loadFilesForSelection()
		key := "row:" + i18n.S("dirty", "dirty")
		if c := a.selectedCommit(); c != nil {
			a.selHash = c.Hash
			key = "commit:" + c.Hash
		}
		if !right && !m.Ctrl && a.isDoubleClick(key) {
			if a.onDirtyRow() {
				a.pane = PaneFiles
				a.ensureFileVisible()
				return cmd, true
			}
			if c := a.selectedCommit(); c != nil {
				return a.openCommitDetail(c.Hash), true
			}
		}
		return cmd, true
	case PaneChanges:
		idx := a.changeOff + row
		if idx < 0 || idx >= len(a.changesRows) {
			return nil, true
		}
		a.changeSel = idx
		a.ensureChangeVisible()
		n := a.changesRows[idx].node
		if !right && a.isDoubleClick("chg:"+n.path) {
			if n.dir {
				a.toggleChangeDir(n)
				return nil, true
			}
			if f := a.selectedChangeEntry(); f != nil {
				return a.openWorkingFileDiff(*f), true
			}
		}
		if !n.dir {
			if f := a.selectedChangeEntry(); f != nil {
				return a.loadFileContent(*f, true), true
			}
		}
		return nil, true
	case PaneFiles:
		idx := a.fileOff + row
		if idx < 0 || idx >= len(a.fileRows) {
			return nil, true
		}
		a.fileSel = idx
		a.ensureFileVisible()
		n := a.fileRows[idx].node
		if n.dir {
			if !right {
				a.toggleFileDir(n)
			}
			return nil, true
		}
		f := a.selectedFile()
		if f == nil {
			return nil, true
		}
		cmd := a.loadFileContent(*f, a.filesOwner == "work")
		if !right && a.isDoubleClick("file:"+f.path) {
			if a.filesOwner == "work" {
				return a.openWorkingFileDiff(*f), true
			}
			sha := strings.TrimPrefix(a.filesOwner, "c:")
			return a.openCommitFileDiff(sha, f.status+" "+f.path, f.path), true
		}
		return cmd, true
	case PaneContent:
		if !right && a.content.entry.path != "" && a.isDoubleClick("content:"+a.content.entry.path) {
			if a.filesOwner == "work" {
				return a.openWorkingFileDiff(a.content.entry), true
			}
			sha := strings.TrimPrefix(a.filesOwner, "c:")
			if sha != "" {
				return a.openCommitFileDiff(sha, a.content.title, a.content.entry.path), true
			}
		}
		a.clampContentScroll()
		return nil, true
	case PaneLog:
		a.clampCmdOffset()
		return nil, true
	case PaneInfo:
		a.clampInfoOffset()
		return nil, true
	}
	return nil, false
}
