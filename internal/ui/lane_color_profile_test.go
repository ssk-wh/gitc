package ui

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

var (
	fgANSI256Re = regexp.MustCompile(`38;5;(\d+)`)
	fgANSICode  = regexp.MustCompile(`\[(3[0-7]|9[0-7])m`)
)

// TestLaneColorsAvoidBlackInLowColorProfiles 所有分支/提交图颜色在 ANSI256 与 ANSI16 终端下都不能被量化为黑色。
func TestLaneColorsAvoidBlackInLowColorProfiles(t *testing.T) {
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		lipgloss.SetHasDarkBackground(true)
		applyTheme(defaultTheme())
	})
	applyTheme(defaultTheme())
	for _, dark := range []bool{true, false} {
		lipgloss.SetHasDarkBackground(dark)
		// ANSI256：不能落到 16（纯黑）或 232..236（近黑色阶），且对底色保持可读对比。
		lipgloss.SetColorProfile(termenv.ANSI256)
		for i := range lanePalette {
			out := laneStyle(i).Render("枝")
			m := fgANSI256Re.FindStringSubmatch(out)
			if len(m) != 2 {
				t.Fatalf("lane %d ANSI256 未输出 256 前景色: %q", i, out)
			}
			idx, err := strconv.Atoi(m[1])
			if err != nil {
				t.Fatalf("lane %d ANSI256 索引解析失败: %q", i, out)
			}
			if idx == 16 || (idx >= 232 && idx <= 236) {
				t.Errorf("lane %d dark=%v ANSI256 索引 %d 为黑色/近黑色: %q", i, dark, idx, out)
				continue
			}
			bg := rowHoverBaseLight
			if dark {
				bg = rowHoverBaseDark
			}
			if cr := contrastRatio(xterm256Hex(idx), bg); cr < 3.0 {
				t.Errorf("lane %d dark=%v ANSI256 索引 %d 对比度 %.2f 过低", i, dark, idx, cr)
			}
		}
		// ANSI16：深色终端只选亮色 9..15，浅色终端只选常规色 1..7，均不能出现黑色 30。
		lipgloss.SetColorProfile(termenv.ANSI)
		for i := range lanePalette {
			out := laneStyle(i).Render("枝")
			m := fgANSICode.FindStringSubmatch(out)
			if len(m) != 2 {
				t.Fatalf("lane %d ANSI16 未输出 16 色前景: %q", i, out)
			}
			code, _ := strconv.Atoi(m[1])
			if code == 30 {
				t.Errorf("lane %d dark=%v ANSI16 输出黑色 30: %q", i, dark, out)
				continue
			}
			if dark && (code < 90 || code > 97) {
				t.Errorf("lane %d 深色终端 ANSI16 应选亮色 90..97，实际 %d: %q", i, code, out)
			}
			if !dark && (code < 31 || code > 37) {
				t.Errorf("lane %d 浅色终端 ANSI16 应选常规色 31..37，实际 %d: %q", i, code, out)
			}
		}
	}
}

// TestLaneTrueColorUnchanged 真彩终端下分支颜色仍使用原始 Dark 配色。
func TestLaneTrueColorUnchanged(t *testing.T) {
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		lipgloss.SetHasDarkBackground(true)
		applyTheme(defaultTheme())
	})
	applyTheme(defaultTheme())
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	out := laneStyle(11).Render("X")
	if !containsRGB(out, "255;143;163") {
		t.Fatalf("真彩 lane11 应保持 #ff8fa3，实际: %q", out)
	}
}

func containsRGB(s, rgb string) bool {
	return len(s) >= len(rgb) && regexp.MustCompile(`38;2;`+rgb+`m`).MatchString(s)
}
