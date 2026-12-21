package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// panelHeader 渲染带填充分割线的面板标题。
func panelHeader(title string, width int, focused bool) string {
	if width <= 0 {
		return ""
	}
	label := " " + title + " "
	line := "─" + label
	if fill := width - strWidth(line); fill > 0 {
		line += strings.Repeat("─", fill)
	}
	line = truncate(line, width)
	if focused {
		return styleAccent.Bold(true).Render(line)
	}
	return styleHeader.Render(line)
}

// projectBranchOf 返回项目的当前分支（未加载完成时显示省略号）。
func (a *App) projectBranchOf(p projectEntry) string {
	if wts := a.worktrees[p.Path]; len(wts) > 0 && wts[0].Branch != "" {
		return wts[0].Branch
	}
	if p.Path == a.currentPath {
		if a.status.Detached {
			return i18n.S("分离 HEAD", "detached")
		}
		if a.status.Branch != "" {
			return a.status.Branch
		}
	}
	if b := a.projectBranch[p.Path]; b != "" {
		return b
	}
	return "…"
}

// worktreeBranch 返回 worktree 的分支显示名。
func worktreeBranch(wt git.Worktree) string {
	if wt.Detached {
		return i18n.S("分离 HEAD", "detached")
	}
	if wt.Branch != "" {
		return wt.Branch
	}
	return "…"
}

// worktreeInvalid 判断 worktree 是否已经失效（记录存在但目录/元数据丢失）。
func worktreeInvalid(wt git.Worktree) bool {
	if wt.Prunable {
		return true
	}
	if _, err := os.Stat(wt.Path); err != nil {
		return true
	}
	return false
}

// worktreeLabel 返回 worktree 在树中的名称。
func worktreeLabel(wt git.Worktree) string {
	if wt.Main {
		return i18n.S("main", "main")
	}
	if base := filepath.Base(filepath.Clean(wt.Path)); base != "" && base != "." {
		return base
	}
	return wt.Path
}

// viewProjectsPanel 渲染左上角项目区：项目树 + “名称/分支”两列对齐。
func (a *App) viewProjectsPanel(width, height int) string {
	header := panelHeader(i18n.S("项目", "PROJECTS"), width, a.pane == PaneProjects)
	if height <= 1 {
		return header
	}
	rows := a.projectRows()
	avail := height - 1
	if len(rows) == 0 {
		a.projectSel, a.projectOff = 0, 0
	} else {
		a.clampProjectSelection(rows)
		if a.projectSel < a.projectOff {
			a.projectOff = a.projectSel
		}
		if a.projectSel >= a.projectOff+avail {
			a.projectOff = a.projectSel - avail + 1
		}
	}
	if maxOff := len(rows) - avail; a.projectOff > maxOff {
		a.projectOff = maxOff
	}
	if a.projectOff < 0 {
		a.projectOff = 0
	}
	type rendered struct {
		label  string
		branch string
		style  lipgloss.Style
	}
	var rowsOut []rendered
	for _, r := range rows {
		label := ""
		if r.worktree == nil {
			arrow := " "
			if len(a.worktrees[r.project.Path]) > 1 {
				if a.projectCollapsed[r.project.Path] {
					arrow = "▸"
				} else {
					arrow = "▾"
				}
			}
			label = arrow + r.project.Name
		} else {
			label = "  " + worktreeLabel(*r.worktree)
			if worktreeInvalid(*r.worktree) {
				label += i18n.S("（失效）", " (invalid)")
			}
			if r.worktree.Locked {
				label += i18n.S("（锁定）", " (locked)")
			}
		}
		branch := ""
		if r.worktree != nil {
			branch = worktreeBranch(*r.worktree)
		} else {
			branch = a.projectBranchOf(r.project)
		}
		rowsOut = append(rowsOut, rendered{label: label, branch: sanitize.Line(branch)})
	}
	nameCol := 0
	for _, r := range rowsOut {
		if w := strWidth(r.label); w > nameCol {
			nameCol = w
		}
	}
	if max := width - 14; nameCol > max {
		nameCol = max
	}
	if nameCol < 4 {
		nameCol = 4
	}
	out := []string{header}
	end := a.projectOff + avail
	if end > len(rowsOut) {
		end = len(rowsOut)
	}
	for i := a.projectOff; i < end; i++ {
		r := rowsOut[i]
		marker := " "
		style := lipgloss.NewStyle().Foreground(colorFg)
		selected := a.pane == PaneProjects && i == a.projectSel
		if selected {
			marker = "›"
			style = styleSel
		}
		cur := " "
		isCurrent := false
		if rows[i].worktree == nil {
			isCurrent = rows[i].project.Path == a.currentProjectPath && a.currentPath == rows[i].project.Path
		} else {
			isCurrent = rows[i].worktree.Path == a.currentPath
		}
		if isCurrent {
			cur = "*"
			if !selected {
				style = styleGood
			}
		}
		line := marker + cur + padRight(r.label, nameCol) + "  " + r.branch
		rendered := truncate(style.Render(line), width)
		if !selected && i == a.hoverProject {
			rendered = rowStyled(styleRowHover, rendered, width)
		}
		out = append(out, rendered)
	}
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:height], string(rune(10)))
}

