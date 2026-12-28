package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// 本文件只通过 tea.KeyMsg 驱动界面，锁定“所有操作均可纯键盘完成”。
// 任何依赖 tea.MouseMsg 的回归都会在这里暴露。

func keyRunes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func pressKey(a *App, k tea.KeyMsg) tea.Cmd {
	_, cmd := a.Update(k)
	return cmd
}

func pressRunes(a *App, s string) tea.Cmd {
	var cmd tea.Cmd
	for _, r := range s {
		cmd = pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return cmd
}

func openPaletteSearch(a *App, query string) []paletteCommand {
	a.openCommandPalette()
	pressRunes(a, query)
	return a.filteredPalette()
}

func choiceByContains(choices []choice, sub string) *choice {
	for i := range choices {
		if strings.Contains(choices[i].label, sub) {
			return &choices[i]
		}
	}
	return nil
}

// TestKeyboardCommitRangeSelectionAndSquash Shift+方向键必须等价 Ctrl+点击多选提交。
func TestKeyboardCommitRangeSelectionAndSquash(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.pane = PaneCommits
	a.status.Staged = nil // 允许 squash 计划
	base := a.dirtyOffset()
	a.graphSel = base
	if a.onDirtyRow() {
		t.Fatal("测试需要从提交行开始")
	}

	// Shift+↓ 从当前提交开始建立锚点并扩展。
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	if a.commitAnchor != base || a.graphSel != base+1 {
		t.Fatalf("Shift+Down 后 anchor=%d sel=%d，期望 %d/%d", a.commitAnchor, a.graphSel, base, base+1)
	}
	if got := a.commitSelectionCount(); got != 2 {
		t.Fatalf("Shift+Down 多选数量 = %d，期望 2", got)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	if got := a.commitSelectionCount(); got != 3 {
		t.Fatalf("继续 Shift+Down 多选数量 = %d，期望 3", got)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftUp})
	if got := a.commitSelectionCount(); got != 2 || a.graphSel != base+1 {
		t.Fatalf("Shift+Up 后 sel=%d count=%d，期望 %d/2", a.graphSel, got, base+1)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftEnd})
	if got := a.commitSelectionCount(); got != 3 {
		t.Fatalf("Shift+End 多选数量 = %d，期望 3", got)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftHome})
	if a.graphSel != base {
		t.Fatalf("Shift+Home 后 sel=%d，期望 %d", a.graphSel, base)
	}
	if a.commitSelectionCount() != 0 {
		t.Fatalf("回到锚点后不应保留多选: count=%d", a.commitSelectionCount())
	}

	// 普通方向键必须清除多选。
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	if a.commitAnchor != -1 {
		t.Fatalf("普通移动未清除多选锚点: %d", a.commitAnchor)
	}
	if a.pane != PaneCommits {
		t.Fatalf("pane = %v", a.pane)
	}

	// 未提交伪行不参与多选，Shift+Down 不应建立区间。
	a.graphSel = 0
	a.clearCommitSelection()
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	if a.commitAnchor != -1 || a.commitSelectionCount() != 0 {
		t.Fatalf("未提交行不应进入多选: anchor=%d count=%d", a.commitAnchor, a.commitSelectionCount())
	}

	// 键盘多选后 b 菜单出现 squash 项。
	a.graphSel = base
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	pressKey(a, keyRunes("b"))
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatalf("b 未打开提交菜单: %+v", a.modal)
	}
	if choiceByContains(a.modal.choices, "合并 2 个提交") == nil {
		t.Fatalf("多选后菜单缺少合并项: %+v", a.modal.choices)
	}
	a.modal = nil

	// 命令面板同样提供 squash 命令。
	cmds := openPaletteSearch(a, "squash")
	if len(cmds) == 0 {
		t.Fatal("命令面板缺少 squash/合并选中提交命令")
	}
	if cmd := a.runPaletteCommand(cmds[0]); cmd == nil {
		t.Fatal("squash 命令未返回读取提交信息的命令")
	}
}

