package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// 当前 hunk 的高亮不能吞掉新增/删除行的前景色（曾经只剩灰色背景）。
func TestActiveHunkKeepsDiffColors(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	fg := regexp.MustCompile(`38;2;[0-9]+;[0-9]+;[0-9]+`)
	for _, line := range []string{"+added line", "-removed line"} {
		plain := colorizeDiffLine(line, 30)
		hl := colorizeDiffRow(line, 30)
		if strings.Contains(hl, "48;") == false {
			t.Fatalf("%q 缺少高亮背景: %q", line, hl)
		}
		want := fg.FindString(plain)
		got := fg.FindString(hl)
		if want == "" || got != want {
			t.Fatalf("%q 前景色丢失: want %q got %q", line, want, got)
		}
		if strings.TrimSpace(ansiStrip(hl)) != strings.TrimSpace(line) {
			t.Fatalf("%q 文本被改动: %q", line, ansiStrip(hl))
		}
	}
}

// ansiStrip 是测试用的简化去色函数（避免依赖具体 ANSI 库版本）。
func ansiStrip(s string) string {
	re := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	return re.ReplaceAllString(s, "")
}
