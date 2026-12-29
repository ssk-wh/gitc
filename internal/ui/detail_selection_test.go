package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// clipboardSpy 替换剪贴板写入以捕获复制内容。
type clipboardSpy struct {
	last string
	call int
}

func captureClipboard(t *testing.T) *clipboardSpy {
	t.Helper()
	spy := &clipboardSpy{}
	old := clipboardWrite
	clipboardWrite = func(text string) error {
		spy.last = text
		spy.call++
		return nil
	}
	t.Cleanup(func() { clipboardWrite = old })
	return spy
}

func newDetailSelectionApp(t *testing.T, lines []string) (*App, *clipboardSpy) {
	t.Helper()
	i18n.Set("zh")
	spy := captureClipboard(t)
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	a.overlay = overlayDetail
	a.detail = detailModel{
		title: "diff 详情",
		kind:  "file",
		lines: append([]string(nil), lines...),
	}
	a.detail.offset = 0
	return a, spy
}

func detailHintLine(a *App) string {
	lines := strings.Split(plainView(a), "\n")
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

func mousePress(a *App, x, y int) tea.Cmd {
	_, cmd := a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y})
	return cmd
}

func mouseDrag(a *App, x, y int) {
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x, Y: y})
}

func mouseRelease(t *testing.T, a *App, x, y int) tea.Cmd {
	t.Helper()
	_, cmd := a.Update(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: x, Y: y})
	return cmd
}

func runCopy(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("复制未返回命令")
	}
	var found *copyMsg
	var walk func(c tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil || found != nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, sub := range msg {
				walk(sub)
			}
		case copyMsg:
			cp := msg
			found = &cp
		}
	}
	walk(cmd)
	if found == nil {
		t.Fatal("复制命令未产生 copyMsg")
	}
	if found.err != nil {
		t.Fatalf("复制命令返回异常: %#v", found.err)
	}
}