// TestKeyboardFilesExpandCollapseAll 文件区 +/- 等价标题菜单的全部展开/折叠。
func TestKeyboardFilesExpandCollapseAll(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.pane = PaneFiles
	a.filesOwner = "work"
	a.expanded = map[string]bool{}
	a.setFiles([]fileEntry{
		{path: "dir/a.txt", status: "?"},
		{path: "dir/sub/b.txt", status: "?"},
		{path: "z.txt", status: "?"},
	})
	if len(a.fileRows) < 5 {
		t.Fatalf("测试文件树未默认展开: rows=%d", len(a.fileRows))
	}
	pressKey(a, keyRunes("-"))
	if a.expanded["dir"] || a.expanded["dir/sub"] {
		t.Fatalf("- 未折叠全部目录: %+v", a.expanded)
	}
	if len(a.fileRows) != 2 {
		t.Fatalf("全部折叠后可见行 = %d，期望 2（dir/ 与 z.txt）", len(a.fileRows))
	}
	pressKey(a, keyRunes("="))
	if !a.expanded["dir"] || !a.expanded["dir/sub"] {
		t.Fatalf("= 未展开全部目录: %+v", a.expanded)
	}
	if len(a.fileRows) < 5 {
		t.Fatalf("全部展开后可见行 = %d，期望 >=5", len(a.fileRows))
	}
	pressKey(a, keyRunes("-"))
	pressKey(a, keyRunes("+"))
	if !a.expanded["dir"] || len(a.fileRows) < 5 {
		t.Fatalf("+ 未展开全部目录: expanded=%+v rows=%d", a.expanded, len(a.fileRows))
	}
}

// TestKeyboardBranchSectionsExpandCollapseAll 命令面板可全部展开/折叠分支分组。
func TestKeyboardBranchSectionsExpandCollapseAll(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.collapsed = map[string]bool{"branches": true, "remote": true}
	cmds := openPaletteSearch(a, "branch sections expand")
	if len(cmds) == 0 {
		t.Fatal("命令面板缺少“分支区：全部展开分组”")
	}
	a.runPaletteCommand(cmds[0])
	for _, sec := range []string{"projects", "branches", "remote", "tags", "stash"} {
		if a.collapsed[sec] {
			t.Fatalf("%s 分组仍折叠", sec)
		}
	}

	cmds = openPaletteSearch(a, "branch sections collapse")
	if len(cmds) == 0 {
		t.Fatal("命令面板缺少“分支区：全部折叠分组”")
	}
	a.runPaletteCommand(cmds[0])
	for _, sec := range []string{"projects", "branches", "remote", "tags", "stash"} {
		if !a.collapsed[sec] {
			t.Fatalf("%s 分组未折叠", sec)
		}
	}
}

