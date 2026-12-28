package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/i18n"
)

func longCommitMessage(n int) string {
	lines := make([]string, 0, n)
	for i := 0; i < n; i++ {
		lines = append(lines, fmt.Sprintf("提交信息行 %d", i))
	}
	return strings.Join(lines, "\n")
}

// TestModalTextEditorDefaultHeightAndRightScrollbar 多行提交信息编辑器默认 12 行，
// 左侧不再出现 ┃ prompt，溢出时滚动条绘制在右侧列。
func TestModalTextEditorDefaultHeightAndRightScrollbar(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)

	// 短内容：默认高度 12 行，任何位置都不应出现 ┃。
	a.promptText("提交信息", "", "short", nil)
	shortBox := a.modalBoxLines()
	if got := a.modal.text.Height(); got != 12 {
		t.Fatalf("多行编辑器默认高度 = %d，期望 12", got)
	}
	for _, l := range shortBox {
		if strings.Contains(ansi.Strip(l), "┃") {
			t.Fatalf("短内容不应显示任何竖条滚动条/prompt: %q", ansi.Strip(l))
		}
	}

	// 长内容：左侧无 ┃，右侧列出现 ┃ 滚动条。
	a.promptText("合并 3 个提交", "", longCommitMessage(30), nil)
	box := a.modalBoxLines()
	if got := a.modal.text.Height(); got != 12 {
		t.Fatalf("长内容多行编辑器高度 = %d，期望 12", got)
	}
	if len(box) > a.height {
		t.Fatalf("弹窗行数 %d 超过可用高度 %d", len(box), a.height)
	}
	boxW := 0
	for _, l := range box {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	textareaRows := box[4 : 4+12]
	foundRight := false
	for i, l := range textareaRows {
		plain := ansi.Strip(l)
		if strings.HasPrefix(plain, "│  ┃") {
			t.Fatalf("第 %d 个编辑行仍有左侧 ┃ prompt: %q", i, plain)
		}
		if strings.Contains(plain, "┃") {
			col, ok := displayColumn(plain, "┃")
			if !ok || col != boxW-2 {
				t.Fatalf("滚动条列 = %d (ok=%v)，期望右侧 %d: %q", col, ok, boxW-2, plain)
			}
			foundRight = true
		}
	}
	if !foundRight {
		t.Fatalf("长内容右侧未绘制滚动条:\n%s", strings.Join(box, "\n"))
	}
}

// TestModalTextEditorHeightCapsToSmallTerminal 终端过矮时编辑区自动收缩，弹窗不超出屏幕。
func TestModalTextEditorHeightCapsToSmallTerminal(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 15})
	a.promptText("合并提交", "", longCommitMessage(30), nil)
	box := a.modalBoxLines()
	if len(box) > a.height {
		t.Fatalf("小终端弹窗行数 %d 超过可用高度 %d", len(box), a.height)
	}
	if h := a.modal.text.Height(); h >= 12 {
		t.Fatalf("小终端编辑区高度未收缩: %d (可用高度 %d)", h, a.height)
	}
	if h := a.modal.text.Height(); h < 1 {
		t.Fatalf("小终端编辑区高度非法: %d", h)
	}
}

// TestModalTextEditorMouseWheelScroll 鼠标滚轮可在多行编辑区滚动内容并夹紧边界。
func TestModalTextEditorMouseWheelScroll(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.promptText("合并 30 个提交", "", longCommitMessage(30), nil)
	box := a.modalBoxLines()
	y0 := (a.height - len(box)) / 2
	if y0 < 0 {
		y0 = 0
	}
	wheel := func(button tea.MouseButton) {
		t.Helper()
		a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: button, X: a.width / 2, Y: y0 + 6})
	}
	firstTextAreaLine := func() string {
		t.Helper()
		b := a.modalBoxLines()
		if len(b) <= 4 {
			t.Fatal("弹窗内容行不足")
		}
		return ansi.Strip(b[4])
	}

	if first := firstTextAreaLine(); !strings.Contains(first, "提交信息行 0") {
		t.Fatalf("初始首行 = %q，期望从第 0 行开始", first)
	}
	wheel(tea.MouseButtonWheelDown)
	if first := firstTextAreaLine(); !strings.Contains(first, "提交信息行 3") {
		t.Fatalf("滚轮下滚后首行 = %q，期望第 3 行", first)
	}
	wheel(tea.MouseButtonWheelUp)
	if first := firstTextAreaLine(); !strings.Contains(first, "提交信息行 0") {
		t.Fatalf("滚轮上滚后首行 = %q，期望第 0 行", first)
	}
	// 上滚到顶后继续上滚应夹紧在 0。
	wheel(tea.MouseButtonWheelUp)
	if first := firstTextAreaLine(); !strings.Contains(first, "提交信息行 0") {
		t.Fatalf("顶部夹紧失败: %q", first)
	}
	// 下滚到低后继续下滚应夹紧到末页（30 行 - 12 可视 = 第 18 行）。
	for i := 0; i < 20; i++ {
		wheel(tea.MouseButtonWheelDown)
	}
	if first := firstTextAreaLine(); !strings.Contains(first, "提交信息行 18") {
		t.Fatalf("底部夹紧后首行 = %q，期望第 18 行", first)
	}
	visible := ansi.Strip(strings.Join(a.modalBoxLines(), "\n"))
	if !strings.Contains(visible, "提交信息行 29") {
		t.Fatalf("滚到底后末行不可见:\n%s", visible)
	}
}
