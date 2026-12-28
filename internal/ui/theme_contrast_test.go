package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestThemeContrast 验证所有内置主题的主要文字/语义色在浅色与深色终端底色上的对比度 >= 4.5:1，
// 且选中行前景色自动选择深/浅文字后仍满足可读性。
func TestThemeContrast(t *testing.T) {
	t.Cleanup(func() { applyTheme(defaultTheme()) })
	for _, name := range ThemeOrder {
		th, ok := builtinTheme(name)
		if !ok {
			t.Fatalf("内置主题 %q 未注册", name)
		}
		pairs := []struct {
			role string
			col  [2]string
		}{
			{"Fg", [2]string{th.Fg.Light, th.Fg.Dark}},
			{"Dim", [2]string{th.Dim.Light, th.Dim.Dark}},
			{"Accent", [2]string{th.Accent.Light, th.Accent.Dark}},
			{"Good", [2]string{th.Good.Light, th.Good.Dark}},
			{"Warn", [2]string{th.Warn.Light, th.Warn.Dark}},
			{"Bad", [2]string{th.Bad.Light, th.Bad.Dark}},
			{"Magenta", [2]string{th.Magenta.Light, th.Magenta.Dark}},
			{"Cyan", [2]string{th.Cyan.Light, th.Cyan.Dark}},
			{"Border", [2]string{th.Border.Light, th.Border.Dark}},
		}
		for _, p := range pairs {
			if r := contrastRatio(p.col[0], "#ffffff"); r < 4.5 {
				t.Errorf("%s 主题浅色 %s=%s 对白底对比度 %.2f < 4.5", name, p.role, p.col[0], r)
			}
			// light 主题只用于浅色终端（深色终端会回退 default），无需检查深色底。
			if name != "light" {
				if r := contrastRatio(p.col[1], rowHoverBaseDark); r < 4.5 {
					t.Errorf("%s 主题深色 %s=%s 对深底对比度 %.2f < 4.5", name, p.role, p.col[1], r)
				}
			}
		}
		if r := contrastRatio(bestForeground(th.Selection.Light), th.Selection.Light); r < 4.5 {
			t.Errorf("%s 浅色选中行前景对比度 %.2f < 4.5", name, r)
		}
		if name != "light" {
			if r := contrastRatio(bestForeground(th.Selection.Dark), th.Selection.Dark); r < 4.5 {
				t.Errorf("%s 深色选中行前景对比度 %.2f < 4.5", name, r)
			}
		}
		for i, lane := range th.Lanes {
			if r := contrastRatio(lane.Light, "#ffffff"); r < 4.5 {
				t.Errorf("%s lane%d 浅色 %s 对白底对比度 %.2f < 4.5", name, i, lane.Light, r)
			}
			if name != "light" {
				if r := contrastRatio(lane.Dark, rowHoverBaseDark); r < 4.5 {
					t.Errorf("%s lane%d 深色 %s 对深底对比度 %.2f < 4.5", name, i, lane.Dark, r)
				}
			}
		}
	}
}

// TestLayoutRedesignDefaults 固定重设计后的默认布局分布：左栏 27%、提交图 48%、项目区最多 7 行、文件列 38%。
func TestLayoutRedesignDefaults(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 48})
	l := a.panelLayout()
	if !l.split {
		t.Fatal("160 列应为分栏布局")
	}
	if want := 160 * 27 / 100; l.leftW != want {
		t.Errorf("默认左栏宽度 = %d，期望 %d", l.leftW, want)
	}
	bodyH := a.bodyHeight()
	if want := bodyH * 48 / 100; l.rightTopH != want {
		t.Errorf("默认提交区高度 = %d，期望 %d (bodyH=%d)", l.rightTopH, want, bodyH)
	}
	if want := l.rightW * 38 / 100; a.drawerSplit(l.rightW) != want {
		t.Errorf("默认文件列宽 = %d，期望 %d (rightW=%d)", a.drawerSplit(l.rightW), want, l.rightW)
	}
	// 多项目时项目区高度封顶 7 行。
	var projects []string
	for i := 0; i < 12; i++ {
		projects = append(projects, t.TempDir())
	}
	a.SetProjects(projects, projects[0])
	if l := a.panelLayout(); l.projH != 7 {
		t.Errorf("项目区默认高度上限 = %d，期望 7", l.projH)
	}
}