// TestDetailSelectionMouseDragCopy 鼠标拖动选中文本，松开后自动复制并保留选区高亮。
func TestDetailSelectionMouseDragCopy(t *testing.T) {
	lines := []string{"alpha beta", "gamma delta", "epsilon zeta"}
	a, spy := newDetailSelectionApp(t, lines)

	// 反向跨行拖动：从第 3 行第 4 列拖到第 1 行第 7 列（b 列）。
	mousePress(a, 3, 2+1)
	if !strings.Contains(detailHintLine(a), "拖动或 v 选择") {
		t.Fatalf("按下时尚未移动不应显示选区提示: %q", detailHintLine(a))
	}
	mouseDrag(a, 6, 0+1)
	// 拖动中提示应为选择状态。
	if h := detailHintLine(a); !strings.Contains(h, "选择中") {
		t.Fatalf("拖动中底部提示未切换: %q", h)
	}
	cmd := mouseRelease(t, a, 6, 0+1)
	runCopy(t, cmd)
	want := "beta\ngamma delta\nepsi"
	if spy.last != want {
		t.Fatalf("选中复制内容 = %q，期望 %q", spy.last, want)
	}
	if spy.call != 1 || !strings.Contains(a.toast, "已复制") {
		t.Fatalf("未写入剪贴板或缺少复制提示: calls=%d toast=%q", spy.call, a.toast)
	}
	if h := detailHintLine(a); !strings.Contains(h, "已选") || strings.Contains(h, "Esc 清除选择") {
		t.Fatalf("选中后底部提示未更新或仍含 Esc 清除选择: %q", h)
	}
	// 选区高亮渲染不能改变屏幕行数/宽度。
	view := a.View()
	if got := len(strings.Split(view, "\n")); got != a.height {
		t.Fatalf("选中后渲染行数 = %d，期望 %d", got, a.height)
	}
	for _, l := range strings.Split(view, "\n") {
		if w := strWidth(l); w != a.width {
			t.Fatalf("选中后行宽 = %d，期望 %d", w, a.width)
		}
	}

	// y 不再复制；再次复制只保留 Ctrl+C。Esc 先清除选区，再按 Esc 才退出详情。
	if cmd := pressKey(a, keyRunes("y")); cmd != nil || spy.call != 1 {
		t.Fatalf("y 不应触发复制: cmd=%v calls=%d", cmd != nil, spy.call)
	}
	cmd = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC})
	runCopy(t, cmd)
	if spy.call != 2 || spy.last != want {
		t.Fatalf("Ctrl+C 未再次复制选区: calls=%d last=%q", spy.call, spy.last)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.overlay != overlayDetail {
		t.Fatal("有选区时第一次 Esc 应只清除选区")
	}
	if h := detailHintLine(a); !strings.Contains(h, "拖动或 v 选择") {
		t.Fatalf("Esc 清除选区后提示未恢复: %q", h)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.overlay != overlayNone {
		t.Fatal("无选区时第二次 Esc 应退出详情")
	}
}

// TestDetailSelectionMouseSameLineAndClickClears 单击不选中也不复制；再次拖动替换选区。
func TestDetailSelectionMouseSameLineAndClickClears(t *testing.T) {
	lines := []string{"-old line", "+new line"}
	a, spy := newDetailSelectionApp(t, lines)

	// 单击（未拖动）：不产生选区，不写入剪贴板。
	mousePress(a, 2, 1)
	cmd := mouseRelease(t, a, 2, 1)
	if cmd != nil || spy.call != 0 {
		t.Fatalf("单击不应触发复制: cmd=%v calls=%d", cmd != nil, spy.call)
	}

	// 拖动选择 "-old line" 的 old。
	mousePress(a, 1, 1)
	mouseDrag(a, 3, 1)
	runCopy(t, mouseRelease(t, a, 3, 1))
	if spy.last != "old" {
		t.Fatalf("同选行选中内容 = %q，期望 old", spy.last)
	}
	// 新拖动应替换旧选区。
	mousePress(a, 1, 2)
	mouseDrag(a, 3, 2)
	runCopy(t, mouseRelease(t, a, 3, 2))
	if spy.last != "new" {
		t.Fatalf("第二次选中内容 = %q，期望 new", spy.last)
	}
	// 点击空白处清除旧选区。
	mousePress(a, 0, 0)
	mouseRelease(t, a, 0, 0)
	if h := detailHintLine(a); !strings.Contains(h, "拖动或 v 选择") {
		t.Fatalf("点击后旧选区未清除: %q", h)
	}
}

// TestDetailSelectionWideChars 中文/宽字符按整字吸附，不会复制半个字。
func TestDetailSelectionWideChars(t *testing.T) {
	a, spy := newDetailSelectionApp(t, []string{"中文abc"})
	// "中"占 0-1 列，"文"占 2-3 列；从"中"中间列 1 拖到"文"列 2，应选中"中文"。
	mousePress(a, 1, 1)
	mouseDrag(a, 2, 1)
	runCopy(t, mouseRelease(t, a, 2, 1))
	if spy.last != "中文" {
		t.Fatalf("宽字符选中内容 = %q，期望 %q", spy.last, "中文")
	}
}

// TestDetailSelectionMouseAutoScroll 拖到内容区底部边缘自动向下滚动，扩展到屏幕外行。
func TestDetailSelectionMouseAutoScroll(t *testing.T) {
	lines := make([]string, 0, 50)
	for i := 0; i < 50; i++ {
		lines = append(lines, "line-"+string(rune('a'+i%26)))
	}
	a, spy := newDetailSelectionApp(t, lines)
	viewH := a.overlayBodyRows()
	a.width, a.height = 100, viewH+2
	mousePress(a, 0, 1)
	// 拖出内容区底部多次，触发自动滚动。
	for i := 0; i < 5; i++ {
		mouseDrag(a, 3, viewH+3)
	}
	if a.detail.offset == 0 {
		t.Fatal("拖到下方边缘未自动滚动")
	}
	runCopy(t, mouseRelease(t, a, 3, viewH+3))
	if spy.last == "" {
		t.Fatal("边缘滚动后选中内容为空")
	}
	if !strings.HasPrefix(spy.last, "line-a") {
		t.Fatalf("选区不应从错误位置开始: %q", spy.last)
	}
}

// TestDetailSelectionKeyboard 纯键盘字符级选择：v 默认选屏幕中间行首字符，无 Shift 单选移动，Shift 扩展。
func TestDetailSelectionKeyboard(t *testing.T) {
	lines := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		lines = append(lines, fmt.Sprintf("%c line", rune('A'+i%26)))
	}
	a, spy := newDetailSelectionApp(t, lines)
	midLine := a.detail.offset + a.overlayBodyRows()/2
	if midLine != 14 {
		t.Fatalf("测试前提：中间行 = %d，期望 14", midLine)
	}
	midChar := string(rune('A' + midLine%26))
	if midChar != "O" {
		t.Fatalf("测试前提：中间行首字符 = %q，期望 O", midChar)
	}
	nextChar := string(rune('A' + (midLine+1)%26))

	pressKey(a, keyRunes("v"))
	if h := detailHintLine(a); !strings.Contains(h, "选择中") {
		t.Fatalf("v 未进入选择模式: %q", h)
	}
	// 默认选中屏幕中间行的第一个字符，而不是整行。
	if got := a.detailSelectionText(); got != midChar {
		t.Fatalf("v 默认选中内容 = %q，期望中间行首字符 %q（不应选中整行）", got, midChar)
	}
	runCopy(t, pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC}))
	if spy.last != midChar {
		t.Fatalf("v 默认复制内容 = %q，期望 %q", spy.last, midChar)
	}
	h := detailHintLine(a)
	if !strings.Contains(h, "已选") {
		t.Fatalf("复制后未保留选区: %q", h)
	}
	if !strings.Contains(h, "Ctrl+C") || strings.Contains(h, "已选内容：y") {
		t.Fatalf("已选提示应只显示 Ctrl+C 复制: %q", h)
	}

	// 再次进入：不按 Shift 的 Down 只选中下一行第一个字符，原选中取消。
	pressKey(a, keyRunes("v"))
	pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
	if got := a.detailSelectionText(); got != nextChar {
		t.Fatalf("Down 后单选内容 = %q，期望 %q", got, nextChar)
	}
	if cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || spy.call != 1 {
		t.Fatalf("Enter 不应触发复制: cmd=%v calls=%d", cmd != nil, spy.call)
	}
	if cmd := pressKey(a, keyRunes("y")); cmd != nil || spy.call != 1 {
		t.Fatalf("y 不应触发复制: cmd=%v calls=%d", cmd != nil, spy.call)
	}
	runCopy(t, pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC}))
	if spy.last != nextChar || spy.call != 2 {
		t.Fatalf("Down 后复制内容 = %q，期望 %q (calls=%d)", spy.last, nextChar, spy.call)
	}

	// Shift+Down 从中间行首字符扩展到下一行首字符（包含整行内容与换行）。
	pressKey(a, keyRunes("v"))
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	runCopy(t, pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC}))
	want := fmt.Sprintf("%c line\n%c", rune('A'+midLine%26), rune('A'+(midLine+1)%26))
	if spy.last != want {
		t.Fatalf("Shift+Down 扩展内容 = %q，期望 %q", spy.last, want)
	}

	// Shift+Down 两次后取消 Shift 再 Down：应改为只选中当前新行的首字符。
	pressKey(a, keyRunes("v"))
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
	runCopy(t, pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC}))
	want = string(rune('A' + (midLine+3)%26))
	if spy.last != want {
		t.Fatalf("取消 Shift 后应只选当前行首字符 = %q，期望 %q", spy.last, want)
	}

	// Esc 清除选区并留在详情页。
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.overlay != overlayDetail {
		t.Fatal("有选区时 Esc 应只清除选区")
	}
	if h := detailHintLine(a); !strings.Contains(h, "拖动或 v 选择") {
		t.Fatalf("清除选区后提示未恢复: %q", h)
	}
}