// viewBranchesPanel 渲染左侧分支区（全高）。
func (a *App) viewBranchesPanel(width, height int) string {
	header := panelHeader(i18n.S("分支", "BRANCHES"), width, a.pane == PaneBranches)
	if height <= 1 {
		return header
	}
	avail := height - 1
	lines := a.sidebarLines()
	if maxOff := len(lines) - avail; a.sideOff > maxOff {
		a.sideOff = maxOff
	}
	if a.sideOff < 0 {
		a.sideOff = 0
	}
	out := []string{header}
	end := a.sideOff + avail
	if end > len(lines) {
		end = len(lines)
	}
	for i := a.sideOff; i < end; i++ {
		ln := lines[i]
		if ln.header {
			out = append(out, truncate(styleHeader.Render(ln.text), width))
			continue
		}
		it := a.sideItems[ln.itemIdx]
		marker := " "
		style := lipgloss.NewStyle().Foreground(colorFg)
		if ln.itemIdx == a.sideSel && a.pane == PaneBranches {
			marker = "›"
			style = styleSel
		}
		name := strings.TrimLeft(it.label, " ")
		switch it.kind {
		case sideProject:
			if it.project.Path == a.currentPath {
				style = styleGood.Bold(true)
			} else if ln.itemIdx != a.sideSel {
				style = styleAccent
			}
		case sideBranch, sideRemote:
			col := a.refColor(it.ref.Kind, it.ref.Name)
			if it.ref.Head {
				style = lipgloss.NewStyle().Foreground(colorGood).Bold(true)
			} else if ln.itemIdx != a.sideSel {
				style = lipgloss.NewStyle().Foreground(col)
			}
		case sideTag:
			if ln.itemIdx != a.sideSel {
				style = styleWarn
			}
		case sideStash:
			if ln.itemIdx != a.sideSel {
				style = styleCyan
			}
		}
		if ln.itemIdx == a.sideSel {
			style = style.Bold(true)
		}
		text := truncate(" "+name, width-2)
		rendered := style.Render(marker + " " + text)
		if ln.itemIdx == a.hoverSide && !(ln.itemIdx == a.sideSel && a.pane == PaneBranches) {
			rendered = rowStyled(styleRowHover, rendered, width)
		}
		out = append(out, rendered)
	}
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:height], "\n")
}

// viewFilesPanel 渲染文件列（窄屏时占满面板）。
func (a *App) viewFilesPanel(width, height int) string {
	header := panelHeader(a.filesTitle(), width, a.pane == PaneFiles)
	if height <= 1 {
		return header
	}
	body := a.fileColumnLines(width, height-1)
	out := append([]string{header}, body...)
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:height], "\n")
}

// viewContentPanel 渲染内容列（窄屏时占满面板）。
func (a *App) viewContentPanel(width, height int) string {
	header := panelHeader(a.contentTitle(), width, a.pane == PaneContent)
	if height <= 1 {
		return header
	}
	body := a.contentColumnLines(width, height-1)
	out := append([]string{header}, body...)
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:height], "\n")
}

// viewInfoPanel 渲染左下提交信息区。
func (a *App) viewInfoPanel(width, height int) string {
	header := panelHeader(i18n.S("提交信息", "COMMIT"), width, a.pane == PaneInfo)
	if height <= 1 {
		return header
	}
	avail := height - 1
	lines := a.infoLines(width)
	maxOff := len(lines) - avail
	if maxOff < 0 {
		maxOff = 0
	}
	if a.infoOff > maxOff {
		a.infoOff = maxOff
	}
	if a.infoOff < 0 {
		a.infoOff = 0
	}
	out := []string{header}
	end := a.infoOff + avail
	if end > len(lines) {
		end = len(lines)
	}
	for _, l := range lines[a.infoOff:end] {
		out = append(out, truncate(l, width))
	}
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:height], "\n")
}
