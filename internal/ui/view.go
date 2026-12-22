package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// View 渲染界面，并强制约束为终端尺寸（避免超宽换行/超高校验错位）。
func (a *App) View() string {
	if a.width <= 0 || a.height <= 0 {
		return ""
	}
	return a.finalizeView(a.viewRaw())
}

// finalizeView 把所有行裁剪到终端宽度并补齐到终端高度。
func (a *App) finalizeView(s string) string {
	lines := strings.Split(s, string(rune(10)))
	if len(lines) > a.height {
		lines = lines[:a.height]
	}
	for i, l := range lines {
		w := strWidth(l)
		if w > a.width {
			lines[i] = ansi.Truncate(l, a.width, "")
		} else if w < a.width {
			// 短行必须补满宽度，否则终端会残留上一帧的内容
			lines[i] = padRight(l, a.width)
		}
	}
	for len(lines) < a.height {
		lines = append(lines, strings.Repeat(" ", a.width))
	}
	return strings.Join(lines, string(rune(10)))
}

// statusLine 渲染左侧顶部的仓库/分支状态行。
func (a *App) statusLine(width int) string {
	branch := sanitize.Line(a.status.Branch)
	if a.status.Detached {
		branch = i18n.S("分离 HEAD", "detached")
	}
	line := styleTitle.Render("gitc") + styleDim.Render(" · ") + styleAccent.Render(sanitize.Line(a.svc.Name())) + styleDim.Render(" · ") + styleGood.Render(branch)
	if a.status.Ahead > 0 || a.status.Behind > 0 {
		line += styleCyan.Render(fmt.Sprintf("  ↑%d ↓%d", a.status.Ahead, a.status.Behind))
	}
	return truncate(line, width)
}

// viewRaw 渲染原始界面内容。
// pageSize 是浮层整页翻页的行数。
func (a *App) pageSize() int {
	n := a.height - 2
	if n < 1 {
		n = 1
	}
	return n
}

func (a *App) viewRaw() string {
	if a.overlay == overlayHelp {
		return a.viewHelp()
	}
	if a.overlay == overlayLog {
		return a.viewLog()
	}
	if a.overlay == overlayDetail {
		return a.viewDetailOverlay()
	}
	if a.modal != nil {
		base := a.baseView()
		if a.modal.kind == modalChoice {
			return a.viewChoiceOverlay(base)
		}
		return a.viewModalOverlay(base)
	}
	return a.baseView()
}

// baseView 渲染主界面（不含模态菜单）。
func (a *App) baseView() string {
	var b strings.Builder
	body := a.viewBody()
	if a.panelLayout().split {
		div := a.hoverDiv
		if a.dragMode != 0 {
			div = a.dragMode
		}
		if div != 0 {
			body = a.dividerHighlight(body, div, a.dragMode != 0)
		}
	}
	b.WriteString(body)
	b.WriteByte('\n')
	b.WriteString(styleDim.Render(strings.Repeat("─", a.width)))
	b.WriteByte('\n')
	b.WriteString(a.viewFooter())
	return b.String()
}

// splitStyled 把一行按显示列切成左段、右段，并返回右段内容在原行中的真实起始列
// （以及右段开头仍生效的 SGR）。切点落在宽字符中间时 ansi.Cut 会把该宽字符放进右段，
// 这里改为丢弃这个不完整字符并返回它之后的列，由 overlayBox 用空格补齐占位，
// 避免右段整体偏移 1 列。
func splitStyled(s string, left, right int) (string, string, int) {
	width := ansi.StringWidth(s)
	before := ansi.Cut(s, 0, left)
	if right >= width {
		return before, "", right
	}
	startCol := right
	if ansi.StringWidth(ansi.Cut(s, 0, right)) < right {
		for c := right + 1; c <= width; c++ {
			if ansi.StringWidth(ansi.Cut(s, 0, c)) == c {
				startCol = c
				break
			}
		}
	}
	after := ansi.Cut(s, startCol, width)
	if after != "" {
		after = activeSGR(ansi.Cut(s, 0, startCol)) + after
	}
	return before, after, startCol
}

// activeSGR 返回字符串末尾仍生效的 SGR 序列。
func activeSGR(s string) string {
	active := ""
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			_, size := utf8.DecodeRuneInString(s[i:])
			if size < 1 {
				size = 1
			}
			i += size
			continue
		}
		j := i + 1
		if j < len(s) && s[j] == '[' {
			j++
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
				j++
			}
			if j < len(s) {
				j++
			}
		} else {
			j++
		}
		seq := s[i:j]
		if strings.HasSuffix(seq, "m") {
			params := strings.TrimSuffix(strings.TrimPrefix(seq, string(rune(27))+"["), "m")
			switch {
			case params == "" || params == "0":
				active = ""
			case strings.HasPrefix(params, "0;"):
				active = string(rune(27)) + "[" + strings.TrimPrefix(params, "0;") + "m"
			default:
				active += seq
			}
		}
		i = j
	}
	return active
}