// TestKeyboardLayoutAdjustmentAndReset 命令面板“调整布局…”等价分隔线拖动与双击复位。
func TestKeyboardLayoutAdjustmentAndReset(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 140, Height: 46})
	a.commands = []commandEntry{{line: "git status"}}

	// 纯键盘从 Ctrl+P 搜索并进入调整布局菜单。
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlP})
	pressRunes(a, "adjust layout")
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatalf("调整布局命令未打开选择菜单: %+v", a.modal)
	}
	menu := a.modal.choices
	a.modal = nil
	for _, want := range []string{
		"重置默认布局", "加宽左栏", "收窄左栏",
		"增高提交区", "降低提交区", "加宽文件列", "收窄文件列",
		"增高项目区", "降低项目区", "增高分支区", "降低分支区",
		"增高命令区", "降低命令区",
	} {
		if choiceByContains(menu, want) == nil {
			t.Fatalf("调整布局菜单缺少 %q: %+v", want, menu)
		}
	}
	act := func(label string) {
		t.Helper()
		c := choiceByContains(menu, label)
		if c == nil || c.action == nil {
			t.Fatalf("菜单项 %q 不可执行", label)
		}
		c.action(a)
	}

	l0 := a.panelLayout()
	act("加宽左栏")
	if got := a.panelLayout().leftW; got != l0.leftW+2 {
		t.Fatalf("加宽左栏 = %d，期望 %d", got, l0.leftW+2)
	}
	act("收窄左栏")
	if got := a.panelLayout().leftW; got != l0.leftW {
		t.Fatalf("收窄左栏 = %d，期望 %d", got, l0.leftW)
	}
	act("增高提交区")
	if got := a.panelLayout().rightTopH; got != l0.rightTopH+2 {
		t.Fatalf("增高提交区 = %d，期望 %d", got, l0.rightTopH+2)
	}
	act("降低提交区")
	if got := a.panelLayout().rightTopH; got != l0.rightTopH {
		t.Fatalf("降低提交区 = %d，期望 %d", got, l0.rightTopH)
	}
	baseDrawer := a.drawerSplit(l0.rightW)
	act("加宽文件列")
	if got := a.drawerSplit(a.panelLayout().rightW); got != baseDrawer+2 {
		t.Fatalf("加宽文件列 = %d，期望 %d", got, baseDrawer+2)
	}
	act("收窄文件列")
	if got := a.drawerSplit(a.panelLayout().rightW); got != baseDrawer {
		t.Fatalf("收窄文件列 = %d，期望 %d", got, baseDrawer)
	}
	act("增高项目区")
	if got := a.panelLayout().projH; got != l0.projH+2 {
		t.Fatalf("增高项目区 = %d，期望 %d", got, l0.projH+2)
	}
	act("降低项目区")
	if got := a.panelLayout().projH; got != l0.projH {
		t.Fatalf("降低项目区未复原")
	}
	act("增高分支区")
	if got := a.panelLayout().leftTopH; got != l0.leftTopH+2 {
		t.Fatalf("增高分支区 = %d，期望 %d", got, l0.leftTopH+2)
	}
	act("降低分支区")
	if got := a.panelLayout().leftTopH; got != l0.leftTopH {
		t.Fatalf("降低分支区未复原")
	}
	act("增高命令区")
	if got := a.panelLayout().cmdH; got != l0.cmdH+2 {
		t.Fatalf("增高命令区 = %d，期望 %d", got, l0.cmdH+2)
	}
	act("降低命令区")
	if got := a.panelLayout().cmdH; got != l0.cmdH {
		t.Fatalf("降低命令区未复原")
	}
	act("加宽左栏")
	act("重置默认布局")
	if a.leftW != 0 || a.leftTopH != 0 || a.leftMidH != 0 || a.rightTopH != 0 || a.projectH != 0 || a.cmdH != 0 || a.drawerLeftW != 0 {
		t.Fatalf("重置默认布局后仍有手动尺寸: left=%d leftTop=%d rightTop=%d project=%d cmd=%d drawer=%d",
			a.leftW, a.leftTopH, a.rightTopH, a.projectH, a.cmdH, a.drawerLeftW)
	}
}

