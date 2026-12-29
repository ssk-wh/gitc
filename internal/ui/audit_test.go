package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/git"
)

func TestAltFocusNavigation(t *testing.T) {
	a, _ := newFakeApp(t)
	a.pane = PaneCommits
	a.altFocus("left")
	if a.pane != PaneBranches {
		t.Errorf("Alt+Left => %v", a.pane)
	}
	a.altFocus("down")
	if a.pane != PaneInfo {
		t.Errorf("Alt+Down 第二次 => %v", a.pane)
	}
	a.altFocus("right")
	if a.pane != PaneFiles {
		t.Errorf("Alt+Right 从 Info => %v", a.pane)
	}
	a.altFocus("up")
	if a.pane != PaneCommits {
		t.Errorf("Alt+Up 从 Files => %v", a.pane)
	}
	a.altFocus("up")
	if a.pane != PaneCommits {
		t.Errorf("Alt+Up 在 Commits 应停留 => %v", a.pane)
	}
}

func TestMenuOutsideClickCloses(t *testing.T) {
	a, _ := newFakeApp(t)
	a.modalAnchorX, a.modalAnchorY = 20, 5
	a.choose("test", []choice{{label: "x"}})
	// 点在菜单框外（左上角）
	a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	if a.modal != nil {
		t.Fatal("点击菜单外应关闭")
	}
}

func TestMenuBorderWidthsEqual(t *testing.T) {
	a, _ := newFakeApp(t)
	a.modalAnchorX, a.modalAnchorY = 10, 4
	a.choose("一个比较长的标题 用于测试边框宽度", []choice{
		{label: "第一项"},
		{label: "第二项很长很长很长很长很长很长很长很长很长很长很长很长"},
		{label: "第三项", desc: "描述"},
	})
	lines, _, _ := a.choiceMenuBox()
	w := strWidth(lines[0])
	for i, l := range lines {
		if strWidth(l) != w {
			t.Errorf("第 %d 行宽度 %d != %d: %q", i, strWidth(l), w, l)
		}
	}
	// 标题右侧必须用横线填充，不能用空格凑宽度（否则标题行会缺横线）。
	top := lines[0]
	if !strings.HasPrefix(top, "╭─ ") || !strings.HasSuffix(top, "─╮") {
		t.Errorf("标题行首尾不符合边框样式: %q", top)
	}
	if mid := strings.TrimSuffix(strings.TrimPrefix(top, "╭─ "), "─╮"); strings.Contains(mid, "  ") {
		t.Errorf("标题行出现空格填充（应为横线）: %q", top)
	}
}

// 带分页信息的菜单标题也不能把边框撑宽。
func TestMenuBorderWidthsEqualPaged(t *testing.T) {
	a, _ := newFakeApp(t)
	choices := make([]choice, 0, 50)
	for i := 0; i < 50; i++ {
		choices = append(choices, choice{label: "选项"})
	}
	a.choose("一个很长很长很长很长很长很长很长的菜单标题用于测试分页", choices)
	lines, _, _ := a.choiceMenuBox()
	if len(lines) < 2 {
		t.Fatal("菜单未渲染")
	}
	w := strWidth(lines[0])
	for i, l := range lines {
		if strWidth(l) != w {
			t.Errorf("第 %d 行宽度 %d != %d: %q", i, strWidth(l), w, l)
		}
	}
	if !strings.Contains(lines[0], "/50") {
		t.Errorf("分页信息缺失: %q", lines[0])
	}
}

func TestInlineInputRenderedInFooter(t *testing.T) {
	a, _ := newFakeApp(t)
	a.prompt("重命名分支", "new-name", "main", nil)
	v := plainView(a)

	if !strings.Contains(v, "重命名分支") {
		t.Errorf("行内输入标题缺失:\n%s", v)
	}
	if !strings.Contains(v, "⏎ 确认") {
		t.Errorf("行内输入提示缺失")
	}
	if strings.Contains(v, "╭─ 重命名") {
		t.Errorf("单行输入不应弹窗:\n%s", v)
	}
}

func TestIMETextIgnored(t *testing.T) {
	a, _ := newFakeApp(t)
	a.pane = PaneCommits
	before := a.graphSel
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("中文输入")})
	if a.graphSel != before {
		t.Errorf("IME 文本不应改变选择")
	}
	if a.toast == "" {
		t.Errorf("应提示输入法注意事项")
	}
}

func TestBranchWheelScrollAudit(t *testing.T) {
	a, _ := newFakeApp(t)
	// 造出超过可视高度的分支列表
	a.sideItems = nil
	for i := 0; i < 60; i++ {
		a.sideItems = append(a.sideItems, sideItem{kind: sideBranch, label: "  b", key: "b", section: "branches"})
	}
	a.sideOff = 0
	a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 2, Y: 5})
	if a.sideOff == 0 {
		t.Error("分支区滚轮应滚动视口")
	}
}

