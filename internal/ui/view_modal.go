package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// viewLog 渲染命令日志覆盖层。
func (a *App) viewLog() string {
	viewH := a.overlayBodyRows()
	off := a.detail.offset
	if off < 0 {
		off = 0
	}
	if off > len(a.logs) {
		off = len(a.logs)
	}
	end := off + viewH
	if end > len(a.logs) {
		end = len(a.logs)
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render(i18n.S("命令输出", "command output")))
	b.WriteByte('\n')
	for _, ln := range a.logs[off:end] {
		if strings.HasPrefix(ln, string(rune(0x1e))) {
			b.WriteString(styleAccent.Render(truncate(strings.TrimPrefix(ln, string(rune(0x1e))), a.width)))
		} else {
			b.WriteString(truncate(ln, a.width))
		}
		b.WriteByte('\n')
	}
	for i := end - off; i < viewH; i++ {
		b.WriteByte('\n')
	}
	hint := truncate(i18n.S("↑/↓ 滚动  Pgup/Pgdn 翻页  Home/End 首尾  Esc 返回", "↑/↓ scroll  Pgup/Pgdn page  Home/End first/last  Esc back"), a.width)
	b.WriteString(styleDim.Render(padRight(hint, a.width)))
	return a.withOverlayScrollbar(b.String(), len(a.logs), off, viewH)
}

// withOverlayScrollbar 为全屏浮层绘制右侧滚动条。
func (a *App) withOverlayScrollbar(s string, total, off, visible int) string {
	lines := strings.Split(s, string(rune(10)))
	start, thumb, ok := scrollThumb(off, total, visible, visible)
	if !ok {
		return s
	}
	for i := range lines {
		lines[i] = padRight(lines[i], a.width)
	}
	for i := 0; i < thumb; i++ {
		idx := 1 + start + i
		// 最后一行是“↑/↓ 滚动 Esc 返回”，不要覆盖
		if idx > 0 && idx < len(lines)-1 {
			lines[idx] = replaceCellStyled(lines[idx], a.width-1, styleAccent.Render("┃"))
		}
	}
	return strings.Join(lines, string(rune(10)))
}