// TestKeyboardProjectSwitchPicker 命令面板“切换项目…”列出已有项目并可用键盘切换。
func TestKeyboardProjectSwitchPicker(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	a.SetProjects([]string{dirA, dirB}, dirA)
	a.currentPath = cleanProjectPath(dirA)
	a.currentProjectPath = cleanProjectPath(dirA)
	next := &fakeSvc{status: git.Status{Branch: "dev"}}
	a.openRepo = func(string) (git.Service, error) { return next, nil }

	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlP})
	pressRunes(a, "project switch")
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal == nil || a.modal.kind != modalChoice || !strings.Contains(a.modal.title, "切换项目") {
		t.Fatalf("切换项目命令未打开项目选择列表: %+v", a.modal)
	}
	idx := -1
	for i, c := range a.modal.choices {
		if strings.Contains(c.label, filepath.Base(cleanProjectPath(dirB))) {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("项目选择列表缺少目标项目: %+v", a.modal.choices)
	}
	for i := 0; i < idx; i++ {
		pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal != nil {
		t.Fatalf("选择项目后弹窗未关闭: %+v", a.modal)
	}
	if a.svc != next {
		t.Fatal("键盘选择项目未执行切换")
	}
}

// TestKeyboardBuiltinProjectPicker 内置目录选择器可完全用键盘打开、进入子目录/上级并添加项目。
func TestKeyboardBuiltinProjectPicker(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	a.openRepo = func(p string) (git.Service, error) { return &fakeSvc{root: p}, nil }

	// 从命令面板进入内置目录选择器。
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlP})
	pressRunes(a, "add project builtin")
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal == nil || a.modal.kind != modalDirPicker {
		t.Fatalf("命令面板未打开内置目录选择器: %+v", a.modal)
	}
	a.loadProjectDir(dir)

	// 下移到子目录并用 Enter 进入。
	pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
	pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal == nil || a.modal.dir != cleanProjectPath(sub) {
		t.Fatalf("键盘 Enter 未进入子目录: %+v", a.modal)
	}
	// 左键等价：← 返回上级。
	pressKey(a, tea.KeyMsg{Type: tea.KeyLeft})
	if a.modal == nil || a.modal.dir != cleanProjectPath(dir) {
		t.Fatalf("键盘 ← 未返回上级: %+v", a.modal)
	}
	// Esc 关闭。
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.modal != nil {
		t.Fatal("Esc 未关闭目录选择器")
	}
	// 再次打开并用 s 选择当前目录添加项目。
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlP})
	pressRunes(a, "add project builtin")
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	a.loadProjectDir(dir)
	pressKey(a, keyRunes("s"))
	if a.modal != nil {
		t.Fatalf("s 选择当前目录后弹窗未关闭: %+v", a.modal)
	}
	if a.projectIndex(cleanProjectPath(dir)) < 0 {
		t.Fatalf("键盘选择目录未添加项目: %+v", a.projects)
	}
}

