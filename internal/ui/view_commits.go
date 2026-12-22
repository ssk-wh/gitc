package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// viewChangesPanel 渲染左下工作区改动区（树形）。
func (a *App) viewChangesPanel(width, height int) string {
	title := fmt.Sprintf("%s (%d)", i18n.S("工作区改动", "CHANGES"), len(a.changes))
	if width > 40 {
		title += i18n.S("  [a 暂存] [u 取消] [D 丢弃全部]", "  [a stage] [u unstage] [D discard all]")
	} else if width > 20 {
		title += "  a/u/D"
	}
	header := panelHeader(title, width, a.pane == PaneChanges)
	if height <= 1 {
		return header
	}
	body := treeLines(a.changesRows, a.changesExpanded, a.changeSel, a.hoverChange, &a.changeOff, width, height-1, a.pane == PaneChanges)
	out := append([]string{header}, body...)
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:height], "\n")
}

// viewCommitsPanel 渲染提交区。
func (a *App) viewCommitsPanel(width, height int) string {
	title := "COMMITS"
	if a.branchFilterLabel != "" {
		title += " · " + sanitize.Line(a.branchFilterLabel)
	}
	title += " ▾"
	header := panelHeader(title, width, a.pane == PaneCommits)
	if height <= 1 {
		return header
	}
	avail := height - 1
	out := []string{header}
	total := a.totalRows()
	if total == 0 {
		out = append(out,
			"",
			styleWarn.Render(i18n.S("仓库还没有提交", "no commits yet")),
			"",
			styleDim.Render(i18n.S("按 a 暂存全部改动，再按 c 提交；或 Ctrl+P 搜索命令", "press a to stage, then c to commit; or Ctrl+P for commands")),
		)
		for len(out) < height {
			out = append(out, "")
		}
		return strings.Join(out[:height], "\n")
	}
	vc := a.visibleCommits()
	layout := a.viewLayout()
	row := a.graphOff
	for len(out)-1 < avail && row < total {
		out = append(out, a.renderRow(row, layout, vc, width))
		row++
	}
	for len(out) < height {
		out = append(out, "")
	}
	out = out[:height]
	return strings.Join(out, "\n")
}

// drawerLines 渲染固定抽屉：左文件列 + 右内容列。
func (a *App) drawerLines(width, height int) []string {
	fw := a.drawerSplit(width)
	cw := width - fw - 1
	if cw < 10 {
		cw = 10
	}
	lines := make([]string, 0, height)
	head := panelHeader(a.filesTitle(), fw, a.pane == PaneFiles) + styleDim.Render("│") + panelHeader(a.contentTitle(), cw, a.pane == PaneContent)
	lines = append(lines, head)
	files := a.fileColumnLines(fw, height-1)
	content := a.contentColumnLines(cw, height-1)
	for i := 0; i < height-1; i++ {
		fl := ""
		cl := ""
		if i < len(files) {
			fl = files[i]
		}
		if i < len(content) {
			cl = content[i]
		}
		lines = append(lines, padRight(fl, fw)+styleDim.Render("│")+cl)
	}
	return lines
}

func (a *App) filesTitle() string {
	if a.filesOwner == "work" {
		return fmt.Sprintf("%s (%d)", i18n.S("工作区改动", "CHANGES"), len(a.files))
	}
	return fmt.Sprintf("FILES (%d)", len(a.files))
}

func (a *App) contentTitle() string {
	title := a.content.title
	if title == "" {
		title = i18n.S("内容", "CONTENT")
	}
	if a.content.loading {
		title += " …"
	}
	if a.contentHunkActive() {
		title += fmt.Sprintf(i18n.S("  [hunk %d/%d]", "  [hunk %d/%d]"), a.hunkIdx+1, len(a.contentHunks))
	}
	return title
}

// fileColumnLines 渲染文件列数据行（树形视图）。
func (a *App) fileColumnLines(width, height int) []string {
	return treeLines(a.fileRows, a.expanded, a.fileSel, a.hoverFile, &a.fileOff, width, height, a.pane == PaneFiles)
}

