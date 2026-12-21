package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// viewGraph 渲染提交图区。
func (a *App) viewGraph(width, height int) string {
	vc := a.visibleCommits()
	layout := a.viewLayout()
	total := a.totalRows()
	if total == 0 {
		lines := []string{
			"",
			styleWarn.Render(i18n.S("仓库还没有提交", "no commits yet")),
			"",
			styleDim.Render(i18n.S("按 a 暂存全部改动，再按 c 提交；或 Ctrl+P 搜索命令", "press a to stage, then c to commit; or Ctrl+P for commands")),
		}
		for len(lines) < height {
			lines = append(lines, "")
		}
		return strings.Join(lines[:height], "\n")
	}
	off := a.graphOff
	end := off + height
	if end > total {
		end = total
	}
	var out []string
	for row := off; row < end; row++ {
		out = append(out, a.renderRow(row, layout, vc, width))
	}
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}

// rowStyled 给整行套背景样式。截断到 width-1 再补齐，给终端宽字符
// （emoji/VS16）预留 1 列余量，避免行超宽折行导致整屏滚动残影。
func rowStyled(style lipgloss.Style, line string, width int) string {
	plain := ansi.Strip(line)
	if width > 1 {
		plain = ansi.Truncate(plain, width-1, "")
	}
	return style.Render(padRight(plain, width))
}

