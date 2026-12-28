package ui

import (
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
)

// dirPickerRows 返回内置目录选择器列表可见行数（渲染与命中检测共用）。
func (a *App) dirPickerRows() int {
	rows := a.height - 12
	if rows < 5 {
		rows = 5
	}
	if rows > 14 {
		rows = 14
	}
	return rows
}

// dirPickerFirstLine 返回目录列表首行在弹窗中的行号（含边框与上下内边距）。
func dirPickerFirstLine() int {
	// 边框 + 内边距 + 标题 + 空行 + 当前路径 + 空行 = 列表首行。
	return 6
}

// dirPickerRowAt 把鼠标坐标映射到目录列表行；命中返回条目下标。
func (a *App) dirPickerRowAt(x, y int) (int, bool) {
	m := a.modal
	if m == nil || m.kind != modalDirPicker {
		return 0, false
	}
	lines := a.modalBoxLines()
	if len(lines) == 0 {
		return 0, false
	}
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	rel := y - y0
	if x < x0 || x >= x0+boxW {
		return 0, false
	}
	first := dirPickerFirstLine()
	rows := a.dirPickerRows()
	if rel < first || rel >= first+rows {
		return 0, false
	}
	idx := m.listOff + rel - first
	if idx < 0 || idx >= 2+len(m.dirs) {
		return 0, false
	}
	return idx, true
}

// dirPickerActivate 执行当前选中目录行：使用当前目录、进入上级或进入子目录。
func (a *App) dirPickerActivate() tea.Cmd {
	m := a.modal
	if m == nil || m.kind != modalDirPicker {
		return nil
	}
	switch {
	case m.sel == 0:
		return a.chooseProjectDir(m.dir)
	case m.sel == 1:
		if parent := filepath.Dir(m.dir); parent != m.dir {
			a.loadProjectDir(parent)
		}
	case m.sel >= 2 && m.sel-2 < len(m.dirs):
		a.loadProjectDir(filepath.Join(m.dir, m.dirs[m.sel-2]))
	}
	return nil
}

// modalDirPickerHoverRow 更新内置目录选择器鼠标悬停行并刷新按钮 hover。
func (a *App) modalDirPickerHoverRow(x, y int) {
	a.modalHover = a.modalButtonAt(x, y)
	if a.modal == nil || a.modal.kind != modalDirPicker {
		return
	}
	if idx, ok := a.dirPickerRowAt(x, y); ok {
		a.modal.hover = idx
	} else {
		a.modal.hover = -1
	}
}
