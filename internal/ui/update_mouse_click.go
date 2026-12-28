package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// choiceVisibleRows 返回选择菜单在终端内可显示的行数（渲染与 PageUp/PageDown 共用）。
func (a *App) choiceVisibleRows() int {
	rows := a.height - 4
	if rows < 1 {
		rows = 1
	}
	return rows
}

// choiceMenuBox 手工绘制等宽浮动菜单（保证边框对齐）。
func (a *App) choiceMenuBox() ([]string, int, int) {
	m := a.modal
	if m == nil {
		return nil, 0, 0
	}
	w := 52
	if a.width-6 < w {
		w = a.width - 6
	}
	if w < 30 {
		w = 30
	}
	rows := a.choiceVisibleRows()
	n := len(m.choices)
	start := 0
	if n > rows {
		start = m.sel - rows/2
		if start < 0 {
			start = 0
		}
		if start+rows > n {
			start = n - rows
		}
	}
	a.modalChoiceStart = start
	end := start + rows
	if end > n {
		end = n
	}
	// 标题与分页信息共用可用宽度：先给分页留位置再截断标题，避免撑宽边框。
	title := m.title
	if n > rows {
		page := fmt.Sprintf(" (%d-%d/%d)", start+1, end, n)
		title = truncate(title, w-4-strWidth(page)) + page
	} else {
		title = truncate(title, w-4)
	}
	// 菜单边框使用当前激活区域的边框色；源区域同时让出激活色。
	borderStyle := activeBorderStyle()
	rowStyle := lipgloss.NewStyle().Foreground(colorFg)
	// 标题右侧用横线填充（而非空格），与区域边框的 ─── 样式一致。
	fillTitle := w - 4 - strWidth(title)
	if fillTitle < 0 {
		fillTitle = 0
	}
	top := "╭─ " + title + " " + strings.Repeat("─", fillTitle) + "─╮"
	lines := []string{borderStyle.Render(top)}
	for i := start; i < end; i++ {
		c := m.choices[i]
		marker := "  "
		if i == m.sel {
			marker = "› "
		}
		label := fmt.Sprintf("%s%d. %s", marker, i+1, choiceLabel(c))
		if c.desc != "" && w >= 56 {
			label += "  " + c.desc
		}
		inner := " " + padRight(truncate(label, w-2), w-1)
		if i == m.sel {
			inner = styleSel.Render(inner)
		} else if i == m.hover {
			inner = styleRowHover.Render(inner)
		} else {
			inner = rowStyle.Render(inner)
		}
		row := borderStyle.Render("│") + inner + borderStyle.Render("│")
		lines = append(lines, row)
	}
	// 条目超过可视区时在右边框绘制滚动条
	if start2, thumb, ok := scrollThumb(start, n, rows, rows); ok {
		for i := 0; i < thumb; i++ {
			idx := 1 + start2 + i
			if idx > 0 && idx < len(lines) {
				lines[idx] = replaceCellStyled(lines[idx], w+1, styleAccent.Render("┃"))
			}
		}
	}
	lines = append(lines, borderStyle.Render("╰"+strings.Repeat("─", w)+"╯"))
	boxW := w + 2
	x := a.modalAnchorX
	y := a.modalAnchorY + 1
	if x+boxW > a.width {
		x = a.width - boxW
	}
	if x < 0 {
		x = 0
	}
	if y+len(lines) > a.height-1 {
		y = a.height - len(lines) - 1
	}
	if y < 1 {
		y = 1
	}
	return lines, x, y
}

// choiceIndexAt 返回坐标对应的菜单项下标。
func (a *App) choiceIndexAt(x, y int) (int, bool) {
	lines, bx, by := a.choiceMenuBox()
	if len(lines) == 0 || y < by || y >= by+len(lines) {
		return 0, false
	}
	boxW := 0
	for _, l := range lines {
		if lw := strWidth(l); lw > boxW {
			boxW = lw
		}
	}
	if x < bx || x >= bx+boxW {
		return 0, false
	}
	// 菜单首行是边框，条目从 by+1 开始。
	idx := y - by - 1 + a.modalChoiceStart
	if idx < 0 || idx >= len(a.modal.choices) {
		return 0, false
	}
	return idx, true
}