func TestTriPaneAndInfoPanel(t *testing.T) {
	a, _ := newFakeApp(t)
	a.commands = []commandEntry{{at: time.Now(), line: "git status"}}
	a.Update(tea.WindowSizeMsg{Width: 140, Height: 46})
	a.pane = PaneCommits
	a.graphSel = a.dirtyOffset() + 1
	pump(t, a, a.loadFilesForSelection())
	// 文件列表加载会回填 detail.Body，这里在加载后注入长正文验证 INFO 自动换行。
	a.commitBody = "第一段提交正文，包含比较长的中文内容用于验证自动换行是否正确。\n第二段正文。"
	v := plainView(a)
	for _, want := range []string{"分支", "提交信息", "提交", "命令日志"} {
		if !strings.Contains(v, want) {
			t.Errorf("三分区布局缺少 %q:\n%s", want, v)
		}
	}
	if !strings.Contains(v, "第一段提交正文") {
		t.Errorf("提交正文未显示")
	}
}

func TestSevenPaneCycle(t *testing.T) {
	a, _ := newFakeApp(t)
	a.commands = []commandEntry{{at: time.Now(), line: "git status"}}
	a.pane = PaneBranches
	seen := map[Pane]bool{}
	for i := 0; i < 7; i++ {
		seen[a.pane] = true
		a.nextPane(1)
	}
	if len(seen) != 7 {
		t.Errorf("Tab 循环覆盖 %d 个区域，期望 7", len(seen))
	}
	if seen[PaneChanges] {
		t.Error("已移除的改动区不应进入 Tab 循环")
	}
	if !seen[PaneProjects] {
		t.Error("Tab 循环应包含项目区")
	}
}

func TestBranchSortByTipTime(t *testing.T) {
	a, _ := newFakeApp(t)
	a.commits[0].When = time.Now().Add(-10 * time.Minute) // aaaa 最新
	a.commits[1].When = time.Now().Add(-2 * time.Hour)
	a.refs = []git.Ref{
		{Name: "old", Kind: git.RefLocal, Target: "bbbbbbbbbbbb2222"},
		{Name: "new", Kind: git.RefLocal, Target: "aaaaaaaaaaaa1111"},
	}
	a.rebuildSidebar()
	if len(a.sideItems) < 2 || a.sideItems[0].ref.Name != "new" {
		t.Errorf("分支应按 tip 时间倒序: %+v", a.sideItems)
	}
}

func TestCommitBranchColors(t *testing.T) {
	a, _ := newFakeApp(t)
	a.rebuildCommitColors()
	if a.commitColor["aaaaaaaaaaaa1111"] != a.refColorIndex(git.RefLocal, "main") {
		t.Errorf("tip 颜色错误: %v", a.commitColor)
	}
	if a.commitColor["bbbbbbbbbbbb2222"] != a.refColorIndex(git.RefLocal, "feature/x") {
		t.Errorf("feature tip 颜色错误: %v", a.commitColor)
	}
	// 父提交继承最近分支颜色
	if _, ok := a.commitColor["cccccccccccc3333"]; !ok {
		t.Errorf("父提交缺少颜色")
	}
}

func TestDividerHighlightNoDuplication(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	line := "[38;2;61;169;252m中文文本 abc[0m" + strings.Repeat("x", 20)
	rows := make([]string, a.bodyHeight())
	for i := range rows {
		rows[i] = line
	}
	out := a.dividerHighlight(strings.Join(rows, string(rune(10))), 1, false)
	plainOut := ansi.Strip(out)
	if strings.Count(plainOut, "中文文本") != len(rows) {
		t.Errorf("高亮不应复制文本: 出现 %d 次", strings.Count(plainOut, "中文文本"))
	}
	for i, l := range strings.Split(plainOut, string(rune(10))) {
		if w := strWidth(l); w > a.width {
			t.Errorf("第 %d 行宽 %d > %d", i, w, a.width)
		}
	}
}
func TestHoverAndClicksNoCorruption(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 46})
	l := a.panelLayout()
	// 鼠标移动到左侧分隔线并停留
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: l.leftW, Y: 8})
	if a.hoverDiv == 0 {
		t.Fatal("应识别分隔线悬停")
	}
	// 连续点击几个提交
	for row := 0; row < 3; row++ {
		y := 2 + row
		a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: l.leftW + 5, Y: y})
		_ = plainView(a)
	}
	v := plainView(a)
	// 同一行内容不应被复制（悬停手柄曾因 ANSI 切片错误导致整行重复）
	seen := map[string]int{}
	for _, line := range strings.Split(v, string(rune(10))) {
		trimmed := strings.TrimSpace(line)
		if strWidth(trimmed) < 8 {
			continue
		}
		if strings.Trim(trimmed, "─│┃║═╭╮╰╯ ") == "" {
			continue
		}
		seen[trimmed]++
		if seen[trimmed] > 1 {
			t.Errorf("整行重复: %q", trimmed)
		}
	}
	for i, line := range strings.Split(v, string(rune(10))) {
		if w := strWidth(line); w > a.width {
			t.Errorf("第 %d 行宽 %d > %d", i, w, a.width)
		}
	}
}