// treeLines 渲染树形文件列表的可见行。
func treeLines(rows []fileRow, expanded map[string]bool, sel, hover int, off *int, width, height int, focused bool) []string {
	if *off < 0 {
		*off = 0
	}
	out := make([]string, 0, height)
	if len(rows) == 0 {
		out = append(out, styleDim.Render(i18n.S("（没有文件）", "  (no files)")))
		for len(out) < height {
			out = append(out, "")
		}
		return out
	}
	end := *off + height
	if end > len(rows) {
		end = len(rows)
	}
	for i := *off; i < end; i++ {
		row := rows[i]
		n := row.node
		marker := " "
		// 与分支区一致：选中行在聚焦时不叠加悬停背景。
		hovered := i == hover && !(i == sel && focused)
		if i == sel {
			if focused {
				marker = styleSel.Render("›")
			} else {
				marker = styleAccent.Render("›")
			}
		}
		indent := strings.Repeat("  ", row.depth)
		if n.dir {
			arrow := "▸"
			if expanded[n.path] {
				arrow = "▾"
			}
			label := " " + indent + arrow + " " + n.name + "/"
			// 目录用灰色区分文件名；选中行用强调色加粗。
			style := lipgloss.NewStyle().Foreground(colorDim)
			if i == sel {
				style = styleSel
			}
			rendered := truncate(marker+style.Render(truncate(label, width-2)), width)
			if hovered {
				rendered = rowStyled(styleRowHover, rendered, width)
			}
			out = append(out, rendered)
			continue
		}
		status, staged := nodeStatus(n)
		col := colorWarn
		switch status {
		case "A":
			col = colorGood
		case "D", "U":
			col = colorBad
		case "?":
			col = colorCyan
		case "R":
			col = colorMagenta
		}
		left := indent + n.name
		if staged {
			left += i18n.S(" (已暂存)", " (staged)")
		}
		left = truncate(left, width-4)
		line := marker + " " + left
		line = padRight(line, width-2)
		line += lipgloss.NewStyle().Foreground(col).Render(truncate(status, 1))
		line = truncate(line, width)
		if hovered {
			line = rowStyled(styleRowHover, line, width)
		}
		out = append(out, line)
	}
	for len(out) < height {
		out = append(out, "")
	}
	return out
}

// nodeStatus 返回文件节点的状态字母与是否含已暂存条目。
func nodeStatus(n *fileNode) (string, bool) {
	stagedAny := false
	for _, e := range n.entries {
		if e.staged {
			stagedAny = true
			continue
		}
		return e.status, stagedAny
	}
	if len(n.entries) > 0 {
		return n.entries[0].status, stagedAny
	}
	return " ", false
}

// contentColumnLines 渲染内容列数据行。
func (a *App) contentColumnLines(width, height int) []string {
	lines := a.content.lines
	if a.content.err != "" {
		lines = []string{styleBad.Render(a.content.err)}
	}
	if len(lines) == 0 && !a.content.loading {
		lines = []string{styleDim.Render(i18n.S("（无可显示内容）", "(no content)"))}
	}
	if a.content.loading && len(lines) == 0 {
		lines = []string{styleDim.Render(i18n.S("加载中…", "loading…"))}
	}
	maxOff := len(lines) - height
	if maxOff < 0 {
		maxOff = 0
	}
	if a.content.offset > maxOff {
		a.content.offset = maxOff
	}
	if a.content.offset < 0 {
		a.content.offset = 0
	}
	out := make([]string, 0, height)
	end := a.content.offset + height
	if end > len(lines) {
		end = len(lines)
	}
	for _, ln := range lines[a.content.offset:end] {
		// 不做整行背景高亮：新增/删除统一保持绿/红前景色，
		// 当前 hunk 由标题里的 [hunk x/y] 标识。
		out = append(out, colorizeDiffLine(ln, width))
	}
	for len(out) < height {
		out = append(out, "")
	}
	return out
}
