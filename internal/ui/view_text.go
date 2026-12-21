package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// replaceRowSegment 用纯文本层替换某一行的一段列区间。
func replaceRowSegment(lines []string, row, x0, w int, seg string, width int) []string {
	if row < 0 || row >= len(lines) || w <= 0 {
		return lines
	}
	plain := ansi.Strip(lines[row])
	left := ansi.Truncate(plain, x0, "")
	left += strings.Repeat(" ", maxInt(0, x0-strWidth(left)))
	tail, _ := stripColumnPrefix(plain, x0+w)
	lines[row] = padRight(truncate(left+seg+tail, width), width)
	return lines
}

func strWidth(s string) int { return ansi.StringWidth(s) }

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if strWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func padRight(s string, w int) string {
	if w <= 0 {
		return ""
	}
	d := w - strWidth(s)
	if d <= 0 {
		return truncate(s, w)
	}
	return s + strings.Repeat(" ", d)
}

// updateHintText 是新版本徽标的悬停提示。
func updateHintText(v string) string {
	return i18n.S("新版本 "+v+" 可用：运行 gitc --update 自动升级", "new version "+v+" available: run gitc --update")
}

// viewHeader 渲染顶部信息栏。
// buildVersion 是 Release 构建注入的 tag；本地构建为空。
var buildVersion string

// SetVersion 设置界面显示的版本号（空字符串表示不显示）。
func SetVersion(v string) { buildVersion = v }

// logoText 返回底部左侧的品牌 wordmark：强调色方块 + 加粗 gitc。
func logoText() string {
	return styleAccent.Render("▐") + styleTitle.Render(" gitc ") + styleAccent.Render("▌")
}

func (a *App) viewHeader() string {
	parts := []string{logoText()}
	if v := strings.TrimSpace(buildVersion); v != "" {
		if !strings.HasPrefix(v, "v") {
			v = "v" + v
		}
		parts = append(parts, styleDim.Render(v))
	}
	if a.updateAvailable && a.latestVersion != "" {
		sep := styleDim.Render("  ·  ")
		a.updateBadgeX = strWidth(strings.Join(parts, sep)) + strWidth(sep)
		badge := styleWarn.Bold(true).Render(i18n.S("⬆ 新版本 "+a.latestVersion, "⬆ update "+a.latestVersion))
		a.updateBadgeW = strWidth(badge)
		parts = append(parts, badge)
	} else {
		a.updateBadgeX, a.updateBadgeW = 0, 0
	}
	if a.status.Ahead > 0 || a.status.Behind > 0 {
		parts = append(parts, styleCyan.Render(fmt.Sprintf("↑%d ↓%d", a.status.Ahead, a.status.Behind)))
	}
	if a.state.InProgress() {
		parts = append(parts, styleBad.Bold(true).Render(strings.ToUpper(a.state.Kind)))
	}
	if a.busy {
		parts = append(parts, styleAccent.Render(spinnerFrame(a.spinner)+" "+a.taskName))
	} else if a.loadingLog {
		parts = append(parts, styleDim.Render(spinnerFrame(a.spinner)+" "+i18n.S("加载历史…", "loading history…")))
	} else if len(a.bgTasks) > 0 {
		// 后台命令进行中：底部显示旋转指示，悬停可查看具体命令。
		sep := styleDim.Render("  ·  ")
		off := 0
		if len(parts) > 0 {
			off = strWidth(strings.Join(parts, sep)) + strWidth(sep)
		}
		spin := styleAccent.Render(spinnerFrame(a.spinner) + " " + i18n.S("执行中", "running"))
		a.bgX0, a.bgX1 = off, off+strWidth(spin)
		parts = append(parts, spin)
	} else {
		a.bgX0, a.bgX1 = 0, 0
	}
	if a.truncated {
		parts = append(parts, styleWarn.Render(i18n.S("已截断", "truncated")))
	}
	line := strings.Join(parts, styleDim.Render("  ·  "))
	return truncate(line, a.width)
}

func spinnerFrame(i int) string {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	return frames[i%len(frames)]
}

// viewBody 渲染工作台：每个区域一个完整边框（lazygit 风格）。
func (a *App) viewBody() string {
	h := a.bodyHeight()
	lines := make([]string, h)
	for i := range lines {
		lines[i] = strings.Repeat(" ", a.width)
	}
	for _, b := range a.paneBoxes() {
		box := a.renderPaneBox(b)
		for i := 0; i < len(box) && i < b.h; i++ {
			y := b.y + i
			if y < 0 || y >= h {
				break
			}
			left := ansi.Cut(lines[y], 0, b.x)
			right := ansi.Cut(lines[y], b.x+strWidth(box[i]), a.width)
			lines[y] = left + box[i] + right
		}
	}
	return strings.Join(lines, string(rune(10)))
}