// TestDetailSelectionKeyboardCancelAndNav v 进入后 Esc 取消；PgDown 单选移动并自动滚动；Shift 扩展跨行。
func TestDetailSelectionKeyboardCancelAndNav(t *testing.T) {
	lines := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		lines = append(lines, "row-content-long")
	}
	a, spy := newDetailSelectionApp(t, lines)

	pressKey(a, keyRunes("v"))
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.overlay != overlayDetail {
		t.Fatal("选择模式下 Esc 应取消选择而不退出详情")
	}
	if h := detailHintLine(a); !strings.Contains(h, "拖动或 v 选择") {
		t.Fatalf("取消选择后提示未恢复: %q", h)
	}

	// 重新进入，PgDown 单选移动并自动滚动到单字符选区。
	pressKey(a, keyRunes("v"))
	pressKey(a, tea.KeyMsg{Type: tea.KeyPgDown})
	if a.detail.offset == 0 {
		t.Fatal("选择模式 PgDown 未自动滚动")
	}
	runCopy(t, pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC}))
	if spy.last != "r" {
		t.Fatalf("PgDown 后应只选中首字符: %q", spy.last)
	}
	// 再次进入后用 Shift+Down 跨行扩展，内容应包含换行。
	pressKey(a, keyRunes("v"))
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	runCopy(t, pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC}))
	if spy.last != "row-content-long\nr" {
		t.Fatalf("Shift+Down 跨行选区异常: %q", spy.last)
	}
}