// TestKeyboardPaneMenusAndDialogs 所有区域的上下文/整体菜单和各类弹窗都有键盘路径。
func TestKeyboardPaneMenusAndDialogs(t *testing.T) {
	i18n.Set("zh")
	// 各区域 b 菜单均可用键盘打开。
	t.Run("pane-b-menus", func(t *testing.T) {
		a, _ := newFakeApp(t)
		a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		a.filesOwner = "work"
		a.setFiles([]fileEntry{{path: "a.txt", status: "M"}})
		a.fileSel = 0
		if len(a.sideItems) == 0 {
			t.Fatal("测试夹具缺少分支条目")
		}
		a.pane = PaneBranches
		a.sideSel = 0
		a.sideSelKey = a.sideItems[0].key

		cases := []struct {
			pane  Pane
			title string
			setup func(*App)
		}{
			{PaneProjects, "项目", nil},
			{PaneBranches, "本地分支", nil},
			{PaneCommits, "提交", func(a *App) { a.graphSel = a.dirtyOffset() }},
			{PaneFiles, "文件", nil},
			{PaneContent, "内容（整体操作）", nil},
			{PaneLog, "命令历史（整体操作）", func(a *App) { a.commands = []commandEntry{{line: "git status"}} }},
			{PaneInfo, "提交信息（整体操作）", nil},
		}
		for _, tc := range cases {
			a.pane = tc.pane
			if tc.setup != nil {
				tc.setup(a)
			}
			pressKey(a, keyRunes("b"))
			if a.modal == nil || a.modal.kind != modalChoice {
				t.Fatalf("pane %v: b 未打开菜单: %+v", tc.pane, a.modal)
			}
			if !strings.Contains(a.modal.title, tc.title) {
				t.Fatalf("pane %v: 菜单标题 = %q，期望包含 %q", tc.pane, a.modal.title, tc.title)
			}
			a.modal = nil
		}
	})

	t.Run("confirm", func(t *testing.T) {
		a, _ := newFakeApp(t)
		confirmed := false
		a.confirm("确认", "正文", "git x", false, func(a *App) tea.Cmd { confirmed = true; return nil })
		pressKey(a, keyRunes("n"))
		if a.modal != nil || confirmed {
			t.Fatal("n 应取消确认弹窗")
		}
		a.confirm("确认", "正文", "git x", false, func(a *App) tea.Cmd { confirmed = true; return nil })
		pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
		if a.modal != nil || !confirmed {
			t.Fatal("Enter 应确认弹窗")
		}
	})

	t.Run("choice", func(t *testing.T) {
		a, _ := newFakeApp(t)
		picked := 0
		a.choose("选择", []choice{
			{label: "one", action: func(a *App) tea.Cmd { picked = 1; return nil }},
			{label: "two", action: func(a *App) tea.Cmd { picked = 2; return nil }},
		})
		pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
		pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
		if picked != 2 || a.modal != nil {
			t.Fatalf("方向键+Enter 选择结果 = %d modal=%+v", picked, a.modal)
		}
		a.choose("选择", []choice{
			{label: "one", action: func(a *App) tea.Cmd { picked = 11; return nil }},
			{label: "two", action: func(a *App) tea.Cmd { picked = 12; return nil }},
		})
		pressKey(a, keyRunes("1"))
		if picked != 11 || a.modal != nil {
			t.Fatalf("数字键选择结果 = %d modal=%+v", picked, a.modal)
		}
		a.choose("选择", []choice{{label: "one"}})
		pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
		if a.modal != nil {
			t.Fatal("Esc 未关闭选择菜单")
		}
	})

	t.Run("input", func(t *testing.T) {
		a, _ := newFakeApp(t)
		got := ""
		a.prompt("输入", "p", "", func(a *App, v string) tea.Cmd { got = v; return nil })
		pressRunes(a, "abc")
		pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
		if got != "abc" || a.modal != nil {
			t.Fatalf("输入弹窗 Enter 结果 = %q modal=%+v", got, a.modal)
		}
		a.prompt("输入", "p", "", nil)
		pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
		if a.modal != nil {
			t.Fatal("输入弹窗 Esc 未关闭")
		}
	})

	t.Run("text", func(t *testing.T) {
		a, _ := newFakeApp(t)
		got := ""
		a.promptText("提交信息", "", "", func(a *App, v string) tea.Cmd { got = v; return nil })
		pressRunes(a, "msg")
		pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlS})
		if got != "msg" || a.modal != nil {
			t.Fatalf("多行弹窗 Ctrl+S 结果 = %q modal=%+v", got, a.modal)
		}
	})

	t.Run("worktree-dialog", func(t *testing.T) {
		a, _ := newFakeApp(t)
		a.openRepo = func(p string) (git.Service, error) { return &fakeSvc{root: p}, nil }
		a.newWorktreePrompt(projectEntry{Name: "demo", Path: t.TempDir()})
		pressKey(a, tea.KeyMsg{Type: tea.KeyTab})
		if a.modal.input.Focused() {
			t.Fatal("Tab 未切换到第二个输入框")
		}
		pressKey(a, keyRunes("x"))
		cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlS})
		if a.modal != nil || cmd == nil {
			t.Fatalf("worktree 弹窗 Ctrl+S 未提交: modal=%+v cmd=%v", a.modal, cmd != nil)
		}
	})

	t.Run("tag-dialog", func(t *testing.T) {
		a, _ := newFakeApp(t)
		a.tagPrompt(&a.commits[0])
		pressRunes(a, "v1.2")
		cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlS})
		if a.modal != nil || cmd == nil {
			t.Fatalf("标签弹窗 Ctrl+S 未提交: modal=%+v cmd=%v", a.modal, cmd != nil)
		}
	})
}

