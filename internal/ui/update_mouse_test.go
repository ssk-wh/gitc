package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
)

func TestIsDoubleClick(t *testing.T) {
	a := &App{}
	if a.isDoubleClick("row:1") {
		t.Fatal("first click must not be a double click")
	}
	if !a.isDoubleClick("row:1") {
		t.Fatal("immediate second click on same key should be a double click")
	}
	if a.isDoubleClick("row:2") {
		t.Fatal("different key must not be a double click")
	}
	a.lastClick = time.Now().Add(-time.Second)
	if a.isDoubleClick("row:1") {
		t.Fatal("stale click must not be a double click")
	}
}

func TestHandleSearchKeyEscAndEmptyEnter(t *testing.T) {
	a := &App{searchActive: true, filter: "dirty", searchInput: newTextInput("")}
	a.searchInput.SetValue("dirty")
	_, cmd := a.handleSearchKey(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil || a.searchActive || a.filter != "" {
		t.Fatalf("esc: cmd=%v active=%v filter=%q", cmd, a.searchActive, a.filter)
	}

	b := &App{searchActive: true, searchInput: newTextInput("")}
	b.searchInput.SetValue("   ")
	_, cmd = b.handleSearchKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || b.searchActive || b.filter != "" {
		t.Fatalf("empty enter: cmd=%v active=%v filter=%q", cmd, b.searchActive, b.filter)
	}
}

func TestHandleSearchKeyCtrlCQuits(t *testing.T) {
	a := &App{searchActive: true, searchInput: newTextInput("")}
	_, cmd := a.handleSearchKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c should return quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("ctrl+c cmd = %T, want tea.QuitMsg", cmd())
	}
}

// TestFileAndChangesHoverOnlyHighlights 文件列与改动区鼠标悬停只做视觉高亮，
// 不改变 fileSel/changeSel 选中项；选中切换仍由点击或方向键完成。
func TestFileAndChangesHoverOnlyHighlights(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 50})
	a.filesOwner = "work"
	a.setFiles([]fileEntry{{path: "a.txt", status: "M"}, {path: "b.txt", status: "A"}})
	a.pane = PaneFiles
	a.fileSel = 0
	if len(a.fileRows) < 2 {
		t.Fatalf("文件行数不足: %d", len(a.fileRows))
	}
	box, ok := a.paneBoxOf(PaneFiles)
	if !ok || box.h < 3 {
		t.Fatalf("文件区坐标异常: ok=%v box=%+v", ok, box)
	}
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: box.x + 2, Y: box.y + 1 + 1})
	if a.fileSel != 0 {
		t.Fatalf("文件区 hover 改变了选中: %d", a.fileSel)
	}
	if a.hoverFile != 1 {
		t.Fatalf("hoverFile = %d，期望 1", a.hoverFile)
	}
	plainViewHover := func() string {
		return a.viewFilesPanel(40, 8)
	}
	a.hoverFile = -1
	noHover := plainViewHover()
	a.hoverFile = 1
	withHover := plainViewHover()
	if noHover == withHover {
		t.Fatal("文件区悬停未渲染视觉高亮")
	}
	// 方向键仍然正常切换选中。
	a.pane = PaneFiles
	a.Update(tea.KeyMsg{Type: tea.KeyDown})
	if a.fileSel != 1 {
		t.Fatalf("方向键未切换文件选中: %d", a.fileSel)
	}
	a.fileSel = 0

	// 改动区（treeLines 同样支持 hover 行背景高亮，选中行优先）。
	a.status.Unstaged = []git.FileChange{
		{Path: "u1.txt", X: '.', Y: 'M'},
		{Path: "u2.txt", X: '.', Y: 'M'},
	}
	a.rebuildChanges()
	if len(a.changesRows) < 2 {
		t.Fatalf("改动区行数不足: %d", len(a.changesRows))
	}
	a.changeSel = 0
	noChangeHover := a.viewChangesPanel(40, 8)
	a.hoverChange = 1
	withChangeHover := a.viewChangesPanel(40, 8)
	if noChangeHover == withChangeHover {
		t.Fatal("改动区悬停未渲染视觉高亮")
	}
	if a.changeSel != 0 {
		t.Fatalf("改动区悬停渲染改变了选中: %d", a.changeSel)
	}
	// 离开列表后清除文件区悬停。
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: 0, Y: 0})
	if a.hoverFile != -1 || a.hoverChange != -1 {
		t.Fatalf("离开列表后悬停未清除: file=%d change=%d", a.hoverFile, a.hoverChange)
	}
}