func TestLongCJKTextWidthSafe(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	long := strings.Repeat("很长的中文分支名称", 6)
	a.refs = []git.Ref{
		{Name: long, Kind: git.RefLocal, Target: "aaaaaaaaaaaa1111", Head: true},
		{Name: strings.Repeat("标签", 20), Kind: git.RefTag, Target: "cccccccccccc3333"},
	}
	a.commits[0].Subject = strings.Repeat("提交信息非常长", 12)
	a.commits[1].Author = strings.Repeat("作者", 20)
	a.status.Untracked = []git.FileChange{{Path: strings.Repeat("深层目录/", 12) + "x.txt", Untracked: true}}
	a.rebuildSidebar()
	a.rebuildChanges()
	a.commitBody = strings.Repeat("正文内容很长", 30)
	// 悬停分隔线 + 进入信息区
	l := a.panelLayout()
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: l.leftW, Y: 6})
	for i, line := range strings.Split(plainView(a), string(rune(10))) {
		if w := strWidth(line); w > a.width {
			t.Errorf("第 %d 行宽 %d > %d: %q", i, w, a.width, line)
		}
	}
}

func TestCommitWheelDoesNotChangeSelection(t *testing.T) {
	a, _ := newFakeApp(t)
	a.pane = PaneCommits
	a.graphSel = 0
	a.graphOff = 0
	// 造出足够多的提交以允许滚动
	for i := 0; i < 100; i++ {
		a.commits = append(a.commits, git.Commit{Hash: string(rune(0x4e00 + i)), Short: "x"})
	}
	a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 60, Y: 5})
	if a.graphSel != 0 {
		t.Errorf("滚轮不应改变选中提交，实际 %d", a.graphSel)
	}
	if a.graphOff == 0 {
		t.Errorf("滚轮应滚动视口")
	}
}

func TestViewAlwaysTerminalSized(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	a.pane = PaneCommits
	a.graphSel = a.dirtyOffset() + 1
	pump(t, a, a.loadFilesForSelection())
	// 正文与 diff 里塞入 tab 和超长中文
	a.commitBody = "\t缩进代码\n" + strings.Repeat("超长正文内容", 40)
	a.content.lines = []string{"\t+" + strings.Repeat("很长的差异行", 30)}
	a.content.offset = 0
	v := a.View()
	lines := strings.Split(v, string(rune(10)))
	if len(lines) != a.height {
		t.Errorf("渲染行数 = %d, 期望 %d", len(lines), a.height)
	}
	for i, l := range lines {
		if w := strWidth(l); w > a.width {
			t.Errorf("第 %d 行宽 %d > %d", i, w, a.width)
		}
	}
}

func TestMenuOverlayKeepsBackgroundText(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.modalAnchorX, a.modalAnchorY = 30, 5
	a.choose("测试菜单", []choice{{label: "一"}, {label: "二"}})
	box, x, y := a.choiceMenuBox()
	base := make([]string, 40)
	for i := range base {
		base[i] = "左" + strings.Repeat("=", 90) + "右"
	}
	out := plainView(a) // 只用于确保布局
	_ = out
	spliced := a.viewChoiceOverlay(strings.Join(base, string(rune(10))))
	lines := strings.Split(spliced, string(rune(10)))
	row := lines[y]
	if !strings.HasPrefix(row, "左") {
		t.Errorf("菜单左侧背景被清空: %q", row)
	}
	if !strings.HasSuffix(strings.TrimRight(row, " "), "右") {
		t.Errorf("菜单右侧背景被清空: %q", row)
	}
	for i, l := range box {
		if strWidth(l) != strWidth(box[0]) {
			t.Errorf("菜单第 %d 行宽度不一致", i)
		}
		_ = x
	}
}

func TestAltRightFilesToContent(t *testing.T) {
	a, _ := newFakeApp(t)
	a.pane = PaneFiles
	a.altFocus("right")
	if a.pane != PaneContent {
		t.Errorf("文件区 Alt+Right = %v, 期望内容区", a.pane)
	}
	a.altFocus("left")
	if a.pane != PaneFiles {
		t.Errorf("内容区 Alt+Left = %v, 期望文件区", a.pane)
	}
	a.altFocus("left")
	if a.pane != PaneInfo {
		t.Errorf("文件区 Alt+Left = %v, 期望提交信息区", a.pane)
	}
}

func TestDividerHoverAndDragHighlight(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	l := a.panelLayout()
	// hover 竖分隔线：整列 ┃ + 提示
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: l.leftW, Y: 5})
	if a.hoverDiv != 1 {
		t.Fatalf("hoverDiv = %d", a.hoverDiv)
	}
	v := plainView(a)
	if !strings.Contains(v, "║") || !strings.Contains(v, "拖动调整大小") {
		t.Errorf("hover 分隔线未高亮或缺少提示")
	}
	// 拖动：底栏显示尺寸
	a.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: l.leftW, Y: 5})
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: l.leftW + 2, Y: 5})
	v = plainView(a)
	if !strings.Contains(v, "拖动中：左栏") {
		t.Errorf("拖动时缺少尺寸提示")
	}
	// hover 横分隔线：整行 ━
	a.dragMode = 0
	a.hoverDiv = 0
	l = a.panelLayout()
	a.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: 4, Y: l.projH + 1 + l.leftTopH})
	if a.hoverDiv != 4 {
		t.Fatalf("hoverDiv = %d, 期望 4", a.hoverDiv)
	}
	if !strings.Contains(plainView(a), "═") {
		t.Errorf("横分隔线未高亮")
	}
}

