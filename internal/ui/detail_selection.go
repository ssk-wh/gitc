package ui

import (
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/displaywidth"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// detailSelectableLines 返回可选择的详情行；加载中/出错/空文档不可选。
func (a *App) detailSelectableLines() []string {
	if a.detail.loading || a.detail.err != "" || len(a.detail.lines) == 0 {
		return nil
	}
	return a.detail.lines
}

// detailVisibleLine 返回详情行在终端宽度内实际渲染/可见的纯文本。
func detailVisibleLine(line string, width int) string {
	return truncate(ansi.Strip(line), width)
}

// detailCellBounds 返回显示列 col 所在字符的 [start,end) 列范围；超出末尾时返回最后一个字符。
func detailCellBounds(display string, col int) (int, int, bool) {
	if col < 0 {
		col = 0
	}
	x := 0
	lastS, lastE := -1, -1
	for _, r := range display {
		rw := displaywidth.Rune(r)
		if rw <= 0 {
			continue
		}
		if col < x+rw {
			return x, x + rw, true
		}
		lastS, lastE = x, x+rw
		x += rw
	}
	if lastS >= 0 {
		return lastS, lastE, true
	}
	return 0, 0, false
}

// detailCellStart 返回列 col 所在字符的起始显示列（宽字符吸附到整字）。
func detailCellStart(display string, col int) int {
	s, _, ok := detailCellBounds(display, col)
	if !ok {
		return 0
	}
	return s
}

// detailLastCellStart 返回行内最后一个字符的起始显示列。
func detailLastCellStart(display string) int {
	s, _, ok := detailCellBounds(display, 1<<30)
	if !ok {
		return 0
	}
	return s
}

// clampDetailPoint 将文本位置夹取到有效行列并吸附到字符边界。
func (a *App) clampDetailPoint(p textPoint) textPoint {
	lines := a.detail.lines
	if len(lines) == 0 {
		return textPoint{}
	}
	if p.line < 0 {
		p.line = 0
	}
	if p.line >= len(lines) {
		p.line = len(lines) - 1
	}
	display := detailVisibleLine(lines[p.line], a.width)
	p.col = detailCellStart(display, p.col)
	return p
}

// detailPointAt 将屏幕坐标映射为详情内容点；不在内容区返回 false。
func (a *App) detailPointAt(x, y int) (textPoint, bool) {
	lines := a.detailSelectableLines()
	if len(lines) == 0 {
		return textPoint{}, false
	}
	viewH := a.overlayBodyRows()
	if y < 1 || y > viewH || x < 0 || x >= a.width {
		return textPoint{}, false
	}
	idx := a.detail.offset + (y - 1)
	if idx < 0 || idx >= len(lines) {
		return textPoint{}, false
	}
	return a.clampDetailPoint(textPoint{line: idx, col: x}), true
}

// detailDragPoint 映射拖动中的坐标；拖出内容区上下边缘时自动滚动一行。
func (a *App) detailDragPoint(x, y int) textPoint {
	lines := a.detailSelectableLines()
	if len(lines) == 0 {
		return textPoint{}
	}
	viewH := a.overlayBodyRows()
	if y < 1 {
		a.detail.offset--
		a.clampOverlayScroll()
		y = 1
	} else if y > viewH {
		a.detail.offset++
		a.clampOverlayScroll()
		y = viewH
	}
	if x < 0 {
		x = 0
	}
	if x >= a.width {
		x = a.width - 1
	}
	idx := a.detail.offset + (y - 1)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(lines) {
		idx = len(lines) - 1
	}
	return a.clampDetailPoint(textPoint{line: idx, col: x})
}

// detailMousePress 在详情内容区开始鼠标选择；点在内容区外清除选区。
func (a *App) detailMousePress(x, y int) {
	a.detail.sel = textSelection{}
	pt, ok := a.detailPointAt(x, y)
	if !ok {
		return
	}
	a.detail.sel = textSelection{active: true, dragging: true, anchor: pt, cursor: pt}
}

// detailCell 是详情行内一个可见字符及其显示列范围。
type detailCell struct {
	r     rune
	start int
	end   int
}

// detailCells 将可见行拆成按显示列定位的字符单元。
func detailCells(display string) []detailCell {
	var cells []detailCell
	x := 0
	for _, r := range display {
		rw := displaywidth.Rune(r)
		if rw <= 0 {
			continue
		}
		cells = append(cells, detailCell{r: r, start: x, end: x + rw})
		x += rw
	}
	return cells
}

func isDetailWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// detailSelectWordAtPoint 按双击位置选中独立单词或语句片段。
// 连续单词字符（含中文）选整段；标点/符号选连续非空白片段；空白处回落整行。
func (a *App) detailSelectWordAtPoint(pt textPoint) bool {
	lines := a.detailSelectableLines()
	if len(lines) == 0 || pt.line < 0 || pt.line >= len(lines) {
		return false
	}
	display := detailVisibleLine(lines[pt.line], a.width)
	cells := detailCells(display)
	if len(cells) == 0 {
		return false
	}
	idx := -1
	for i, c := range cells {
		if pt.col >= c.start && pt.col < c.end {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	s, e := idx, idx
	r := cells[idx].r
	switch {
	case isDetailWordRune(r):
		for s > 0 && isDetailWordRune(cells[s-1].r) {
			s--
		}
		for e+1 < len(cells) && isDetailWordRune(cells[e+1].r) {
			e++
		}
	case unicode.IsSpace(r):
		s, e = 0, len(cells)-1
	default:
		for s > 0 && !unicode.IsSpace(cells[s-1].r) {
			s--
		}
		for e+1 < len(cells) && !unicode.IsSpace(cells[e+1].r) {
			e++
		}
	}
	anchor := a.clampDetailPoint(textPoint{line: pt.line, col: cells[s].start})
	cursor := a.clampDetailPoint(textPoint{line: pt.line, col: cells[e].start})
	a.detail.sel = textSelection{active: true, moved: true, keyboard: true, anchor: anchor, cursor: cursor}
	return true
}

// detailMouseDrag 更新拖动选区终点。
func (a *App) detailMouseDrag(x, y int) {
	sel := &a.detail.sel
	if !sel.active || !sel.dragging {
		return
	}
	pt := a.detailDragPoint(x, y)
	if pt != sel.cursor || pt != sel.anchor {
		sel.moved = true
	}
	sel.cursor = pt
}

// detailMouseRelease 结束拖动；有选区时自动复制。
// 某些终端只在 release 事件上报最终坐标，这里补用内容区内的释放位置更新终点；
// 未拖动的快速二次点击按双击处理，选中所在单词/语句并立即复制。
func (a *App) detailMouseRelease(x, y int) tea.Cmd {
	sel := &a.detail.sel
	if !sel.dragging {
		return nil
	}
	sel.dragging = false
	pt, ok := a.detailPointAt(x, y)
	if ok && pt != sel.cursor {
		sel.cursor = pt
		sel.moved = true
	}
	if !sel.moved {
		key := "overlay:detail-text:" + strconv.Itoa(sel.cursor.line)
		if ok && a.isDoubleClick(key) {
			if a.detailSelectWordAtPoint(pt) {
				a.lastClickKey = ""
				return a.detailCopySelectionKeepMode()
			}
		}
		*sel = textSelection{}
		return nil
	}
	a.lastClickKey = ""
	return a.detailCopySelection()
}

// detailSelectionPoints 返回按文档顺序规范化后的选区起止点（单元格）。
func (a *App) detailSelectionPoints() (textPoint, textPoint, bool) {
	if !a.detail.sel.hasSelection() || len(a.detail.lines) == 0 {
		return textPoint{}, textPoint{}, false
	}
	p1 := a.clampDetailPoint(a.detail.sel.anchor)
	p2 := a.clampDetailPoint(a.detail.sel.cursor)
	if p2.line < p1.line || (p2.line == p1.line && p2.col < p1.col) {
		p1, p2 = p2, p1
	}
	return p1, p2, true
}

// detailSelectionText 返回当前选区对应的纯文本（保留换行与缩进，去掉 ANSI）。
func (a *App) detailSelectionText() string {
	start, end, ok := a.detailSelectionPoints()
	if !ok {
		return ""
	}
	lines := a.detail.lines
	if end.line >= len(lines) {
		end.line = len(lines) - 1
	}
	var parts []string
	for line := start.line; line <= end.line; line++ {
		display := detailVisibleLine(lines[line], a.width)
		if strWidth(display) <= 0 {
			parts = append(parts, "")
			continue
		}
		sCol, eCol := 0, strWidth(display)
		if line == start.line {
			if s, _, ok := detailCellBounds(display, start.col); ok {
				sCol = s
			}
		}
		if line == end.line {
			if _, e, ok := detailCellBounds(display, end.col); ok {
				eCol = e
			}
		}
		if eCol <= sCol {
			parts = append(parts, "")
			continue
		}
		parts = append(parts, ansi.Cut(display, sCol, eCol))
	}
	return strings.Join(parts, "\n")
}

// detailHighlightRange 返回某行需要高亮的显示列范围 [start,end)。
func (a *App) detailHighlightRange(line int, display string) (int, int, bool) {
	start, end, ok := a.detailSelectionPoints()
	if !ok || line < start.line || line > end.line {
		return 0, 0, false
	}
	w := strWidth(display)
	if w <= 0 {
		return 0, 0, false
	}
	sCol, eCol := 0, w
	if line == start.line {
		if s, _, ok := detailCellBounds(display, start.col); ok {
			sCol = s
		}
	}
	if line == end.line {
		if _, e, ok := detailCellBounds(display, end.col); ok {
			eCol = e
		}
	}
	if eCol <= sCol {
		return 0, 0, false
	}
	return sCol, eCol, true
}

// detailCopySelection 复制当前选区；键盘选择模式复制后保留选区并退出选择模式。
func (a *App) detailCopySelection() tea.Cmd {
	return a.detailCopySelectionMode(false)
}

// detailCopySelectionKeepMode 复制当前选区但保留选择模式（双击自动复制后继续扩展）。
func (a *App) detailCopySelectionKeepMode() tea.Cmd {
	return a.detailCopySelectionMode(true)
}

func (a *App) detailCopySelectionMode(keepMode bool) tea.Cmd {
	if !a.detail.sel.hasSelection() {
		return nil
	}
	text := a.detailSelectionText()
	if text == "" {
		return nil
	}
	if !keepMode && a.detail.sel.keyboard {
		a.detail.sel.keyboard = false
		a.detail.sel.moved = true
	}
	return a.copyToClipboard(text)
}

// detailBeginKeyboardSelect 普通状态按 v 进入键盘选择；选择模式再按 v 取消。
func (a *App) detailBeginKeyboardSelect() {
	if a.detail.sel.keyboard {
		a.detail.sel = textSelection{}
		return
	}
	lines := a.detailSelectableLines()
	if len(lines) == 0 {
		return
	}
	line := a.detail.offset + a.overlayBodyRows()/2
	if line < 0 {
		line = 0
	}
	if line >= len(lines) {
		line = len(lines) - 1
	}
	pt := a.clampDetailPoint(textPoint{line: line, col: 0})
	a.detail.sel = textSelection{active: true, keyboard: true, anchor: pt, cursor: pt}
}

// detailEnsureSelectionVisible 保证键盘选区光标位于可视区域内。
func (a *App) detailEnsureSelectionVisible() {
	lines := a.detail.lines
	if len(lines) == 0 {
		return
	}
	viewH := a.overlayBodyRows()
	line := a.detail.sel.cursor.line
	if line < a.detail.offset {
		a.detail.offset = line
	}
	if line >= a.detail.offset+viewH {
		a.detail.offset = line - viewH + 1
	}
	a.clampOverlayScroll()
}

// detailActivateCharSelection 把已有选区切换为字符级选择模式；无选区返回 false。
func (a *App) detailActivateCharSelection() bool {
	if !a.detail.sel.hasSelection() || len(a.detail.lines) == 0 {
		return false
	}
	a.detail.sel.keyboard = true
	a.detail.sel.active = true
	a.detail.sel.moved = true
	return true
}

// detailCtrlHorizontal 在已有选区上按 Ctrl+←/→ 横向逐字扩展或收缩选区。
func (a *App) detailCtrlHorizontal(step int) {
	if !a.detailActivateCharSelection() {
		return
	}
	a.detailMoveSelChar(step, true)
}

// detailMoveSelChar 字符级选择模式下横向移动光标一个字符；跨行时在行尾/行首换行。
func (a *App) detailMoveSelChar(step int, extend bool) {
	lines := a.detailSelectableLines()
	if len(lines) == 0 || !a.detail.sel.keyboard {
		return
	}
	sel := &a.detail.sel
	cur := a.clampDetailPoint(sel.cursor)
	display := detailVisibleLine(lines[cur.line], a.width)
	cells := detailCells(display)
	idx := -1
	for i, c := range cells {
		if c.start == cur.col {
			idx = i
			break
		}
	}
	if step > 0 {
		if idx >= 0 && idx+1 < len(cells) {
			cur.col = cells[idx+1].start
		} else if cur.line+1 < len(lines) {
			cur = a.clampDetailPoint(textPoint{line: cur.line + 1, col: 0})
		} else if len(cells) > 0 {
			cur.col = cells[len(cells)-1].start
		}
	} else if step < 0 {
		if idx > 0 {
			cur.col = cells[idx-1].start
		} else if cur.line > 0 {
			prevLine := cur.line - 1
			prevDisplay := detailVisibleLine(lines[prevLine], a.width)
			prevCells := detailCells(prevDisplay)
			col := 0
			if len(prevCells) > 0 {
				col = prevCells[len(prevCells)-1].start
			}
			cur = textPoint{line: prevLine, col: col}
		} else {
			cur.col = 0
		}
	}
	pt := a.clampDetailPoint(cur)
	sel.cursor = pt
	if !extend {
		sel.anchor = pt
	}
	a.detailEnsureSelectionVisible()
}

// detailMoveSelLineChar 字符级选择模式下按行移动光标（尽量保持原显示列）。
func (a *App) detailMoveSelLineChar(delta int, extend bool) {
	lines := a.detailSelectableLines()
	if len(lines) == 0 || !a.detail.sel.keyboard || delta == 0 {
		return
	}
	sel := &a.detail.sel
	cur := a.clampDetailPoint(sel.cursor)
	line := cur.line + delta
	if line < 0 {
		line = 0
	}
	if line >= len(lines) {
		line = len(lines) - 1
	}
	display := detailVisibleLine(lines[line], a.width)
	pt := a.clampDetailPoint(textPoint{line: line, col: detailCellStart(display, cur.col)})
	sel.cursor = pt
	if !extend {
		sel.anchor = pt
	}
	a.detailEnsureSelectionVisible()
}

// detailMoveSelLineEdgeChar 字符级选择模式下 Home/End：移动到当前行首/行尾字符。
func (a *App) detailMoveSelLineEdgeChar(end, extend bool) {
	lines := a.detailSelectableLines()
	if len(lines) == 0 || !a.detail.sel.keyboard {
		return
	}
	sel := &a.detail.sel
	cur := a.clampDetailPoint(sel.cursor)
	display := detailVisibleLine(lines[cur.line], a.width)
	col := 0
	if end {
		col = detailLastCellStart(display)
	}
	pt := a.clampDetailPoint(textPoint{line: cur.line, col: col})
	sel.cursor = pt
	if !extend {
		sel.anchor = pt
	}
	a.detailEnsureSelectionVisible()
}

// detailMoveSelToDocEdgeChar 字符级选择模式下 g/G：跳转到文档首/尾字符。
func (a *App) detailMoveSelToDocEdgeChar(last, extend bool) {
	lines := a.detailSelectableLines()
	if len(lines) == 0 || !a.detail.sel.keyboard {
		return
	}
	sel := &a.detail.sel
	line := 0
	col := 0
	if last {
		line = len(lines) - 1
		display := detailVisibleLine(lines[line], a.width)
		col = detailLastCellStart(display)
	}
	pt := a.clampDetailPoint(textPoint{line: line, col: col})
	sel.cursor = pt
	if !extend {
		sel.anchor = pt
	}
	a.detailEnsureSelectionVisible()
}

// diffLineStyleFor 返回详情行前缀对应的着色样式。
func diffLineStyleFor(plain string) lipgloss.Style {
	switch {
	case strings.HasPrefix(plain, "+") && !strings.HasPrefix(plain, "+++"):
		return styleGood
	case strings.HasPrefix(plain, "-") && !strings.HasPrefix(plain, "---"):
		return styleBad
	case strings.HasPrefix(plain, "@@"):
		return styleCyan
	case strings.HasPrefix(plain, "commit "), strings.HasPrefix(plain, "diff --git"), strings.HasPrefix(plain, "index "), strings.HasPrefix(plain, "+++"), strings.HasPrefix(plain, "---"):
		return styleBold
	}
	return lipgloss.NewStyle()
}

// renderDetailLine 渲染详情行；存在选区时仅对选中字符叠加选区背景，保持其余 diff 着色。
func (a *App) renderDetailLine(globalLine int, raw string, width int) string {
	if a.detail.sel.hasSelection() && len(a.detail.lines) > 0 {
		display := detailVisibleLine(raw, width)
		if s, e, ok := a.detailHighlightRange(globalLine, display); ok {
			base := diffLineStyleFor(display)
			w := strWidth(display)
			return base.Render(ansi.Cut(display, 0, s)) +
				styleTextSel.Render(ansi.Cut(display, s, e)) +
				base.Render(ansi.Cut(display, e, w))
		}
	}
	return colorizeDiffLine(raw, width)
}

// detailHintText 返回详情页随选择状态变化的底部提示。
func (a *App) detailHintText() string {
	sel := a.detail.sel
	switch {
	case sel.keyboard:
		return i18n.S("选择中：↑/↓ 换行  Shift+方向键/Ctrl+←→ 扩展  Ctrl+C 复制  Esc 取消", "selecting: ↑/↓ line  Shift+arrows/Ctrl+←→ extend  Ctrl+C copy  Esc cancel")
	case sel.dragging && sel.moved:
		return i18n.S("选择中：松开鼠标复制  Esc 取消", "selecting: release mouse to copy  Esc cancel")
	case sel.hasSelection():
		return i18n.S("已选内容：Ctrl+C 复制  ↑/↓ 滚动", "selected: Ctrl+C copy  ↑/↓ scroll")
	default:
		return i18n.S("↑/↓ 滚动  Pgup/Pgdn 翻页  Home/End 首尾  拖动或 v 选择  Esc 返回", "↑/↓ scroll  Pgup/Pgdn page  Home/End first/last  drag or v to select  Esc back")
	}
}
