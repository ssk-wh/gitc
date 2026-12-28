package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/config"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/workspace"
)

// TestRowHoverColorFollowsThemeSelection 各主题的悬停背景由主题选中色按固定透明度叠到
// 窗口底色上推导，既与主题同色相，又弱于选中态。
func TestRowHoverColorFollowsThemeSelection(t *testing.T) {
	t.Cleanup(func() { applyTheme(defaultTheme()) })
	for _, name := range ThemeOrder {
		th, ok := builtinTheme(name)
		if !ok {
			t.Fatalf("内置主题 %q 未注册", name)
		}
		applyTheme(th)
		wantLight := blendHex(th.Selection.Light, rowHoverBaseLight, 0.14)
		wantDark := blendHex(th.Selection.Dark, rowHoverBaseDark, 0.20)
		if colorRowBg.Light.TrueColor != wantLight || colorRowBg.Dark.TrueColor != wantDark {
			t.Errorf("%s 悬停真彩色 = {%s %s}，期望 {%s %s}", name, colorRowBg.Light.TrueColor, colorRowBg.Dark.TrueColor, wantLight, wantDark)
		}
		for _, c := range []lipgloss.CompleteColor{colorRowBg.Light, colorRowBg.Dark} {
			if c.ANSI256 == "" || c.ANSI == "" {
				t.Errorf("%s 悬停色缺少 ANSI256/ANSI 显式档位: %+v", name, c)
			}
		}
		if colorRowBg.Light.TrueColor == rowHoverBaseLight || colorRowBg.Dark.TrueColor == rowHoverBaseDark {
			t.Errorf("%s 悬停色与底色相同，无法辨识: %+v", name, colorRowBg)
		}
		if colorRowBg.Light.TrueColor == th.Selection.Light || colorRowBg.Dark.TrueColor == th.Selection.Dark {
			t.Errorf("%s 悬停色与选中色相同，层级混淆: %+v", name, colorRowBg)
		}
	}
	applyTheme(defaultTheme())
	if colorRowBg.Light.TrueColor != "#e3e7f4" || colorRowBg.Dark.TrueColor != "#34384b" {
		t.Errorf("default 悬停真彩色 = {%s %s}，期望 #e3e7f4/#34384b", colorRowBg.Light.TrueColor, colorRowBg.Dark.TrueColor)
	}
	if colorRowBg.Dark.ANSI256 != "237" || colorRowBg.Light.ANSI256 != "254" {
		t.Errorf("default 悬停 ANSI256 档位 = {%s %s}，期望 254/237", colorRowBg.Light.ANSI256, colorRowBg.Dark.ANSI256)
	}
}