func TestCommitInfoOrder(t *testing.T) {
	a, _ := newFakeApp(t)
	a.pane = PaneCommits
	a.graphSel = a.dirtyOffset() + 1
	pump(t, a, a.loadFilesForSelection())
	a.commitBody = "正文"
	lines := a.infoLines(60)
	joined := strings.Join(lines, string(rune(10)))
	hashIdx := strings.Index(joined, "Commit")
	authorIdx := strings.Index(joined, "Author")
	timeIdx := strings.Index(joined, "Date")
	subjIdx := strings.Index(joined, "支持摄像头分辨率")
	if hashIdx < 0 || authorIdx < 0 || timeIdx < 0 || subjIdx < 0 {
		t.Fatalf("信息缺失: %q", joined)
	}
	if !(hashIdx < authorIdx && authorIdx < timeIdx && timeIdx < subjIdx) {
		t.Errorf("顺序应为 Commit -> Author -> Date -> 标题，实际 %d/%d/%d/%d", hashIdx, authorIdx, timeIdx, subjIdx)
	}
}

func TestFileTreeOnlyBasename(t *testing.T) {
	a, _ := newFakeApp(t)
	a.setFiles([]fileEntry{{path: "src/deep/a.cpp", status: "M"}})
	a.rebuildFileRows()
	lines := a.fileColumnLines(60, 10)
	for _, l := range lines {
		if strings.Contains(l, "a.cpp") {
			if strings.Contains(ansi.Strip(l), "src/deep") {
				t.Errorf("文件行不应重复显示目录: %q", l)
			}
			return
		}
	}
	t.Fatal("未找到文件行")
}

func TestCommitInfoShowsTags(t *testing.T) {
	a, _ := newFakeApp(t)
	a.pane = PaneCommits
	a.graphSel = a.dirtyOffset() + 2 // 初始提交，带 v1.0 tag
	pump(t, a, a.loadFilesForSelection())
	joined := strings.Join(a.infoLines(80), string(rune(10)))
	if !strings.Contains(joined, "tag:v1.0") {
		t.Errorf("提交信息应显示 tag: %q", joined)
	}
}

func TestHoverRowWithEmojiWidthSafe(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	a.commits[0].Subject = "fix(text): VS16 选择符参与 emoji 判定，恢复彩色 emoji 宽度测试 ❤️👍🏽"
	a.hoverRow = a.dirtyOffset()
	v := plainView(a)
	for i, line := range strings.Split(v, string(rune(10))) {
		if w := strWidth(line); w > a.width {
			t.Errorf("第 %d 行宽 %d > %d: %q", i, w, a.width, line)
		}
	}
}

// TestWindowSizeUsesFullHeight 验证窗口使用终端完整高度，View 输出填满且最后一行非空。
func TestWindowSizeUsesFullHeight(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if a.height != 40 {
		t.Fatalf("height = %d, want 40（应使用完整终端高度）", a.height)
	}
	v := a.View()
	lines := strings.Split(v, string(rune(10)))
	if len(lines) != 40 {
		t.Fatalf("渲染行数 = %d, want 40", len(lines))
	}
	if strings.TrimSpace(lines[len(lines)-1]) == "" {
		t.Fatal("最后一行不应为空白行，应为底部提示栏")
	}
	for i, l := range lines {
		if w := strWidth(l); w != 120 {
			t.Fatalf("第 %d 行宽 %d, want 120", i, w)
		}
	}

	// 极小高度仍有效。
	a2, _ := newFakeApp(t)
	a2.Update(tea.WindowSizeMsg{Width: 80, Height: 1})
	if a2.height != 1 {
		t.Fatalf("height = %d, want 1", a2.height)
	}
}

// TestUpdateBadgeLeftBottom 有新版本时，左下角显示带版本的更新提示。
func TestUpdateBadgeLeftBottom(t *testing.T) {
	a, _ := newFakeApp(t)
	a.updateAvailable = true
	a.latestVersion = "v9.9.9"
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	v := plainView(a)
	if !strings.Contains(v, "v9.9.9") || !strings.Contains(v, "⬆") {
		t.Fatalf("左下角更新提示不完整: %s", v)
	}
	if a.updateBadgeX == 0 || a.updateBadgeX >= a.width/2 {
		t.Fatalf("更新徽标位置 = %d，应在左下角", a.updateBadgeX)
	}
}

// TestUpdateCheckShowsPersistentToast 检查到新版本时直接常驻显示通知，直到被下一条通知顶替。
func TestUpdateCheckShowsPersistentToast(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.Update(updateCheckMsg{tag: "v9.9.9", newer: true})
	if !a.updateAvailable || a.latestVersion != "v9.9.9" {
		t.Fatalf("更新状态未设置")
	}
	if !a.toastPersistent || !strings.Contains(a.toast, "v9.9.9") || !strings.Contains(a.toast, "gitc --update") {
		t.Fatalf("常驻通知 = %q persistent=%v", a.toast, a.toastPersistent)
	}
	a.Update(toastExpireMsg{gen: a.toastGen})
	if a.toast == "" {
		t.Fatal("常驻通知被过期消息清除")
	}
	a.setToast("完成", false)
	if a.toast != "完成" || a.toastPersistent {
		t.Fatalf("普通通知未顶替: %q persistent=%v", a.toast, a.toastPersistent)
	}
}