// TestKeyboardOverlaysAndSearch 浮层、搜索、命令面板与导航键均有键盘路径。
func TestKeyboardOverlaysAndSearch(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)

	// 帮助页
	pressKey(a, keyRunes("?"))
	if a.overlay != overlayHelp {
		t.Fatal("? 未打开帮助")
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.overlay != overlayNone {
		t.Fatal("Esc 未关闭帮助")
	}

	// 命令输出页
	pressKey(a, keyRunes("L"))
	if a.overlay != overlayLog {
		t.Fatal("L 未打开命令输出")
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnd})
	pressKey(a, keyRunes("L"))
	if a.overlay != overlayNone {
		t.Fatal("L 未关闭命令输出")
	}

	// 详情页滚动与关闭
	a.overlay = overlayDetail
	a.detail.lines = []string{"line 1", "line 2", "line 3"}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEnd})
	pressKey(a, keyRunes("q"))
	if a.overlay != overlayNone {
		t.Fatal("q 未关闭详情页")
	}

	// 行内搜索
	pressKey(a, keyRunes("/"))
	if !a.searchActive {
		t.Fatal("/ 未激活行内搜索")
	}
	pressRunes(a, "audio")
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.searchActive || a.filter != "" {
		t.Fatal("Esc 未退出搜索")
	}

	// Tab / Shift+Tab 与 Alt+方向键切区
	a.pane = PaneProjects
	pressKey(a, tea.KeyMsg{Type: tea.KeyTab})
	if a.pane != PaneBranches {
		t.Fatalf("Tab 后 pane=%v", a.pane)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyShiftTab})
	if a.pane != PaneProjects {
		t.Fatalf("Shift+Tab 后 pane=%v", a.pane)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyRight, Alt: true})
	if a.pane == PaneProjects {
		t.Fatal("Alt+Right 未按空间切区")
	}
}

// TestKeyboardGlobalShortcutEntries 所有全局快捷键都能触发对应入口（不发送鼠标事件）。
func TestKeyboardGlobalShortcutEntries(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	// 输入类弹窗
	pressKey(a, keyRunes(":"))
	if a.modal == nil || a.modal.kind != modalInput || !strings.Contains(a.modal.title, "git 命令") {
		t.Fatalf(": 未打开 git 命令输入框: %+v", a.modal)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})

	// 提交与 amend 弹窗
	pressKey(a, keyRunes("c"))
	if a.modal == nil || a.modal.kind != modalText {
		t.Fatalf("c 未打开提交信息框: %+v", a.modal)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	pressKey(a, keyRunes("A"))
	if a.modal == nil || a.modal.kind != modalText {
		t.Fatalf("A 未打开 amend 信息框: %+v", a.modal)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})

	// stash 输入框
	pressKey(a, keyRunes("z"))
	if a.modal == nil || a.modal.kind != modalInput {
		t.Fatalf("z 未打开 stash 信息框: %+v", a.modal)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})

	// 分支筛选与主题选择
	pressKey(a, keyRunes("v"))
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatalf("v 未打开分支筛选: %+v", a.modal)
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	before := a.themeName
	pressKey(a, keyRunes("T"))
	if a.themeName == before {
		t.Fatal("T 未切换主题")
	}

	// 分组跳转
	for _, k := range []string{"1", "2", "3", "5"} {
		a.pane = PaneProjects
		pressKey(a, keyRunes(k))
		if k == "5" && a.pane != PaneFiles {
			t.Fatalf("5 未进入文件区: %v", a.pane)
		}
		if k != "5" && a.pane != PaneBranches {
			t.Fatalf("%s 未跳到分支/分组区: %v", k, a.pane)
		}
	}

	// 命令面板
	pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlP})
	if a.modal == nil || a.modal.kind != modalCommand {
		t.Fatal("Ctrl+P 未打开命令面板")
	}
	pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if a.modal != nil {
		t.Fatal("Esc 未关闭命令面板")
	}

	// 刷新、退出
	if cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyF5}); cmd == nil {
		t.Fatal("F5 未触发刷新")
	}
	if cmd := pressKey(a, keyRunes("q")); cmd == nil {
		t.Fatal("q 未返回退出命令")
	}
}