// TestDetailSelectionMouseDoubleClickWordAndSentence 双击选中独立单词或中文语句片段并自动复制。
func TestDetailSelectionMouseDoubleClickWordAndSentence(t *testing.T) {
	lines := []string{
		"+alpha beta_gamma delta",
		"+fix: 修复切换音频崩溃，并补充测试",
	}
	a, spy := newDetailSelectionApp(t, lines)

	// 双击 beta_gamma（位于 "+alpha " 后，从第 7 列开始）。
	mousePress(a, 9, 1)
	if cmd := mouseRelease(t, a, 9, 1); cmd != nil || spy.call != 0 {
		t.Fatalf("第一次单击松开不应复制: cmd=%v calls=%d", cmd != nil, spy.call)
	}
	mousePress(a, 9, 1)
	runCopy(t, mouseRelease(t, a, 9, 1))
	if spy.last != "beta_gamma" {
		t.Fatalf("双击单词选中内容 = %q，期望 %q", spy.last, "beta_gamma")
	}
	if h := detailHintLine(a); !strings.Contains(h, "选择中") || !strings.Contains(h, "Ctrl+←→") {
		t.Fatalf("双击后应保持选择模式并提示横向扩展: %q", h)
	}
	// 选区保留，可用 Ctrl+C 再次复制并退出选择模式。
	runCopy(t, pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlC}))
	if spy.call != 2 || spy.last != "beta_gamma" {
		t.Fatalf("双击选区再次复制异常: calls=%d last=%q", spy.call, spy.last)
	}
	if h := detailHintLine(a); !strings.Contains(h, "已选") {
		t.Fatalf("Ctrl+C 复制后应保留选区并退出选择模式提示: %q", h)
	}

	// 双击中文语句中的“切”字，应选中整段中文（到中文逗号为止）。
	mousePress(a, 10, 2)
	mouseRelease(t, a, 10, 2)
	mousePress(a, 10, 2)
	runCopy(t, mouseRelease(t, a, 10, 2))
	if spy.last != "修复切换音频崩溃" {
		t.Fatalf("双击中文语句选中内容 = %q，期望 %q", spy.last, "修复切换音频崩溃")
	}
}

// TestDetailSelectionHintAndTip 双击选词提示从 diff 底部移到轮换小技巧中。
func TestDetailSelectionHintAndTip(t *testing.T) {
	a, _ := newDetailSelectionApp(t, []string{"alpha beta"})
	if h := detailHintLine(a); strings.Contains(h, "双击") {
		t.Fatalf("diff 底部提示不应再包含双击选词: %q", h)
	}
	found := false
	for _, tip := range tips {
		if strings.Contains(tip[0], "双击") && strings.Contains(tip[0], "选词") &&
			strings.Contains(tip[1], "double-click") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("轮换小技巧缺少双击选词说明")
	}
}