// TestManualUpdateCheckFailureShowsMirrorHint 用户主动检查更新失败时，提示镜像设置并明确第三方镜像风险。
func TestManualUpdateCheckFailureShowsMirrorHint(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(updateCheckMsg{manual: true, err: errors.New("dial tcp: i/o timeout")})
	if !a.toastErr || !strings.Contains(a.toast, "GITC_MIRROR") || !strings.Contains(a.toast, "第三方镜像非可信") {
		t.Fatalf("手动检查失败提示 = %q", a.toast)
	}
	if a.toastTTL != 6*time.Second {
		t.Fatalf("警告提示时长 = %v，应延长以便阅读", a.toastTTL)
	}
}

// TestAutoUpdateCheckFailureStaysSilent 启动时的自动检查失败保持静默，不打扰用户。
func TestAutoUpdateCheckFailureStaysSilent(t *testing.T) {
	a, _ := newFakeApp(t)
	before := a.toast
	a.Update(updateCheckMsg{err: errors.New("dial tcp: i/o timeout")})
	if a.toast != before {
		t.Fatalf("自动检查失败不应提示，got %q", a.toast)
	}
}

// TestCommandPaletteOpenFilterRun 命令面板可打开、过滤、执行。
func TestCommandPaletteOpenFilterRun(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if a.modal == nil || a.modal.kind != modalCommand {
		t.Fatal("Ctrl+P 未打开命令面板")
	}
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	cmds := a.filteredPalette()
	if len(cmds) == 0 || cmds[0].keys != "?" {
		t.Fatalf("过滤结果 = %+v", cmds)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if a.modal != nil {
		t.Fatal("执行后面板未关闭")
	}
	if a.overlay != overlayHelp {
		t.Fatalf("帮助命令未执行，overlay=%v", a.overlay)
	}
}

// TestCommandPaletteNoMatchAndEsc 无匹配时提示为空列表，Esc 关闭。
func TestCommandPaletteNoMatchAndEsc(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.openCommandPalette()
	for _, r := range "zzzz" {
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if len(a.filteredPalette()) != 0 {
		t.Fatal("应无匹配命令")
	}
	_ = a.View()
	a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if a.modal != nil {
		t.Fatal("Esc 未关闭面板")
	}
}

// TestCommandPaletteMouse 鼠标点击命令项执行。
func TestCommandPaletteMouse(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.openCommandPalette()
	cmds := a.filteredPalette()
	idx := -1
	for i, c := range cmds {
		if c.keys == "a" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("未找到全部暂存命令")
	}
	lines := a.modalBoxLines()
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	a.Update(tea.MouseMsg{X: x0 + 3, Y: y0 + 2 + 4 + idx, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if a.modal != nil {
		t.Fatal("点击后命令面板未关闭")
	}
	if !a.busy {
		t.Fatal("鼠标点击未执行全部暂存命令")
	}
}

// TestCommandPaletteAliases 英文别名与拼音首字母也能搜到命令。
func TestCommandPaletteAliases(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.openCommandPalette()
	for _, r := range "push" {
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if cmds := a.filteredPalette(); len(cmds) == 0 {
		t.Fatal("英文别名 push 未命中")
	}
	a.openCommandPalette()
	for _, r := range "ts" {
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if cmds := a.filteredPalette(); len(cmds) == 0 {
		t.Fatal("拼音 ts 未命中")
	}
}

// TestCommandPaletteEntryInContextMenu 右键菜单包含命令面板入口。
func TestCommandPaletteEntryInContextMenu(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.Untracked = []git.FileChange{{Path: "x.txt", Untracked: true}}
	a.pane = PaneCommits
	a.graphSel = 0
	a.clampSelection()
	_ = a.openContextMenu()
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatal("右键菜单未打开")
	}
	for _, c := range a.modal.choices {
		if strings.Contains(c.label, "命令面板") || strings.Contains(c.label, "command palette") {
			t.Fatalf("右键菜单不应再包含命令面板入口: %+v", a.modal.choices)
		}
	}
}

// TestCommandPaletteClickInsideKeepsOpen 点击面板内（输入框/空白）不关闭，点击外部才关闭。
func TestCommandPaletteClickInsideKeepsOpen(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.openCommandPalette()
	lines := a.modalBoxLines()
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	a.Update(tea.MouseMsg{X: x0 + 3, Y: y0 + 2 + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if a.modal == nil {
		t.Fatal("点击面板内不应关闭")
	}
	a.Update(tea.MouseMsg{X: 0, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if a.modal != nil {
		t.Fatal("点击面板外应关闭")
	}
}

// TestCommandPaletteSmallTerminalLayout 面板不超出屏幕，鼠标命中与可见行一一对应。
func TestCommandPaletteSmallTerminalLayout(t *testing.T) {
	for _, h := range []int{11, 12, 13, 16, 20, 30} {
		for _, w := range []int{24, 30, 40, 80, 120} {
			a, _ := newFakeApp(t)
			a.Update(tea.WindowSizeMsg{Width: w, Height: h})
			a.openCommandPalette()
			lines, x0, y0, boxW := a.paletteGeometry()
			if len(lines) > a.height {
				t.Errorf("%dx%d: 面板行数 %d > app 高度 %d", w, h, len(lines), a.height)
			}
			if boxW > a.width {
				t.Errorf("%dx%d: 面板宽 %d > 终端宽 %d", w, h, boxW, w)
			}
			rows := paletteVisibleRows(a.height)
			for i := 0; i < rows; i++ {
				y := y0 + 2 + 4 + i
				if y >= a.height {
					break
				}
				idx, ok := a.paletteIndexAt(x0+3, y)
				if !ok || idx != i {
					t.Errorf("%dx%d: 第 %d 行命中 (%d,%v)，期望 %d", w, h, i, idx, ok, i)
				}
			}
		}
	}
}

// TestPaletteThemePicker 命令面板的主题命令打开主题选择器。
func TestPaletteThemePicker(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.openCommandPalette()
	for _, c := range a.filteredPalette() {
		if c.keys == "T" {
			a.runPaletteCommand(c)
			break
		}
	}
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatal("主题选择器未打开")
	}
	if len(a.modal.choices) != len(ThemeOrder) {
		t.Fatalf("主题数量 = %d, want %d", len(a.modal.choices), len(ThemeOrder))
	}
}

// TestPaletteDisabledCommand 未选中提交时复制 sha 命令置灰并提示。
func TestPaletteDisabledCommand(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.Untracked = []git.FileChange{{Path: "x", Untracked: true}}
	a.graphSel = 0
	a.clampSelection()
	var copyCmd *paletteCommand
	for i, c := range a.filteredPalette() {
		if c.keys == "y" {
			c := a.filteredPalette()[i]
			copyCmd = &c
			break
		}
	}
	if copyCmd == nil || !copyCmd.disabled(a) {
		t.Fatal("未选中提交时复制 sha 应置灰")
	}
	a.modal = &modal{kind: modalCommand}
	a.runPaletteCommand(*copyCmd)
	if !a.toastErr || (!strings.Contains(a.toast, "选中") && !strings.Contains(a.toast, "select")) {
		t.Fatalf("禁用命令应提示选中提交: %q", a.toast)
	}
}

// TestHealthCheckListsIssues 健康检查汇总冲突/未推送/无上游等问题。
func TestHealthCheckListsIssues(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.Ahead = 3
	a.status.Unstaged = []git.FileChange{{Path: "conflict.txt", Unmerged: true}}
	a.refs = []git.Ref{{Name: "feature/x", Kind: git.RefLocal, Target: "abc"}}
	a.openHealthCheck()
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatal("健康检查未打开")
	}
	if len(a.modal.choices) < 3 {
		t.Fatalf("健康检查项 = %d，期望 >= 3", len(a.modal.choices))
	}
}

// TestHealthCheckHealthy 没有问题时给出一条健康提示。
func TestHealthCheckHealthy(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status = git.Status{}
	a.refs = nil
	a.openHealthCheck()
	if a.modal == nil || a.modal.kind != modalChoice || len(a.modal.choices) != 1 {
		t.Fatalf("健康仓库应只有一条提示")
	}
}

// TestConflictPanelListsFiles 冲突面板列出全部冲突文件。
func TestConflictPanelListsFiles(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.Unstaged = []git.FileChange{{Path: "a.go", Unmerged: true}, {Path: "b.go", Unmerged: true}}
	a.openConflictPanel()
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatal("冲突面板未打开")
	}
	if len(a.modal.choices) != 2 {
		t.Fatalf("冲突文件数 = %d, want 2", len(a.modal.choices))
	}
}

// TestConflictPanelNoConflicts 没有冲突时不打开面板，只提示。
func TestConflictPanelNoConflicts(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status = git.Status{}
	a.openConflictPanel()
	if a.modal != nil {
		t.Fatal("无冲突时不应打开面板")
	}
}

// TestUndoStackAndConfirm 可撤销操作入栈，撤销时弹出确认。
func TestUndoStackAndConfirm(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.OID = "abcdef1234567890"
	a.status.Branch = "main"
	_ = a.runOp("reset --hard abc", func(ctx context.Context) (string, error) { return "", nil })
	if len(a.undoStack) != 1 {
		t.Fatalf("undoStack = %d, want 1", len(a.undoStack))
	}
	if isUndoableOp("add -A") || !isUndoableOp("checkout x") {
		t.Fatal("isUndoableOp 判断错误")
	}
	_ = a.undoLastOp()
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatal("撤销应弹出确认框")
	}
}

// TestParseHunksAndPatch 解析 hunk 边界并构造只含指定 hunk 的补丁。
func TestParseHunksAndPatch(t *testing.T) {
	lines := []string{
		"diff --git a/a.txt b/a.txt",
		"--- a/a.txt",
		"+++ b/a.txt",
		"@@ -1,3 +1,3 @@",
		" 1",
		"-2",
		"+X",
		" 3",
		"@@ -10,3 +10,4 @@",
		" 10",
		"-11",
		"+Y",
		"+12",
		" 13",
	}
	hunks := parseHunks(lines)
	if len(hunks) != 2 || hunks[0].start != 3 || hunks[1].start != 8 {
		t.Fatalf("hunks = %+v", hunks)
	}
	patch := buildHunkPatch(lines, hunks, 1)
	if strings.Contains(patch, "+X") || !strings.Contains(patch, "+Y") || !strings.Contains(patch, "@@ -10,3 +10,4 @@") {
		t.Fatalf("补丁内容错误: %q", patch)
	}
}

// TestContentHunkNavigation 内容区 [ ] 切换 hunk。
func TestContentHunkNavigation(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.pane = PaneContent
	raw := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-a\n+A\n@@ -10 +10 @@\n-b\n+B\n"
	a.contentRawDiff = raw
	a.content = detailModel{working: true, entry: fileEntry{path: "a.txt"}, lines: splitDiffLines(raw)}
	a.contentHunks = parseHunks(splitDiffLines(raw))
	a.hunkIdx = 0
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	if a.hunkIdx != 1 {
		t.Fatalf("hunkIdx = %d, want 1", a.hunkIdx)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("[")})
	if a.hunkIdx != 0 {
		t.Fatalf("hunkIdx = %d, want 0", a.hunkIdx)
	}
}

// TestStageHunkBuildsPatch 按 hunk 暂存时进入操作状态。
func TestStageHunkBuildsPatch(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.OID = "abc"
	raw := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-a\n+A\n"
	a.contentRawDiff = raw
	a.content = detailModel{working: true, entry: fileEntry{path: "a.txt"}, lines: splitDiffLines(raw)}
	a.contentHunks = parseHunks(splitDiffLines(raw))
	a.hunkIdx = 0
	if cmd := a.stageHunk(); cmd == nil {
		t.Fatal("stageHunk 应返回命令")
	}
	if !a.busy {
		t.Fatal("stageHunk 应进入 busy")
	}
}

// TestStageHunkUnstagesStagedFile 已暂存文件的 hunk 操作走反向补丁。
func TestStageHunkUnstagesStagedFile(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.OID = "abc"
	raw := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-a\n+A\n"
	a.contentRawDiff = raw
	a.content = detailModel{working: true, entry: fileEntry{path: "a.txt", staged: true}, lines: splitDiffLines(raw)}
	a.contentHunks = parseHunks(splitDiffLines(raw))
	a.hunkIdx = 0
	if cmd := a.stageHunk(); cmd == nil {
		t.Fatal("stageHunk 应返回命令")
	}
	if !strings.Contains(a.taskName, "-R") {
		t.Fatalf("已暂存文件应走反向补丁，taskName = %q", a.taskName)
	}
}

// TestPaletteBranchPicker 命令面板的分支选择器只列本地分支。
func TestPaletteBranchPicker(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.refs = []git.Ref{
		{Name: "main", Kind: git.RefLocal, Target: "aaa", Head: true},
		{Name: "feature/x", Kind: git.RefLocal, Target: "bbb"},
		{Name: "origin/main", Kind: git.RefRemote, Target: "aaa"},
	}
	a.paletteBranchPicker("pick", func(a *App, r git.Ref) tea.Cmd { return nil })
	if a.modal == nil || a.modal.kind != modalChoice || len(a.modal.choices) != 2 {
		t.Fatalf("分支选择器未正确打开")
	}
}

// TestPaletteCommitCommandsRequireSelection 依赖选中提交的命令在未选中时置灰。
func TestPaletteCommitCommandsRequireSelection(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.Untracked = []git.FileChange{{Path: "x", Untracked: true}}
	a.graphSel = 0
	a.clampSelection()
	found := false
	for _, c := range a.filteredPalette() {
		if strings.Contains(c.alias, "cherry-pick") {
			found = true
			if !c.disabled(a) {
				t.Fatal("cherry-pick 在未选中提交时应置灰")
			}
		}
	}
	if !found {
		t.Fatal("未找到 cherry-pick 命令")
	}
}

// TestErrorHint 常见 Git 错误应有可执行提示。
func TestErrorHint(t *testing.T) {
	for _, msg := range []string{
		"Please tell me who you are",
		"fatal: refusing to merge unrelated histories",
		"Authentication failed for 'https://example.com'",
		"fatal: detected dubious ownership in repository",
		"remote: error: GH006: Protected branch update failed",
		"SSL certificate problem: unable to get local issuer certificate",
		"fatal: Unable to create '.git/index.lock': File exists",
		"error: Your local changes would be overwritten",
		"fatal: cannot set up tracking information; starting point 'origin/feature' is not a branch",
	} {
		if errorHint(msg) == "" {
			t.Errorf("errorHint(%q) 为空", msg)
		}
	}
	if errorHint("some unknown failure") != "" {
		t.Fatal("未知错误不应产生提示")
	}
}

// TestFailedOpRemovedFromUndo 失败的操作不应留在撤销栈。
func TestFailedOpRemovedFromUndo(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.status.OID = "abcdef1234567890"
	_ = a.runOp("reset --hard abc", func(ctx context.Context) (string, error) { return "", nil })
	if len(a.undoStack) != 1 {
		t.Fatalf("undoStack = %d, want 1", len(a.undoStack))
	}
	a.Update(opDoneMsg{id: a.opID, name: "reset --hard abc", err: errors.New("boom")})
	if len(a.undoStack) != 0 {
		t.Fatalf("失败操作仍在栈: %+v", a.undoStack)
	}
}

// TestUndoPersistence 撤销栈可持久化并跨实例读取。
func TestUndoPersistence(t *testing.T) {
	dir := t.TempDir()
	old := undoConfigDir
	undoConfigDir = func() (string, error) { return dir, nil }
	defer func() { undoConfigDir = old }()
	a, _ := newFakeApp(t)
	a.undoStack = []undoEntry{{Head: "abc", Branch: "main", Name: "checkout x", At: time.Now()}}
	a.saveUndo()
	b, _ := newFakeApp(t)
	b.loadUndo()
	if len(b.undoStack) != 1 || b.undoStack[0].Head != "abc" || b.undoStack[0].Branch != "main" {
		t.Fatalf("undoStack = %+v", b.undoStack)
	}
}

// TestQuitBlockedWhileBusy 操作进行中按 q 不退出。
func TestQuitBlockedWhileBusy(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.busy = true
	_, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if !strings.Contains(a.toast, "操作进行中") {
		t.Fatalf("busy 时 q 应提示而不是退出，toast=%q", a.toast)
	}
	a.busy = false
	a.toast = ""
	if _, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd == nil {
		t.Fatal("空闲时 q 应退出")
	}
}

// TestReflogMenu reflog 记录以菜单展示，选择后弹确认。
func TestReflogMenu(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.Update(reflogMsg{lines: []string{"abc1234 HEAD@{0}: commit: test", "def5678 HEAD@{1}: reset: moving"}})
	if a.modal == nil || a.modal.kind != modalChoice || len(a.modal.choices) != 2 {
		t.Fatalf("reflog 菜单未正确打开")
	}
	_ = a.modal.choices[0].action(a)
	if a.modal == nil || a.modal.kind != modalConfirm {
		t.Fatal("reflog 选择应弹出确认")
	}
}

// TestUndoableOpFiltering 取消暂存/冲突解决/新建分支不进入撤销栈。
func TestUndoableOpFiltering(t *testing.T) {
	cases := []struct {
		op   string
		want bool
	}{
		{"reset HEAD", false},
		{"checkout --ours a.go", false},
		{"checkout --theirs a.go", false},
		{"checkout -b feat", false},
		{"checkout main", true},
		{"reset --hard abc", true},
		{"merge main", true},
		{"squash 2 commits", true},
		{"add -A", false},
	}
	for _, c := range cases {
		if got := isUndoableOp(c.op); got != c.want {
			t.Errorf("isUndoableOp(%q) = %v, want %v", c.op, got, c.want)
		}
	}
}

// TestCommandPaletteHoverKeepsSelection 命令面板悬停只高亮，不改变选中。
func TestCommandPaletteHoverKeepsSelection(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.openCommandPalette()
	a.modal.sel = 0
	lines := a.modalBoxLines()
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	a.Update(tea.MouseMsg{X: x0 + 3, Y: y0 + 2 + 4 + 1, Action: tea.MouseActionMotion})
	if a.modal.sel != 0 {
		t.Fatalf("hover 改变了选中: %d", a.modal.sel)
	}
	if a.modal.hover != 1 {
		t.Fatalf("hover = %d, want 1", a.modal.hover)
	}
}

// TestCommandPaletteScrollbar 命令超过可见行时显示滚动条，并随滚动下移。
func TestCommandPaletteScrollbar(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.openCommandPalette()
	first := -1
	for i, l := range a.modalBoxLines() {
		if strings.Contains(ansi.Strip(l), "┃") {
			first = i
			break
		}
	}
	if first < 0 {
		t.Fatal("命令面板缺少滚动条")
	}
	cmds := a.filteredPalette()
	rows := paletteVisibleRows(a.height)
	a.modal.sel = len(cmds) - 1
	a.modal.listOff = len(cmds) - rows
	second := -1
	for i, l := range a.modalBoxLines() {
		if strings.Contains(ansi.Strip(l), "┃") {
			second = i
			break
		}
	}
	if second <= first {
		t.Fatalf("滚动条未随滚动下移: %d -> %d", first, second)
	}
}

// TestDashboardMenu 多仓库概览展示 ahead/behind/dirty，并可切换项目。
func TestDashboardMenu(t *testing.T) {
	a, _ := newFakeApp(t)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a.Update(dashboardMsg{rows: []dashboardRow{
		{name: "gitc", path: "/tmp/a", branch: "main", ahead: 2, dirty: 3},
		{name: "other", path: "/tmp/b", branch: "dev", behind: 1},
	}})
	if a.modal == nil || a.modal.kind != modalChoice || len(a.modal.choices) != 2 {
		t.Fatalf("概览菜单未正确打开")
	}
	if !strings.Contains(a.modal.choices[0].desc, "↑2") {
		t.Fatalf("概览描述缺少 ahead: %q", a.modal.choices[0].desc)
	}
}