// TestKeyboardOperationEntriesNoMouse 代表性 Git 操作的快捷键入口无需鼠标即可到达。
func TestKeyboardOperationEntriesNoMouse(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	// 提交区动作
	a.pane = PaneCommits
	a.graphSel = a.dirtyOffset()
	pressKey(a, keyRunes("t"))
	if a.modal == nil || a.modal.kind != modalTag {
		t.Fatalf("t 未打开标签弹窗: %+v", a.modal)
	}
	a.modal = nil
	pressKey(a, keyRunes("n"))
	if a.modal == nil || a.modal.kind != modalInput {
		t.Fatalf("n 未打开新分支输入框: %+v", a.modal)
	}
	a.modal = nil
	pressKey(a, keyRunes("C"))
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatalf("C 未打开 cherry-pick 确认: %+v", a.modal)
	}
	a.modal = nil
	pressKey(a, keyRunes("V"))
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatalf("V 未打开 revert 确认: %+v", a.modal)
	}
	a.modal = nil
	pressKey(a, keyRunes("X"))
	if a.modal == nil || a.modal.kind != modalChoice || len(a.modal.choices) != 3 {
		t.Fatalf("X 未打开重置菜单: %+v", a.modal)
	}
	a.modal = nil
	if cmd := pressKey(a, keyRunes("y")); cmd == nil {
		t.Fatal("y 未复制提交 sha")
	}

	// 分支区动作
	if len(a.sideItems) == 0 {
		t.Fatal("测试夹具缺少分支")
	}
	a.pane = PaneBranches
	a.sideSel = 0
	a.sideSelKey = a.sideItems[0].key
	for _, k := range []string{"r", "m", "B", "n"} {
		a.modal = nil
		a.pane = PaneBranches
		pressKey(a, keyRunes(k))
		if a.modal == nil {
			t.Fatalf("分支区 %s 未触发弹窗", k)
		}
		a.modal = nil
	}
	// 删除/强制删除入口
	nonHead := -1
	for i, it := range a.sideItems {
		if it.kind == sideBranch && !it.ref.Head {
			nonHead = i
			break
		}
	}
	if nonHead < 0 {
		t.Fatal("测试夹具缺少非当前分支")
	}
	a.sideSel = nonHead
	a.sideSelKey = a.sideItems[nonHead].key
	pressKey(a, keyRunes("d"))
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatalf("d 未打开删除分支确认: %+v", a.modal)
	}
	a.modal = nil
	pressKey(a, keyRunes("D"))
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatalf("D 未打开强制删除分支确认: %+v", a.modal)
	}
	a.modal = nil

	// 文件区工作区动作
	a.pane = PaneFiles
	a.filesOwner = "work"
	a.setFiles([]fileEntry{{path: "a.txt", status: "M"}, {path: "new.txt", status: "?", untracked: true}})
	a.fileSel = 0
	if cmd := pressKey(a, keyRunes(" ")); cmd == nil {
		t.Fatal("Space 未触发暂存文件")
	}
	a.busy = false
	if cmd := pressKey(a, keyRunes("a")); cmd == nil {
		t.Fatal("a 未触发全部暂存")
	}
	a.busy = false
	if cmd := pressKey(a, keyRunes("u")); cmd == nil {
		t.Fatal("u 未触发全部取消暂存")
	}
	a.busy = false
	pressKey(a, keyRunes("d"))
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatalf("d 未打开丢弃文件确认: %+v", a.modal)
	}
	a.modal = nil
	pressKey(a, keyRunes("D"))
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatalf("D 未打开全部丢弃确认: %+v", a.modal)
	}
	a.modal = nil

	// 命令面板布局入口本身
	a.openCommandPalette()
	pressRunes(a, "adjust layout")
	if len(a.filteredPalette()) == 0 {
		t.Fatal("命令面板缺少调整布局入口")
	}
	a.modal = nil
}