// TestDetailSelectionDoubleClickThenShiftAndCtrlExtend 双击进入选择模式后可用 Ctrl+←/→ 横向与 Shift 继续扩展。
func TestDetailSelectionDoubleClickThenShiftAndCtrlExtend(t *testing.T) {
	lines := []string{"+alpha beta gamma", "second line"}
	a, spy := newDetailSelectionApp(t, lines)

	doubleClick := func(x, y int) {
		t.Helper()
		mousePress(a, x, y)
		mouseRelease(t, a, x, y)
		mousePress(a, x, y)
		runCopy(t, mouseRelease(t, a, x, y))
	}
	// beta 从列 7 开始；点击其中 t（列 9）。
	doubleClick(9, 1)
	if spy.last != "beta" || a.detailSelectionText() != "beta" {
		t.Fatalf("双击 beta 选中异常: spy=%q sel=%q", spy.last, a.detailSelectionText())
	}
	if h := detailHintLine(a); !strings.Contains(h, "选择中") || !strings.Contains(h, "Ctrl+←→") {
		t.Fatalf("双击未进入带横向提示的选择模式: %q", h)
	}

	// Ctrl+→ 逐字向右扩展：beta -> "beta " -> "beta g"。
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlRight})
	if got := a.detailSelectionText(); got != "beta " {
		t.Fatalf("Ctrl+→ 第一次扩展 = %q，期望 %q", got, "beta ")
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlRight})
	if got := a.detailSelectionText(); got != "beta g" {
		t.Fatalf("Ctrl+→ 第二次扩展 = %q，期望 %q", got, "beta g")
	}
	// Ctrl+← 逐字收缩：回到 "beta "，再回 "beta"，继续收缩为 "bet"。
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlLeft})
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlLeft})
	if got := a.detailSelectionText(); got != "beta" {
		t.Fatalf("Ctrl+← 收缩回原词 = %q，期望 %q", got, "beta")
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlLeft})
	if got := a.detailSelectionText(); got != "bet" {
		t.Fatalf("Ctrl+← 继续收缩 = %q，期望 %q", got, "bet")
	}

	// Esc 清除选区并退出选择模式，再双击验证 Shift 扩展。
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.overlay != overlayDetail || a.detail.sel.hasSelection() {
		t.Fatal("Esc 应清除选区并留在详情页")
	}
	doubleClick(9, 1)
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftRight})
	if got := a.detailSelectionText(); got != "beta " {
		t.Fatalf("Shift+→ 扩展 = %q，期望 %q", got, "beta ")
	}
	// Shift+↓ 保持列位置跨行扩展。
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	if got := a.detailSelectionText(); got != "beta gamma\nsecond line" {
		t.Fatalf("Shift+↓ 跨行扩展 = %q，期望 %q", got, "beta gamma\nsecond line")
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftUp})
	if got := a.detailSelectionText(); got != "beta" {
		t.Fatalf("Shift+↑ 回退 = %q，期望 %q", got, "beta")
	}
}

// TestDetailSelectionCtrlHorizontalFromDrag 鼠标拖动选中后也可用 Ctrl+←/→ 横向调整。
func TestDetailSelectionCtrlHorizontalFromDrag(t *testing.T) {
	a, spy := newDetailSelectionApp(t, []string{"alpha beta"})
	mousePress(a, 6, 1)
	mouseDrag(a, 9, 1)
	runCopy(t, mouseRelease(t, a, 9, 1))
	if spy.last != "beta" {
		t.Fatalf("拖动选中 = %q，期望 beta", spy.last)
	}
	if a.detail.sel.keyboard {
		t.Fatal("鼠标拖动后不应直接处于键盘选择模式")
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlLeft})
	if got := a.detailSelectionText(); got != "bet" {
		t.Fatalf("拖动后 Ctrl+← 收缩 = %q，期望 bet", got)
	}
	if !a.detail.sel.keyboard {
		t.Fatal("Ctrl+← 调整选区后应进入选择模式")
	}
	if h := detailHintLine(a); !strings.Contains(h, "选择中") {
		t.Fatalf("横向调整后提示未进入选择中: %q", h)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlRight})
	if got := a.detailSelectionText(); got != "beta" {
		t.Fatalf("Ctrl+→ 回扩 = %q，期望 beta", got)
	}
}

// TestDetailSelectionKeyboardCtrlHorizontal v 默认选区为字符级，可用 Ctrl+←/→ 横向扩展收缩。
func TestDetailSelectionKeyboardCtrlHorizontal(t *testing.T) {
	a, _ := newDetailSelectionApp(t, []string{"alpha beta"})
	pressKey(a, keyRunes("v"))
	// 只有一行时中间行回落为最后一行，默认选首字符 "a"。
	if got := a.detailSelectionText(); got != "a" {
		t.Fatalf("v 默认选中 = %q，期望首字符 a", got)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlRight})
	if got := a.detailSelectionText(); got != "al" {
		t.Fatalf("v 选区 Ctrl+→ 扩展 = %q，期望 al", got)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlLeft})
	if got := a.detailSelectionText(); got != "a" {
		t.Fatalf("v 选区 Ctrl+← 收缩 = %q，期望 a", got)
	}
	// 无选区时 Ctrl+←/→ 不应出错或开启选区。
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlRight})
	if a.overlay != overlayDetail || a.detail.sel.hasSelection() {
		t.Fatal("无选区时 Ctrl+→ 不应开启选区或退出详情")
	}
}