// overlayBox 把一个浮层按列叠加到 base 上，保留左右内容的颜色。
func overlayBox(base string, box []string, x, y, width int) string {
	if len(box) == 0 {
		return base
	}
	lines := strings.Split(base, string(rune(10)))
	for i, bl := range box {
		yy := y + i
		if yy < 0 || yy >= len(lines) {
			continue
		}
		// 用浮层自身的显示宽度确定右侧切分点，避免边框错位。
		boxW := strWidth(bl)
		boxRight := x + boxW
		left, right, startCol := splitStyled(lines[yy], x, boxRight)
		// 宽字符跨越切分列时会被整字丢弃，用空格补齐到精确列，保证右侧内容列不错位。
		left = padRight(left, x)
		if right != "" && startCol > boxRight {
			right = strings.Repeat(" ", startCol-boxRight) + right
		}
		// 浮层前先复位底层 SGR，避免未着色的浮层内容继承所在行的颜色。
		lines[yy] = padRight(truncate(left+string(rune(27))+"[0m"+bl+string(rune(27))+"[0m"+right, width), width)
	}
	return strings.Join(lines, string(rune(10)))
}

// viewChoiceOverlay 把右键/选择菜单浮在当前界面之上。
func (a *App) viewChoiceOverlay(base string) string {
	box, x, y := a.choiceMenuBox()
	return overlayBox(base, box, x, y, a.width)
}

// dividerHighlight 绘制拖动反馈：hover 为鼠标附近短手柄，拖动中整条绿色高亮。
func (a *App) dividerHighlight(body string, div int, dragging bool) string {
	lines := strings.Split(body, string(rune(10)))
	style := styleAccent.Bold(true)
	if dragging {
		style = styleGood.Bold(true)
	}
	l := a.panelLayout()
	horiz := div == 2 || div == 4 || div == 5 || div == 7
	ch := "║"
	if horiz {
		ch = "═"
	}
	if dragging {
		// 整条高亮
		switch div {
		case 1:
			for y := 0; y < len(lines) && y < l.bodyH; y++ {
				lines[y] = replaceColumn(lines[y], l.leftW, style.Render(ch), a.width)
			}
		case 3:
			for y := l.rightTopH + 1; y < l.rightTopH+1+l.drawerH && y < len(lines); y++ {
				lines[y] = replaceColumn(lines[y], l.leftW+1+a.drawerSplit(l.rightW), style.Render(ch), a.width)
			}
		case 7:
			lines = replaceRowSegment(lines, l.projH, 0, l.leftW, style.Render(strings.Repeat(ch, l.leftW)), a.width)
		case 4:
			lines = replaceRowSegment(lines, l.projH+1+l.leftTopH, 0, l.leftW, style.Render(strings.Repeat(ch, l.leftW)), a.width)
		case 2:
			lines = replaceRowSegment(lines, l.rightTopH, l.leftW+1, l.rightW, style.Render(strings.Repeat(ch, l.rightW)), a.width)
		case 5:
			lines = replaceRowSegment(lines, l.rightTopH+1+l.drawerH, l.leftW+1, l.rightW, style.Render(strings.Repeat(ch, l.rightW)), a.width)
		}
		return strings.Join(lines, string(rune(10)))
	}
	// hover：鼠标附近一小段手柄
	const handle = 6
	if horiz {
		y := a.hoverY
		x0, w := 0, l.leftW
		if div == 2 || div == 5 {
			x0, w = l.leftW+1, l.rightW
		}
		sx := a.hoverX - handle/2
		if sx < x0+1 {
			sx = x0 + 1
		}
		if sx+handle > x0+w-1 {
			sx = x0 + w - 1 - handle
		}
		lines = replaceRowSegment(lines, y, sx, handle, style.Render(strings.Repeat(ch, handle)), a.width)
	} else {
		x := l.leftW
		if div == 3 {
			x = l.leftW + 1 + a.drawerSplit(l.rightW)
		}
		sr := a.hoverY - handle/2
		if sr < 1 {
			sr = 1
		}
		for y := sr; y < sr+handle && y < len(lines) && y < l.bodyH-1; y++ {
			lines[y] = replaceColumn(lines[y], x, style.Render(ch), a.width)
		}
	}
	return strings.Join(lines, string(rune(10)))
}

// replaceColumn 用纯文本层替换某一显示列。
func replaceColumn(line string, col int, seg string, width int) string {
	plain := ansi.Strip(line)
	left := ansi.Truncate(plain, col, "")
	left += strings.Repeat(" ", maxInt(0, col-strWidth(left)))
	tail, _ := stripColumnPrefix(plain, col+1)
	return padRight(truncate(left+seg+tail, width), width)
}
