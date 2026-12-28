package ui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// hitTest 根据坐标判断所在区域与内容行号（已扣除边框）。
// paneBoxOf 返回指定区域的矩形。
func (a *App) paneBoxOf(p Pane) (paneBox, bool) {
	for _, b := range a.paneBoxes() {
		if b.pane == p {
			return b, true
		}
	}
	return paneBox{}, false
}

func (a *App) hitTest(x, y int) (Pane, int, bool) {
	for _, b := range a.paneBoxes() {
		if x < b.x || x >= b.x+b.w || y < b.y || y >= b.y+b.h {
			continue
		}
		if x == b.x || x == b.x+b.w-1 || y == b.y || y == b.y+b.h-1 {
			return b.pane, -1, true
		}
		return b.pane, y - b.y - 1, true
	}
	return a.pane, -1, false
}

// scrollPane 处理滚轮：列表面板滚动视口，内容区滚动文本。
func (a *App) scrollPane(pane Pane, delta int) tea.Cmd {
	a.pane = pane
	clamp := func(v, max int) int {
		if v > max {
			v = max
		}
		if v < 0 {
			v = 0
		}
		return v
	}
	switch pane {
	case PaneProjects:
		a.projectOff = clamp(a.projectOff+delta, len(a.projectRows())-a.projectViewHeight())
		return nil
	case PaneBranches:
		h := a.branchViewHeight()
		max := len(a.sidebarLines()) - h
		a.sideOff = clamp(a.sideOff+delta, max)
		return nil
	case PaneChanges:
		a.changeOff = clamp(a.changeOff+delta, len(a.changesRows)-a.changesViewHeight())
		return nil
	case PaneFiles:
		a.fileOff = clamp(a.fileOff+delta, len(a.fileRows)-a.fileViewHeight())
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
		// 滚轮只滚动视口，不改变选中提交，避免滚动时反复加载详情
		max := a.totalRows() - a.commitViewHeight()
		if max < 0 {
			max = 0
		}
		a.graphOff = clamp(a.graphOff+delta, max)
		return nil
	}
	return a.move(delta)
}

// drawerSplit 返回抽屉内文件列宽度（含边框）。
func (a *App) drawerSplit(width int) int {
	f := a.drawerLeftW
	if f <= 0 {
		f = width * 38 / 100
	}
	if f < 16 {
		f = 16
	}
	if max := width - 16; f > max {
		f = max
	}
	return f
}

// dragTo 根据拖动模式调整布局尺寸。
func (a *App) dragTo(x, y int) {
	l := a.panelLayout()
	clamp := func(v, lo, hi int) int {
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		return v
	}
	switch a.dragMode {
	case 7:
		a.projectH = clamp(y, 3, l.bodyH-10)
	case 1:
		a.leftW = clamp(x, 24, a.width-42)
	case 4:
		a.leftTopH = clamp(y-(l.projH+1), 4, l.bodyH-l.projH-7)
	case 2:
		a.rightTopH = clamp(y, 4, l.bodyH-8)
	case 5:
		drawerH := y - (l.rightTopH + 1)
		cmdH := l.bodyH - (l.rightTopH + 1 + drawerH) - 1
		if cmdH < 2 {
			cmdH = 2
		}
		if max := l.bodyH - l.rightTopH - 6; cmdH > max {
			cmdH = max
		}
		a.cmdH = cmdH
	case 3:
		w := x - (l.leftW + 1)
		a.drawerLeftW = clamp(w, 14, l.rightW-16)
	}
}
