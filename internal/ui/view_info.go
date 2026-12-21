package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// infoLines 生成提交信息面板内容行（按面板宽度换行）。
func (a *App) infoLines(width int) []string {
	if width < 10 {
		width = 10
	}
	styled := func(text string, st lipgloss.Style) []string {
		var out []string
		for _, l := range strings.Split(wrapText(text, width), string(rune(10))) {
			out = append(out, st.Render(l))
		}
		return out
	}
	add := func(out []string, text string, st lipgloss.Style) []string {
		return append(out, styled(text, st)...)
	}
	return a.infoLinesWith(width, add)
}

// infoLinesWith 用给定的换行/样式函数构造信息行，便于复用。
func (a *App) infoLinesWith(width int, add func([]string, string, lipgloss.Style) []string) []string {
	if a.onDirtyRow() {
		s := a.status
		var out []string
		out = add(out, i18n.S("未提交的改动", "uncommitted changes"), styleWarn.Bold(true))
		out = add(out, fmt.Sprintf("+%d staged  ~%d unstaged  ?%d untracked", len(s.Staged), len(s.Unstaged), len(s.Untracked)), styleDim)
		out = append(out, "")
		out = add(out, i18n.S("space 暂存 · d 丢弃 · D 全部丢弃", "space stage · d discard · D discard all"), styleDim)
		return out
	}
	c := a.selectedCommit()
	if c == nil {
		return add(nil, i18n.S("（没有选中的提交）", "(no commit selected)"), styleDim)
	}
	var out []string
	// 头部两列对齐：Commit / Author / Date / Parent
	out = add(out, fmt.Sprintf("%-8s%s", "Commit", c.Short), styleBold)
	author := sanitize.Line(c.Author)
	if a.commitAuthor != "" {
		author = sanitize.Line(a.commitAuthor)
	}
	out = add(out, fmt.Sprintf("%-8s%s", "Author", author), styleBold)
	out = add(out, fmt.Sprintf("%-8s%s", "Date", c.When.Format("02 Jan 2006 15:04")), styleBold)
	if len(c.Parents) > 0 {
		parents := make([]string, 0, len(c.Parents))
		for _, p := range c.Parents {
			parents = append(parents, shortSHA(p))
		}
		out = add(out, fmt.Sprintf("%-8s%s", "Parent", strings.Join(parents, " ")), styleBold)
	}
	var refNames []string
	for _, r := range a.refsAt(c.Hash) {
		switch r.Kind {
		case "local":
			name := sanitize.Line(r.Name)
			if r.Head {
				name = "*" + name
			}
			refNames = append(refNames, name)
		case "remote":
			refNames = append(refNames, sanitize.Line(r.Name))
		case "tag":
			refNames = append(refNames, "tag:"+sanitize.Line(r.Name))
		}
	}
	// 按引用名整体换行，避免把 origin/master 从中间截断
	line := ""
	for _, n := range refNames {
		if line == "" {
			line = n
			continue
		}
		if strWidth(line)+2+strWidth(n) > width {
			out = add(out, line, styleMagenta)
			line = n
		} else {
			line += "  " + n
		}
	}
	if line != "" {
		out = add(out, line, styleMagenta)
	}
	out = append(out, "")
	out = add(out, sanitize.Line(c.Subject), styleAccent)
	if body := strings.TrimSpace(sanitize.Text(a.commitBody)); body != "" {
		out = append(out, "")
		out = add(out, body, styleDim)
	}
	return out
}

// viewCommandPanel 渲染右下角命令历史。
func (a *App) viewCommandPanel(width, height int) string {
	header := panelHeader(i18n.S("COMMANDS", "COMMANDS"), width, a.pane == PaneLog)
	if height <= 1 {
		return header
	}
	avail := height - 1
	body := make([]string, 0, avail)
	n := len(a.commands)
	end := n - a.cmdOffset
	if end < 0 {
		end = 0
	}
	start := end - avail
	if start < 0 {
		start = 0
	}
	for i := start; i < end; i++ {
		e := a.commands[i]
		line := e.at.Format("15:04:05") + "  " + sanitize.Secrets(sanitize.Line(e.line))
		symbol, symStyle := "", styleDim
		switch e.status {
		case 1:
			symbol, symStyle = "✔", styleGood
		case 2:
			symbol, symStyle = "✘", styleBad
		default:
			if e.opID != 0 && a.busy && e.opID == a.opID {
				frames := []string{".", "..", "..."}
				symbol, symStyle = frames[a.spinner%len(frames)], styleAccent
			}
		}
		symW := strWidth(symbol)
		if symbol != "" && width > symW+1 {
			text := truncate(line, width-symW-1)
			body = append(body, styleDim.Render(text)+" "+symStyle.Render(symbol))
		} else {
			body = append(body, truncate(styleDim.Render(truncate(line, width)), width))
		}
	}
	for len(body) < avail {
		body = append([]string{""}, body...)
	}
	out := append([]string{header}, body...)
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:height], "\n")
}
