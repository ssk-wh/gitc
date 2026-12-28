package ui

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// renderHoverWithProfile 在指定终端色深与背景明暗下渲染一行悬停高亮。
func renderHoverWithProfile(t *testing.T, th Theme, profile termenv.Profile, dark bool) string {
	t.Helper()
	lipgloss.SetColorProfile(profile)
	lipgloss.SetHasDarkBackground(dark)
	applyTheme(th)
	return styleRowHover.Render("x")
}

var (
	rgbBGRe     = regexp.MustCompile(`48;2;(\d+);(\d+);(\d+)`)
	ansi256BGRe = regexp.MustCompile(`48;5;(\d+)`)
)

func hoverTrueColorHex(t *testing.T, out string) string {
	t.Helper()
	m := rgbBGRe.FindStringSubmatch(out)
	if len(m) != 4 {
		t.Fatalf("未找到真彩背景 SGR: %q", out)
	}
	return fmt.Sprintf("#%02x%02x%02x", mustAtoi(t, m[1]), mustAtoi(t, m[2]), mustAtoi(t, m[3]))
}

func hoverANSI256Index(t *testing.T, out string) int {
	t.Helper()
	m := ansi256BGRe.FindStringSubmatch(out)
	if len(m) != 2 {
		t.Fatalf("未找到 ANSI256 背景 SGR: %q", out)
	}
	return mustAtoi(t, m[1])
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("解析数字 %q 失败: %v", s, err)
	}
	return n
}

// TestHoverUsesExplicitANSIProfileColors 悬停背景必须显式给出各色深档位：
// 默认主题深色在 ANSI256 下应映射到接近真彩明度的灰阶 237（而不是自动量化的 59），
// 浅色映射到 254；ANSI16 使用亮黑/浅灰背景。
func TestHoverUsesExplicitANSIProfileColors(t *testing.T) {
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		lipgloss.SetHasDarkBackground(true)
		applyTheme(defaultTheme())
	})

	dark256 := renderHoverWithProfile(t, defaultTheme(), termenv.ANSI256, true)
	if got := hoverANSI256Index(t, dark256); got != 237 {
		t.Fatalf("默认深色 ANSI256 hover 索引 = %d，期望 237（不应量化到过亮的 59）: %q", got, dark256)
	}
	light256 := renderHoverWithProfile(t, defaultTheme(), termenv.ANSI256, false)
	if got := hoverANSI256Index(t, light256); got != 254 {
		t.Fatalf("默认浅色 ANSI256 hover 索引 = %d，期望 254: %q", got, light256)
	}
	darkANSI := renderHoverWithProfile(t, defaultTheme(), termenv.ANSI, true)
	if !strings.Contains(darkANSI, "[100m") {
		t.Fatalf("默认深色 ANSI16 hover 应使用亮黑背景(100): %q", darkANSI)
	}
	lightANSI := renderHoverWithProfile(t, defaultTheme(), termenv.ANSI, false)
	if !strings.Contains(lightANSI, "[47m") {
		t.Fatalf("默认浅色 ANSI16 hover 应使用浅灰/白背景(47): %q", lightANSI)
	}
}

// TestHoverANSI256MatchesTrueColorContrast 所有主题在 ANSI256 下的悬停背景应与真彩版
// 保持接近的明度对比：既能辨识，又明显弱于选中态。
func TestHoverANSI256MatchesTrueColorContrast(t *testing.T) {
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		lipgloss.SetHasDarkBackground(true)
		applyTheme(defaultTheme())
	})
	for _, name := range ThemeOrder {
		th, ok := builtinTheme(name)
		if !ok {
			t.Fatalf("内置主题 %q 未注册", name)
		}
		for _, dark := range []bool{false, true} {
			bg := rowHoverBaseLight
			if dark {
				bg = rowHoverBaseDark
			}
			trueHex := hoverTrueColorHex(t, renderHoverWithProfile(t, th, termenv.TrueColor, dark))
			idx := hoverANSI256Index(t, renderHoverWithProfile(t, th, termenv.ANSI256, dark))
			ansiHex := xterm256Hex(idx)
			wantContrast := contrastRatio(trueHex, bg)
			gotContrast := contrastRatio(ansiHex, bg)
			if math.Abs(gotContrast-wantContrast) > 0.3 {
				t.Errorf("%s dark=%v: ANSI256 索引 %d(%s) 对比度 %.2f 与真彩 %s 对比度 %.2f 偏差过大",
					name, dark, idx, ansiHex, gotContrast, trueHex, wantContrast)
			}
			if gotContrast <= 1.05 {
				t.Errorf("%s dark=%v: ANSI256 索引 %d(%s) 对比度 %.2f 过低，无法辨识",
					name, dark, idx, ansiHex, gotContrast)
			}
		}
	}
}

// xterm256Hex 返回 xterm 256 色板中 16..255 号颜色的标准 RGB 值。
func xterm256Hex(idx int) string {
	if idx < 16 || idx > 255 {
		return ""
	}
	if idx >= 232 {
		v := 8 + 10*(idx-232)
		return fmt.Sprintf("#%02x%02x%02x", v, v, v)
	}
	levels := []int{0, 95, 135, 175, 215, 255}
	n := idx - 16
	r := levels[n/36]
	g := levels[(n/6)%6]
	b := levels[n%6]
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}
