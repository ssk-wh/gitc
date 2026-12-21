package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/displaywidth"
)

// wrapText 简单按显示宽度换行（适配中文）。
func wrapText(s string, w int) string {
	if w <= 0 {
		return s
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		width := 0
		for _, r := range para {
			if r == '	' {
				for k := 0; k < 4; k++ {
					if width+1 > w {
						out = append(out, line)
						line = ""
						width = 0
					}
					line += " "
					width++
				}
				continue
			}
			rw := displaywidth.Rune(r)
			if width+rw > w {
				out = append(out, line)
				line = ""
				width = 0
			}
			line += string(r)
			width += rw
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// stripColumnPrefix 删除纯文本前 cols 个显示列，返回剩余文本与实际删除列数。
func stripColumnPrefix(s string, cols int) (string, int) {
	removed := 0
	for i, r := range s {
		if removed >= cols {
			return s[i:], removed
		}
		rw := displaywidth.Rune(r)
		if removed+rw > cols {
			// 宽字符跨越边界：整体丢弃，多删的列由调用方补空格
			return s[i+len(string(r)):], removed + rw
		}
		removed += rw
	}
	return "", removed
}

// replaceCellStyled 替换第 col 个显示列上的字符，保留其余 ANSI 样式与宽度。
// 使用 ansi.Cut 按 grapheme/显示宽度定位，避免 emoji 导致滚动条画到错误列。
func replaceCellStyled(s string, col int, seg string) string {
	if col < 0 {
		return s
	}
	width := ansi.StringWidth(s)
	if width <= col {
		return s + seg
	}
	before := ansi.Cut(s, 0, col)
	after := ansi.Cut(s, col+1, width)
	if after != "" {
		after = activeSGR(before) + after
	}
	return before + seg + after
}

// scrollThumb 返回滑块在 rows 行视口中的起始行与高度。
func scrollThumb(off, total, visible, rows int) (int, int, bool) {
	if total <= visible || visible <= 0 || rows <= 0 {
		return 0, 0, false
	}
	thumb := rows * visible / total
	if thumb < 1 {
		thumb = 1
	}
	if thumb > rows {
		thumb = rows
	}
	start := 0
	if maxOff := total - visible; maxOff > 0 {
		start = off * (rows - thumb) / maxOff
	}
	if start < 0 {
		start = 0
	}
	if start+thumb > rows {
		start = rows - thumb
	}
	return start, thumb, true
}
