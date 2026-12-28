package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// dirPickerTestOrigin 返回内置目录选择弹窗左上角坐标，便于构造鼠标事件。
func dirPickerTestOrigin(t *testing.T, a *App) (int, int) {
	t.Helper()
	lines := a.modalBoxLines()
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	return (a.width - boxW) / 2, (a.height - len(lines)) / 2
}

// TestProjectDirPickerMouseClick 内置目录选择器支持鼠标点击当前目录、上级与子目录。
func TestProjectDirPickerMouseClick(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	a.openRepo = func(p string) (git.Service, error) { return &fakeSvc{root: p}, nil }
	a.openProjectPicker()
	a.loadProjectDir(dir)
	if a.modal == nil || a.modal.kind != modalDirPicker {
		t.Fatalf("目录选择弹窗未打开: %+v", a.modal)
	}

	clickRow := func(row int) {
		t.Helper()
		x0, y0 := dirPickerTestOrigin(t, a)
		a.modalClick(tea.MouseMsg{
			Action: tea.MouseActionPress,
			Button: tea.MouseButtonLeft,
			X:      x0 + 4,
			Y:      y0 + dirPickerFirstLine() + row,
		})
	}

	// 点击列表中的空白行不关闭弹窗。
	x0, y0 := dirPickerTestOrigin(t, a)
	a.modalClick(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      x0 + 4,
		Y:      y0 + dirPickerFirstLine() + 8,
	})
	if a.modal == nil {
		t.Fatal("点击目录列表空白处不应关闭弹窗")
	}

	// 第 2 行是子目录 sub/，点击后进入该目录。
	clickRow(2)
	if a.modal == nil || a.modal.dir != cleanProjectPath(sub) {
		t.Fatalf("点击子目录未进入: %+v", a.modal)
	}
	// 点击第 1 行 .. 返回上级。
	clickRow(1)
	if a.modal == nil || a.modal.dir != cleanProjectPath(dir) {
		t.Fatalf("点击 .. 未返回上级: %+v", a.modal)
	}
	// 点击第 0 行“使用当前目录”完成添加并关闭弹窗。
	clickRow(0)
	if a.modal != nil {
		t.Fatalf("点击使用当前目录后弹窗未关闭: %+v", a.modal)
	}
	if a.projectIndex(cleanProjectPath(dir)) < 0 {
		t.Fatalf("项目未通过鼠标添加: %+v", a.projects)
	}
}

// TestProjectDirPickerMouseHoverAndWheel 悬停只高亮不改变选中，滚轮移动选中，键盘操作清除悬停。
func TestProjectDirPickerMouseHoverAndWheel(t *testing.T) {
	i18n.Set("zh")
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	a, _ := newFakeApp(t)
	dir := t.TempDir()
	for _, name := range []string{"a1", "a2"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a.openProjectPicker()
	a.loadProjectDir(dir)
	if a.modal.hover != -1 {
		t.Fatalf("打开目录选择器时 hover 应为 -1，实际 %d", a.modal.hover)
	}
	x0, y0 := dirPickerTestOrigin(t, a)
	a.modal.sel = 1
	// 悬停到第 3 行（a2/）。
	rowY := y0 + dirPickerFirstLine() + 3
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x0 + 4, Y: rowY})
	if a.modal.sel != 1 || a.modal.hover != 3 {
		t.Fatalf("悬停不应改变选中: sel=%d hover=%d", a.modal.sel, a.modal.hover)
	}
	hoverLine := a.modalBoxLines()[dirPickerFirstLine()+3]
	a.modal.hover = -1
	plainLine := a.modalBoxLines()[dirPickerFirstLine()+3]
	a.modal.hover = 3
	if hoverLine == plainLine {
		t.Fatal("悬停行未渲染统一的 hover 背景")
	}
	// 移出列表清除 hover。
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonNone, X: 0, Y: 0})
	if a.modal.hover != -1 {
		t.Fatalf("移出目录列表后 hover 应清除，实际 %d", a.modal.hover)
	}
	// 滚轮上下移动选中并夹紧边界。
	a.modal.sel = 0
	a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, X: x0 + 4, Y: rowY})
	if a.modal.sel != 0 {
		t.Fatalf("滚轮上移越界: sel=%d", a.modal.sel)
	}
	a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: x0 + 4, Y: rowY})
	if a.modal.sel != 1 {
		t.Fatalf("滚轮下移未生效: sel=%d", a.modal.sel)
	}
	// 键盘移动清除 hover 状态。
	a.modal.hover = 3
	a.Update(tea.KeyMsg{Type: tea.KeyDown})
	if a.modal.sel != 2 || a.modal.hover != -1 {
		t.Fatalf("键盘下移应清除 hover: sel=%d hover=%d", a.modal.sel, a.modal.hover)
	}
}