// TestPageUpDownSelectionAllListPanes 各列表面板支持 PageUp/PageDown 切换选中项，
// 步长为可视高度的一半，并正确夹在边界内。
func TestPageUpDownSelectionAllListPanes(t *testing.T) {
	// 文件列
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	var files []fileEntry
	for i := 0; i < 30; i++ {
		files = append(files, fileEntry{path: string(rune('a'+i%26)) + ".txt", status: "M"})
	}
	a.filesOwner = "work"
	a.setFiles(files)
	a.pane = PaneFiles
	a.fileSel = 0
	step := a.fileViewHeight() / 2
	if step < 1 {
		t.Fatalf("文件区可视高度过小: %d", a.fileViewHeight())
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	want := step
	if want >= len(a.fileRows) {
		want = len(a.fileRows) - 1
	}
	if a.fileSel != want {
		t.Fatalf("文件区 PageDown 选中 = %d，期望 %d", a.fileSel, want)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if a.fileSel != 0 {
		t.Fatalf("文件区 PageUp 选中 = %d，期望 0", a.fileSel)
	}

	// 分支区
	a.pane = PaneBranches
	a.sideSel = 0
	a.ensureSideVisible()
	bstep := a.branchViewHeight() / 2
	if bstep < 1 {
		t.Fatalf("分支区可视高度过小: %d", a.branchViewHeight())
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	bwant := bstep
	if bwant >= len(a.sideItems) {
		bwant = len(a.sideItems) - 1
	}
	if a.sideSel != bwant {
		t.Fatalf("分支区 PageDown 选中 = %d，期望 %d", a.sideSel, bwant)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if a.sideSel != 0 {
		t.Fatalf("分支区 PageUp 选中 = %d，期望 0", a.sideSel)
	}

	// 提交区
	a.pane = PaneCommits
	a.graphSel = 0
	cstep := a.commitViewHeight() / 2
	if cstep < 1 {
		t.Fatalf("提交区可视高度过小: %d", a.commitViewHeight())
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	cwant := cstep
	if cwant >= a.totalRows() {
		cwant = a.totalRows() - 1
	}
	if a.graphSel != cwant {
		t.Fatalf("提交区 PageDown 选中 = %d，期望 %d", a.graphSel, cwant)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if a.graphSel != 0 {
		t.Fatalf("提交区 PageUp 选中 = %d，期望 0", a.graphSel)
	}

	// 项目区（多项目）
	isolateConfig(t)
	base := t.TempDir()
	var dirs []string
	for i := 0; i < 10; i++ {
		d := filepath.Join(base, "P"+string(rune('A'+i)))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, d)
	}
	if err := workspace.Write(dirs[0], workspace.File{Version: 1, Projects: dirs}); err != nil {
		t.Fatal(err)
	}
	f := &fakeSvc{root: dirs[0], refs: selectionRefs(), status: git.Status{Branch: "main"}}
	p := New(f)
	p.SetConfig(config.File{})
	p.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	pump(t, p, p.refreshCmd(false))
	rows := p.projectRows()
	if len(rows) < 3 {
		t.Fatalf("项目行数不足: %d", len(rows))
	}
	p.pane = PaneProjects
	p.projectSel = 0
	p.projectOff = 0
	stepP := p.projectViewHeight() / 2
	if stepP < 1 {
		t.Fatalf("项目区可视高度过小: %d", p.projectViewHeight())
	}
	p.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	wantP := stepP
	if wantP >= len(rows) {
		wantP = len(rows) - 1
	}
	if p.projectSel != wantP {
		t.Fatalf("项目区 PageDown 选中 = %d，期望 %d", p.projectSel, wantP)
	}
	p.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if p.projectSel != 0 {
		t.Fatalf("项目区 PageUp 选中 = %d，期望 0", p.projectSel)
	}
	p.Update(tea.KeyMsg{Type: tea.KeyEnd})
	if p.projectSel != len(rows)-1 {
		t.Fatalf("项目区 End 选中 = %d，期望 %d", p.projectSel, len(rows)-1)
	}
	p.Update(tea.KeyMsg{Type: tea.KeyHome})
	if p.projectSel != 0 {
		t.Fatalf("项目区 Home 选中 = %d，期望 0", p.projectSel)
	}
}

// TestInfoScrollKeysDoNotMoveCommitSelection 提交信息区滚动按键（含 PageUp/PageDown/Home/End）
// 只滚动信息面板，不改变提交区选中项。
func TestInfoScrollKeysDoNotMoveCommitSelection(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	a.pane = PaneInfo
	a.graphSel = 1
	a.selHash = ""
	for _, k := range []tea.KeyType{tea.KeyPgDown, tea.KeyPgUp, tea.KeyEnd, tea.KeyHome} {
		a.Update(tea.KeyMsg{Type: k})
		if a.graphSel != 1 {
			t.Fatalf("提交信息区按键 %v 改变了提交选中: %d", k, a.graphSel)
		}
	}
	if a.infoOff != 0 {
		t.Fatalf("提交信息区 Home 后 offset = %d，期望 0", a.infoOff)
	}
}

// TestChoiceMenuSupportsPageUpPageDown 选择菜单支持 PageUp/PageDown 按可视页翻页，
// 键盘翻页会清除鼠标 hover 高亮。
func TestChoiceMenuSupportsPageUpPageDown(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
	var choices []choice
	for i := 0; i < 25; i++ {
		choices = append(choices, choice{label: "item"})
	}
	a.choose("测试菜单", choices)
	rows := a.choiceVisibleRows()
	if rows < 2 {
		t.Fatalf("菜单可视行数过小: %d", rows)
	}
	a.modal.hover = 2
	a.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if a.modal.sel != rows {
		t.Fatalf("选择菜单 PageDown 后 sel = %d，期望 %d", a.modal.sel, rows)
	}
	if a.modal.hover != -1 {
		t.Fatalf("选择菜单键盘翻页后 hover 未清除: %d", a.modal.hover)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if a.modal.sel != rows*2 {
		t.Fatalf("选择菜单第二次 PageDown 后 sel = %d，期望 %d", a.modal.sel, rows*2)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if a.modal.sel != rows {
		t.Fatalf("选择菜单 PageUp 后 sel = %d，期望 %d", a.modal.sel, rows)
	}
	a.modal.sel = 24
	a.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if a.modal.sel != 24 {
		t.Fatalf("选择菜单末尾 PageDown 越界: %d", a.modal.sel)
	}
}

// TestOverlayBoxWideCharAtBoundaryKeepsRightColumnsAligned 浮层边界切在中文宽字符
// 中间时，右侧内容必须仍落在原显示列上，不能被整体推右一列。
func TestOverlayBoxWideCharAtBoundaryKeepsRightColumnsAligned(t *testing.T) {
	for _, tc := range []struct {
		name         string
		base         string
		x            int
		box          string
		wantRight    string
		wantRightCol int
	}{
		// 列：a0 b1 c2 d3 e4 一5-6 二7-8 三9-10 四11-12 五13-14；右边界 10 切在三(9-10)中间。
		{"右边界落在宽字符中间", "abcde一二三四五", 5, "[BOX]", "四五", 11},
		// 列：汉0-1(straddle x=1) 字2-3 a4 b5 c6 后7-8 缀9-10；右边界 6 落在 c 后。
		{"左边界落在宽字符中间", "汉字abc后缀", 1, "[BOX]", "c后缀", 6},
		// 列：汉0-1(straddle x=1) 字2-3 a4 b5 c6 汉7-8(straddle right=8) 字9-10 尾11-12；box 宽 7。
		{"左右边界都落在宽字符中间", "汉字abc汉字尾", 1, "1234567", "字尾", 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := ansi.Strip(overlayBox(tc.base, []string{tc.box}, tc.x, 0, 40))
			idx := strings.Index(out, tc.wantRight)
			if idx < 0 {
				t.Fatalf("右侧内容缺失: out=%q want=%q", out, tc.wantRight)
			}
			gotCol := strWidth(out[:idx])
			if gotCol != tc.wantRightCol {
				t.Fatalf("右侧起始列 = %d，期望 %d: out=%q", gotCol, tc.wantRightCol, out)
			}
		})
	}
}
