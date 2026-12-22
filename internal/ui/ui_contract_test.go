package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// TestChooseWithNoChoicesDoesNotOpenMenu 没有选项的菜单绝不弹出空菜单。
func TestChooseWithNoChoicesDoesNotOpenMenu(t *testing.T) {
	a, _ := newFakeApp(t)
	a.choose("空菜单", nil)
	if a.modal != nil {
		t.Fatalf("nil 选项不应弹出菜单: %+v", a.modal)
	}
	a.choose("空菜单", []choice{})
	if a.modal != nil {
		t.Fatalf("空选项不应弹出菜单: %+v", a.modal)
	}
	a.choose("有选项", []choice{{label: "a"}})
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatal("有选项时应正常弹出选择菜单")
	}
}

// TestWideLayoutPaneRegions 固定宽屏七区布局：左栏项目/分支/提交信息，右栏提交/文件|内容/命令日志。
func TestWideLayoutPaneRegions(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	a.commands = nil
	boxes := map[Pane]paneBox{}
	for _, b := range a.paneBoxes() {
		boxes[b.pane] = b
	}
	for _, p := range []Pane{PaneProjects, PaneBranches, PaneInfo, PaneCommits, PaneFiles, PaneContent} {
		if _, ok := boxes[p]; !ok {
			t.Fatalf("宽屏缺少区域 %v: %+v", p, boxes)
		}
	}
	if _, ok := boxes[PaneLog]; ok {
		t.Fatal("命令历史为空时不应显示命令日志区")
	}
	proj, br, info := boxes[PaneProjects], boxes[PaneBranches], boxes[PaneInfo]
	if !(proj.y < br.y && br.y < info.y) || proj.x != br.x || br.x != info.x {
		t.Fatalf("左栏顺序应为 项目→分支→提交信息: proj=%+v br=%+v info=%+v", proj, br, info)
	}
	commits, files, content := boxes[PaneCommits], boxes[PaneFiles], boxes[PaneContent]
	if !(commits.x > proj.x) || !(files.y > commits.y) || files.y != content.y || !(content.x > files.x) {
		t.Fatalf("右栏布局应为 提交→文件|内容: commits=%+v files=%+v content=%+v", commits, files, content)
	}
	// 有命令历史后日志区出现在右侧最下方。
	a.commands = []commandEntry{{line: "git status"}}
	boxes = map[Pane]paneBox{}
	for _, b := range a.paneBoxes() {
		boxes[b.pane] = b
	}
	log, ok := boxes[PaneLog]
	if !ok {
		t.Fatal("有命令历史时应显示命令日志区")
	}
	if log.y <= files.y || log.x != commits.x {
		t.Fatalf("命令日志区应位于右侧最下方: log=%+v commits=%+v", log, commits)
	}
	// 窄屏只显示当前焦点区域。
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	a.pane = PaneCommits
	narrow := a.paneBoxes()
	if len(narrow) != 1 || narrow[0].pane != PaneCommits || narrow[0].w != a.width {
		t.Fatalf("窄屏应为单面板: %+v", narrow)
	}
}

// TestEmptyChoicesGuardUsedByMenus 空菜单保护在真实菜单入口生效（i18n 切换不影响）。
func TestEmptyChoicesGuardUsedByMenus(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.pane = PaneBranches
	a.sideItems = nil
	a.openContextMenu()
	if a.modal != nil {
		t.Fatalf("无选中分支时不应弹出空菜单: %+v", a.modal)
	}
}