// modalButtonAt 返回坐标命中的弹窗按钮：1 确认，2 取消，0 未命中。
func (a *App) modalButtonAt(x, y int) int {
	if a.modal == nil || a.modal.kind == modalChoice {
		return 0
	}
	okLabel := a.modalOKLabel()
	if okLabel == "" {
		return 0
	}
	lines := a.modalBoxLines()
	if len(lines) == 0 {
		return 0
	}
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	rel := y - y0
	if rel < 1 || rel >= len(lines)-1 {
		return 0
	}
	col := x - x0
	if col < 0 || col >= boxW {
		return 0
	}
	plain := ansi.Strip(lines[rel])
	for _, b := range []struct {
		label string
		id    int
	}{
		{okLabel, 1},
		{i18n.S("[ 取消 Esc ]", "[ cancel Esc ]"), 2},
	} {
		start, ok := displayColumn(plain, b.label)
		if ok && col >= start && col < start+strWidth(b.label) {
			return b.id
		}
	}
	return 0
}

// displayColumn 返回子串在已去 ANSI 的行中的显示列。
func displayColumn(s, sub string) (int, bool) {
	i := strings.Index(s, sub)
	if i < 0 {
		return 0, false
	}
	return strWidth(s[:i]), true
}

// modalButtonClick 处理弹窗确认/取消按钮点击。
func (a *App) modalButtonClick(m tea.MouseMsg) tea.Cmd {
	id := a.modalButtonAt(m.X, m.Y)
	if id == 0 {
		return nil
	}
	modal := a.modal
	a.modal = nil
	a.modalHover = 0
	if modal == nil {
		return nil
	}
	if id == 2 {
		if modal.onCancel != nil {
			return modal.onCancel(a)
		}
		return nil
	}
	switch modal.kind {
	case modalConfirm:
		if modal.onConfirm != nil {
			return modal.onConfirm(a)
		}
	case modalInput:
		if modal.onSubmit != nil {
			return modal.onSubmit(a, modal.input.Value())
		}
	case modalText:
		if modal.onSubmit != nil {
			return modal.onSubmit(a, modal.text.Value())
		}
	case modalWorktree, modalTag:
		if modal.onSubmit2 != nil {
			return modal.onSubmit2(a, strings.TrimSpace(modal.input.Value()), strings.TrimSpace(modal.input2.Value()))
		}
	case modalDirPicker:
		return a.chooseProjectDir(modal.dir)
	case modalRemoteDir:
		// 点击“选择当前目录”也要能校验仓库：remotePick 依赖当前弹窗状态，
		// 校验期间保持目录列表可见，成功后由结果消息关闭。
		a.modal = modal
		return a.remotePick(modal.dir)
	}
	return nil
}

// modalClick 处理模态弹窗的鼠标点击。
func (a *App) modalClick(m tea.MouseMsg) tea.Cmd {
	if a.modal == nil {
		return nil
	}
	if a.modal.kind == modalRemoteDir {
		if id := a.modalButtonAt(m.X, m.Y); id != 0 {
			return a.modalButtonClick(m)
		}
		if idx, ok := a.remoteDriveTabAt(m.X, m.Y); ok {
			return a.remoteEnterDir(a.modal.drives[idx] + "/")
		}
		if idx, ok := a.remoteDirRowAt(m.X, m.Y); ok {
			a.modal.sel = idx
			return a.remoteDirActivate()
		}
		return nil
	}
	if a.modal.kind == modalDirPicker {
		if id := a.modalButtonAt(m.X, m.Y); id != 0 {
			return a.modalButtonClick(m)
		}
		if idx, ok := a.dirPickerRowAt(m.X, m.Y); ok {
			a.modal.sel = idx
			return a.dirPickerActivate()
		}
		return nil
	}
	if a.modal.kind != modalChoice {
		return a.modalButtonClick(m)
	}
	idx, ok := a.choiceIndexAt(m.X, m.Y)
	if !ok {
		a.modal = nil
		return nil
	}
	a.modal.sel = idx
	action := a.modal.choices[idx].action
	a.modal = nil
	if action != nil {
		return action(a)
	}
	return nil
}