// viewModalOverlay 渲染浮在主界面上的模态框。
func (a *App) viewModalOverlay(base string) string {
	box := a.modalBoxLines()
	if len(box) == 0 {
		return base
	}
	boxW := 0
	for _, l := range box {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x := (a.width - boxW) / 2
	y := (a.height - len(box)) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return overlayBox(base, box, x, y, a.width)
}

// modalOKLabel 返回当前弹窗确认按钮的文案。
func (a *App) modalOKLabel() string {
	if a.modal == nil {
		return ""
	}
	switch a.modal.kind {
	case modalInput:
		return i18n.S("[ 确认 ⏎ ]", "[ confirm ⏎ ]")
	case modalText:
		return i18n.S("[ 提交 Ctrl+S ]", "[ submit Ctrl+S ]")
	case modalWorktree, modalTag:
		return i18n.S("[ 创建 Ctrl+S ]", "[ create Ctrl+S ]")
	case modalDirPicker:
		return i18n.S("[ 使用当前目录 s ]", "[ use this directory s ]")
	case modalRemoteDir:
		return i18n.S("[ 选择当前目录 s ]", "[ use this directory s ]")
	default:
		return i18n.S("[ 确认 y ]", "[ confirm y ]")
	}
}

// modalButtonLine 渲染确认/取消按钮行；hover 时叠加统一的行悬停背景色。
func (a *App) modalButtonLine(okLabel string) string {
	noLabel := i18n.S("[ 取消 Esc ]", "[ cancel Esc ]")
	okStyle := styleAccent
	if a.modal != nil && a.modal.danger {
		okStyle = styleBad
	}
	if a.modalHover == 1 {
		okStyle = okStyle.Background(colorRowBg)
	}
	noStyle := styleDim
	if a.modalHover == 2 {
		noStyle = noStyle.Background(colorRowBg)
	}
	return okStyle.Render(okLabel) + "   " + noStyle.Render(noLabel)
}

// modalBoxLines 构造模态框的边框与内容行。
func (a *App) modalBoxLines() []string {
	m := a.modal
	w := a.width - 8
	limit := 64
	if m.kind == modalWorktree {
		// worktree 路径通常较长，弹窗按终端宽度展开，避免只能看到一部分路径。
		limit = 120
	}
	if w > limit {
		w = limit
	}
	if m.kind == modalCommand {
		// 命令面板在窄终端下不超出屏幕，允许比其它弹窗更窄。
		if w > a.width-2 {
			w = a.width - 2
		}
		if w < 12 {
			w = 12
		}
	} else if w < 24 {
		w = 24
	}
	var body strings.Builder
	title := m.title
	if m.kind == modalWorktree || m.kind == modalTag {
		title += i18n.S("（Tab 切换）", " (Tab switch)")
	}
	if m.kind == modalRemoteDir && m.isWindows && m.dir != "" {
		// Windows 远端不再单独占一行显示路径，避免看起来像一个可选项。
		title = truncate(i18n.S("选择远程目录 ", "choose remote directory ")+m.dir, w-4)
	}
	body.WriteString(styleTitle.Render(title))
	body.WriteString("\n\n")
	switch m.kind {
	case modalConfirm:
		if m.body != "" {
			body.WriteString(wrapText(m.body, w-4))
			body.WriteString("\n")
		}
		if m.command != "" {
			body.WriteString(styleDim.Render(truncate(m.command, w-4)))
			body.WriteString("\n")
		}
		if m.danger {
			if m.undoable {
				body.WriteString(styleGood.Render(i18n.S("可用 U 撤销", "press U to undo")))
			} else {
				body.WriteString(styleBad.Render(i18n.S("此操作不可撤销", "this cannot be undone")))
			}
			body.WriteString("\n")
		}
		body.WriteString("\n")
		body.WriteString(a.modalButtonLine(a.modalOKLabel()))
	case modalDirPicker:
		body.WriteString(styleAccent.Render(truncate(m.dir, w-4)))
		body.WriteString(string(rune(10)) + string(rune(10)))
		entries := []string{i18n.S("✓ 使用当前目录", "✓ use this directory"), ".."}
		for _, d := range m.dirs {
			entries = append(entries, d+"/")
		}
		rows := a.dirPickerRows()
		if m.sel < m.listOff {
			m.listOff = m.sel
		}
		if m.sel >= m.listOff+rows {
			m.listOff = m.sel - rows + 1
		}
		if m.listOff < 0 {
			m.listOff = 0
		}
		end := m.listOff + rows
		if end > len(entries) {
			end = len(entries)
		}
		for i := m.listOff; i < end; i++ {
			marker := "  "
			style := lipgloss.NewStyle().Foreground(colorFg)
			if i == m.sel {
				marker = "› "
				style = styleSel
			} else if i == m.hover {
				style = styleRowHover
			}
			text := truncate(marker+entries[i], w-4)
			if i == m.sel || i == m.hover {
				text = padRight(text, w-4)
			}
			body.WriteString(style.Render(text))
			body.WriteString(string(rune(10)))
		}
		if m.err != "" {
			body.WriteString(styleBad.Render(truncate(m.err, w-4)))
			body.WriteString(string(rune(10)))
		}
		body.WriteString(string(rune(10)) + a.modalButtonLine(a.modalOKLabel()))
		body.WriteString(string(rune(10)) + styleDim.Render(i18n.S("↑↓ 选择  ⏎ 进入  ← 上级", "↑↓ select  ⏎ Enter  ← up")))
	case modalRemoteDir:
		if !m.isWindows {
			body.WriteString(styleAccent.Render(truncate(m.dir, w-4)))
			body.WriteString(string(rune(10)))
		}
		if m.isWindows {
			// 盘符标签页，可点击或 Tab 切换。
			cur := ""
			if len(m.dir) > 0 {
				cur = strings.ToUpper(m.dir[:1]) + ":"
			}
			labels := make([]string, 0, len(m.drives))
			for i, d := range m.drives {
				style := lipgloss.NewStyle().Foreground(colorFg)
				switch {
				case d == cur:
					style = styleSel
				case i == m.hoverDrive:
					style = styleRowHover
				}
				labels = append(labels, style.Render(d))
			}
			body.WriteString(truncate(strings.Join(labels, "  "), w-4))
			body.WriteString(string(rune(10)))
		}
		body.WriteString(string(rune(10)))
		if m.remoteLoad {
			body.WriteString(styleDim.Render(i18n.S("加载中…", "loading…")))
		} else {
			entries := []string{i18n.S("✓ 选择当前目录", "✓ use this directory"), ".."}
			for _, d := range m.dirs {
				entries = append(entries, d+"/")
			}
			rows := a.remoteDirRows()
			entriesN := len(entries)
			if m.sel >= entriesN {
				m.sel = entriesN - 1
			}
			if m.sel < 0 {
				m.sel = 0
			}
			if m.sel < m.listOff {
				m.listOff = m.sel
			}
			if m.sel >= m.listOff+rows {
				m.listOff = m.sel - rows + 1
			}
			if m.listOff < 0 {
				m.listOff = 0
			}
			end := m.listOff + rows
			if end > entriesN {
				end = entriesN
			}
			for i := m.listOff; i < end; i++ {
				marker := "  "
				style := lipgloss.NewStyle().Foreground(colorFg)
				if i == m.sel {
					marker = "› "
					style = styleSel
				} else if i == m.hover {
					style = styleRowHover
				}
				text := truncate(marker+entries[i], w-4)
				if i == m.sel || i == m.hover {
					text = padRight(text, w-4)
				}
				body.WriteString(style.Render(text))
				body.WriteString(string(rune(10)))
			}
		}
		if m.err != "" {
			body.WriteString(styleBad.Render(truncate(m.err, w-4)))
			body.WriteString(string(rune(10)))
		}
		body.WriteString(string(rune(10)) + a.modalButtonLine(a.modalOKLabel()))
		hint := i18n.S("↑↓ 选择  ⏎ 进入  ← 上级  s 选择当前目录", "↑↓ select  ⏎ Enter  ← up  s use this directory")
		if m.isWindows {
			hint = i18n.S("↑↓ 选择  ⏎ 进入  ← 上级  Tab 切换盘符  s 选择当前目录", "↑↓ select  ⏎ Enter  ← up  Tab drives  s use this directory")
		}
		body.WriteString(string(rune(10)) + styleDim.Render(truncate(hint, w-4)))
	case modalChoice:
		for i, c := range m.choices {
			marker := "  "
			style := lipgloss.NewStyle().Foreground(colorFg)
			if i == m.sel {
				marker = "› "
				style = styleSel
			} else if i == m.hover {
				style = styleRowHover
			}
			line := fmt.Sprintf("%s%d. %s", marker, i+1, choiceLabel(c))
			if c.desc != "" {
				line += "  " + c.desc
			}
			text := truncate(line, w-4)
			if i == m.sel || i == m.hover {
				text = padRight(text, w-4)
			}
			body.WriteString(style.Render(text))
			body.WriteString("\n")
		}
		body.WriteString("\n" + styleDim.Render(i18n.S("↑↓ 选择  ⏎ 确认  Esc 取消", "↑↓ select  ⏎ confirm  Esc cancel")))
	case modalInput:
		if m.body != "" {
			body.WriteString(styleBad.Render(truncate(m.body, w-4)))
			body.WriteString("\n\n")
		}
		body.WriteString(m.input.View())
		body.WriteString("\n\n" + a.modalButtonLine(a.modalOKLabel()))
	case modalWorktree, modalTag:
		iw := w - 6
		if iw < 12 {
			iw = 12
		}
		m.input.Width = iw
		m.input2.Width = iw
		body.WriteString(m.input.View())
		body.WriteString("\n")
		body.WriteString(m.input2.View())
		body.WriteString("\n\n" + a.modalButtonLine(a.modalOKLabel()))
	case modalText:
		m.text.SetWidth(w - 4)
		m.text.SetHeight(a.textAreaRows())
		body.WriteString(m.text.View())
		body.WriteString("\n" + a.modalButtonLine(a.modalOKLabel()))
	case modalCommand:
		iw := w - 6
		if iw < 10 {
			iw = 10
		}
		m.input.Width = iw
		body.WriteString(m.input.View())
		body.WriteString("\n\n")
		cmds := a.filteredPalette()
		rows := paletteVisibleRows(a.height)
		if m.sel >= len(cmds) {
			m.sel = len(cmds) - 1
		}
		if m.sel < 0 {
			m.sel = 0
		}
		if m.sel < m.listOff {
			m.listOff = m.sel
		}
		if m.sel >= m.listOff+rows {
			m.listOff = m.sel - rows + 1
		}
		if m.listOff < 0 {
			m.listOff = 0
		}
		if len(cmds) == 0 {
			body.WriteString(styleDim.Render(i18n.S("没有匹配的命令（可试英文或拼音）", "no matching command (try English or pinyin)")))
			body.WriteString("\n")
		}
		for i := m.listOff; i < m.listOff+rows && i < len(cmds); i++ {
			marker := "  "
			style := lipgloss.NewStyle().Foreground(colorFg)
			if i == m.sel {
				marker = "› "
				style = styleSel
			} else if i == m.hover {
				style = styleRowHover
			} else if cmds[i].isDanger() {
				style = styleBad
			} else if cmds[i].disabled(a) {
				style = styleDim
			}
			line := marker + cmds[i].label
			if cmds[i].keys != "" {
				line += "  " + cmds[i].keys
			}
			text := truncate(line, w-4)
			if i == m.sel || i == m.hover {
				text = padRight(text, w-4)
			}
			body.WriteString(style.Render(text))
			body.WriteString("\n")
		}
		if a.height >= 11 {
			body.WriteString("\n" + styleDim.Render(truncate(i18n.S("输入过滤 · ↑↓ 选择 · ⏎ 执行 · Esc 关闭", "type to filter · ↑↓ select · ⏎ run · Esc close"), w-4)))
		}
	}
	box := styleBox
	if m.danger {
		box = styleBoxBad
	}
	rendered := box.Width(w).Render(body.String())
	lines := strings.Split(rendered, string(rune(10)))
	if m.kind == modalText {
		if off, total, visible := textAreaScrollState(&m.text); total > visible {
			boxW := 0
			for _, l := range lines {
				if lw := strWidth(l); lw > boxW {
					boxW = lw
				}
			}
			if start, thumb, ok := scrollThumb(off, total, visible, visible); ok {
				for i := 0; i < thumb; i++ {
					idx := 4 + start + i
					if idx > 0 && idx < len(lines)-1 {
						lines[idx] = replaceCellStyled(lines[idx], boxW-2, styleAccent.Render("┃"))
					}
				}
			}
		}
	}
	if m.kind == modalCommand {
		cmds := a.filteredPalette()
		rows := paletteVisibleRows(a.height)
		if len(cmds) > rows {
			boxW := 0
			for _, l := range lines {
				if lw := strWidth(l); lw > boxW {
					boxW = lw
				}
			}
			if start, thumb, ok := scrollThumb(m.listOff, len(cmds), rows, rows); ok {
				for i := 0; i < thumb; i++ {
					idx := 6 + start + i
					if idx > 0 && idx < len(lines)-1 {
						lines[idx] = replaceCellStyled(lines[idx], boxW-2, styleAccent.Render("┃"))
					}
				}
			}
		}
	}
	return lines
}