// renderRow 渲染图区的一行。
func (a *App) renderRow(row int, layout *graph.Layout, vc []git.Commit, width int) string {
	selected := row == a.graphSel
	marker := " "
	if selected {
		marker = styleAccent.Render("›")
	}
	off := a.dirtyOffset()
	if row < off {
		n := a.status.Total()
		text := fmt.Sprintf(i18n.S("◐ 未提交变更 (%d)", "◐ uncommitted changes (%d)"), n)
		if len(a.status.Staged) > 0 || len(a.status.Unstaged) > 0 || len(a.status.Untracked) > 0 {
			text += fmt.Sprintf("  +%d ~%d ?%d", len(a.status.Staged), len(a.status.Unstaged), len(a.status.Untracked))
		}
		style := styleWarn.Bold(selected)
		line := marker + " " + style.Render(text)
		line = padRight(truncate(line, width), width)
		if selected {
			return rowStyled(styleRowSel, line, width)
		}
		if row == a.hoverRow {
			return rowStyled(styleRowHover, line, width)
		}
		return line
	}
	idx := row - off
	if idx < 0 || idx >= len(vc) {
		return ""
	}
	c := vc[idx]
	var lr graph.Row
	if idx < len(layout.Rows) {
		lr = layout.Rows[idx]
	} else {
		lr = graph.Compute([]graph.Commit{{Hash: c.Hash, Parents: c.Parents}}).Rows[0]
	}

	graphWidth := layout.MaxLanes*2 - 1
	if graphWidth < 1 {
		graphWidth = 1
	}
	capW := width / 2
	if capW < 20 {
		capW = 20
	}
	if graphWidth > capW {
		graphWidth = capW
	}
	isHead := a.status.OID != "" && c.Hash == a.status.OID
	graphStr := a.renderGraphRow(lr, graphWidth, isHead)
	graphPad := ""
	if dw := graphWidth - strWidth(graphStr); dw > 0 {
		graphPad = strings.Repeat(" ", dw)
	}

	// 引用徽标：本地/远程分支在前，HEAD 状态标记居中，tag 最后。
	badges := a.refBadges(c.Hash)
	if len(badges) > 4 {
		badges = badges[:4]
	}
	var branchBadges, tagBadges []refBadge
	for _, b := range badges {
		if b.kind == git.RefTag {
			tagBadges = append(tagBadges, b)
		} else {
			branchBadges = append(branchBadges, b)
		}
	}
	var badgeStyled strings.Builder
	badgeWidth := 0
	const badgeCap = 56
	appendBadge := func(label, kind, name string, bold, force bool) {
		txt := "[" + label + "]"
		w := strWidth(txt)
		if !force && badgeWidth+w+1 > badgeCap {
			avail := badgeCap - badgeWidth - 3
			if avail < 4 {
				return
			}
			label = truncate(label, avail)
			txt = "[" + label + "]"
			w = strWidth(txt)
			if badgeWidth+w+1 > badgeCap {
				return
			}
		}
		badgeWidth += w + 1
		style := refStyle(kind)
		if kind == "head" {
			style = styleGood
		} else if kind == git.RefLocal || kind == git.RefRemote {
			style = lipgloss.NewStyle().Foreground(a.refColor(kind, name))
		}
		if bold {
			style = style.Bold(true)
		}
		badgeStyled.WriteString(style.Render(txt) + " ")
	}
	for _, b := range branchBadges {
		appendBadge(b.label, b.kind, b.name, false, false)
	}
	if isHead {
		appendBadge("HEAD", "head", "", true, true)
	}
	for _, b := range tagBadges {
		appendBadge(b.label, b.kind, b.name, false, false)
	}

	sha := styleDim.Render(c.Short)
	subject := sanitize.Line(c.Subject)
	author := truncate(sanitize.Line(c.Author), 10)
	when := c.When.Format("02 Jan 2006 15:04")
	timeStyle := styleDim
	if isToday(c.When) {
		when = "•" + when
		timeStyle = styleGood.Bold(true)
	}

	// 计算可用宽度
	used := 2 + graphWidth + 1 + 7 + 1 + badgeWidth
	timeW := 19
	authorW := 0
	if width >= 115 {
		authorW = 11
	} else if width >= 100 {
		authorW = 8
	}
	subjW := width - used - timeW - authorW - 1
	if subjW < 8 {
		subjW = 8
	}
	if subjW > 200 {
		subjW = 200
	}

	subjStyled := truncate(subject, subjW)
	if selected {
		subjStyled = styleBold.Foreground(colorFg).Render(subjStyled)
	}
	if c.Parents == nil && len(vc) > 0 && idx == len(vc)-1 {
		subjStyled = styleDim.Render(truncate(subject, subjW))
	}

	var b strings.Builder
	b.WriteString(marker)
	b.WriteByte(' ')
	b.WriteString(graphStr)
	b.WriteString(graphPad)
	b.WriteByte(' ')
	b.WriteString(sha)
	b.WriteByte(' ')
	b.WriteString(badgeStyled.String())
	b.WriteString(subjStyled)
	usedSoFar := 2 + graphWidth + 1 + 7 + 1 + badgeWidth + strWidth(subjStyled)
	if authorW > 0 {
		pad := width - usedSoFar - authorW - timeW - 1
		if pad > 0 {
			b.WriteString(strings.Repeat(" ", pad))
		}
		b.WriteString(styleDim.Render(padRight(author, authorW)))
	} else {
		pad := width - usedSoFar - timeW - 1
		if pad > 0 {
			b.WriteString(strings.Repeat(" ", pad))
		}
	}
	b.WriteString(timeStyle.Render(padRight(when, timeW)))

	line := b.String()
	if strWidth(line) > width {
		line = ansi.Truncate(line, width, "")
	}
	if selected || a.rowInCommitSelection(row) {
		return rowStyled(styleRowSel, line, width)
	}
	if row == a.hoverRow {
		return rowStyled(styleRowHover, line, width)
	}
	return line
}

// renderGraphRow 把布局行渲染为带颜色字符串。
func (a *App) renderGraphRow(r graph.Row, maxWidth int, isHead bool) string {
	var b strings.Builder
	w := 0
	for i, c := range r.LaneChars {
		if i == r.NodeLane && isHead {
			c = '◉'
		}
		if c != ' ' {
			col := -1
			if i < len(r.Colors) {
				col = r.Colors[i]
			}
			style := laneStyle(col)
			if i == r.NodeLane && isHead {
				style = styleGood.Bold(true)
			}
			b.WriteString(style.Render(string(c)))
		} else {
			b.WriteByte(' ')
		}
		w++
		if i < len(r.Links) {
			link := r.Links[i]
			if link != ' ' {
				col := -1
				if i < len(r.LinkColors) && r.LinkColors[i] >= 0 {
					col = r.LinkColors[i]
				}
				b.WriteString(laneStyle(col).Render(string(link)))
			} else {
				b.WriteByte(' ')
			}
			w++
		}
		if w >= maxWidth {
			break
		}
	}
	return b.String()
}
