package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// hitTest 根据坐标判断所在区域与内容行号（已扣除边框）。
// paneBoxOf 返回指定区域的矩形。
func (a *App) paneBoxOf(p Pane) (paneBox, bool) {
	for _, b := range a.paneBoxes() {
		if b.pane == p {
			return b, true
		}
	}
	return paneBox{}, false
}

func (a *App) hitTest(x, y int) (Pane, int, bool) {
	for _, b := range a.paneBoxes() {
		if x < b.x || x >= b.x+b.w || y < b.y || y >= b.y+b.h {
			continue
		}
		if x == b.x || x == b.x+b.w-1 || y == b.y || y == b.y+b.h-1 {
			return b.pane, -1, true
		}
		return b.pane, y - b.y - 1, true
	}
	return a.pane, -1, false
}

// scrollPane 处理滚轮：列表面板滚动视口，内容区滚动文本。
func (a *App) scrollPane(pane Pane, delta int) tea.Cmd {
	a.pane = pane
	clamp := func(v, max int) int {
		if v > max {
			v = max
		}
		if v < 0 {
			v = 0
		}
		return v
	}
	switch pane {
	case PaneProjects:
		a.projectOff = clamp(a.projectOff+delta, len(a.projectRows())-a.projectViewHeight())
		return nil
	case PaneBranches:
		h := a.branchViewHeight()
		max := len(a.sidebarLines()) - h
		a.sideOff = clamp(a.sideOff+delta, max)
		return nil
	case PaneChanges:
		a.changeOff = clamp(a.changeOff+delta, len(a.changesRows)-a.changesViewHeight())
		return nil
	case PaneFiles:
		a.fileOff = clamp(a.fileOff+delta, len(a.fileRows)-a.fileViewHeight())
		return nil
	case PaneLog:
		a.cmdOffset -= delta
		a.clampCmdOffset()
		return nil
	case PaneInfo:
		a.infoOff += delta
		a.clampInfoOffset()
		return nil
	case PaneCommits:
		// 滚轮只滚动视口，不改变选中提交，避免滚动时反复加载详情
		max := a.totalRows() - a.commitViewHeight()
		if max < 0 {
			max = 0
		}
		a.graphOff = clamp(a.graphOff+delta, max)
		return nil
	}
	return a.move(delta)
}

// drawerSplit 返回抽屉内文件列宽度（含边框）。
func (a *App) drawerSplit(width int) int {
	f := a.drawerLeftW
	if f <= 0 {
		f = width * 38 / 100
	}
	if f < 16 {
		f = 16
	}
	if max := width - 16; f > max {
		f = max
	}
	return f
}

// dragTo 根据拖动模式调整布局尺寸。
func (a *App) dragTo(x, y int) {
	l := a.panelLayout()
	clamp := func(v, lo, hi int) int {
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		return v
	}
	switch a.dragMode {
	case 7:
		a.projectH = clamp(y, 3, l.bodyH-10)
	case 1:
		a.leftW = clamp(x, 24, a.width-42)
	case 4:
		a.leftTopH = clamp(y-(l.projH+1), 4, l.bodyH-l.projH-7)
	case 2:
		a.rightTopH = clamp(y, 4, l.bodyH-8)
	case 5:
		drawerH := y - (l.rightTopH + 1)
		cmdH := l.bodyH - (l.rightTopH + 1 + drawerH) - 1
		if cmdH < 2 {
			cmdH = 2
		}
		if max := l.bodyH - l.rightTopH - 6; cmdH > max {
			cmdH = max
		}
		a.cmdH = cmdH
	case 3:
		w := x - (l.leftW + 1)
		a.drawerLeftW = clamp(w, 14, l.rightW-16)
	}
}

// layoutAdjustStep 是键盘调整分隔线时的列/行步长。
const layoutAdjustStep = 2

func clampLayoutSize(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	return v
}

// resetLayoutSizes 重置所有手动布局尺寸为默认比例，等价逐条双击分隔线。
func (a *App) resetLayoutSizes() {
	a.leftW = 0
	a.leftTopH = 0
	a.leftMidH = 0
	a.rightTopH = 0
	a.projectH = 0
	a.cmdH = 0
	a.drawerLeftW = 0
	a.saveConfig()
}

// adjustLayout 用键盘步进调整某个分隔线尺寸，等价鼠标拖动。
func (a *App) adjustLayout(target string, delta int) tea.Cmd {
	l := a.panelLayout()
	if !l.split {
		a.setToast(i18n.S("窄屏为单栏布局，无法调整分栏尺寸", "single-pane layout; pane sizes cannot be adjusted"), false)
		return nil
	}
	switch target {
	case "left":
		cur := a.leftW
		if cur <= 0 {
			cur = l.leftW
		}
		a.leftW = clampLayoutSize(cur+delta, 24, a.width-42)
	case "right-top":
		cur := a.rightTopH
		if cur <= 0 {
			cur = l.rightTopH
		}
		a.rightTopH = clampLayoutSize(cur+delta, 8, l.bodyH-8)
	case "drawer":
		cur := a.drawerLeftW
		if cur <= 0 {
			cur = a.drawerSplit(l.rightW)
		}
		a.drawerLeftW = clampLayoutSize(cur+delta, 16, l.rightW-16)
	case "project":
		cur := a.projectH
		if cur <= 0 {
			cur = l.projH
		}
		a.projectH = clampLayoutSize(cur+delta, 3, l.bodyH-10)
	case "left-top":
		cur := a.leftTopH
		if cur <= 0 {
			cur = l.leftTopH
		}
		a.leftTopH = clampLayoutSize(cur+delta, 4, l.bodyH-l.projH-7)
	case "cmd":
		if l.cmdH <= 0 {
			a.setToast(i18n.S("当前没有命令历史区可调整", "command history pane is not visible"), false)
			return nil
		}
		cur := a.cmdH
		if cur <= 0 {
			cur = l.cmdH
		}
		a.cmdH = clampLayoutSize(cur+delta, 2, l.bodyH-l.rightTopH-6)
	default:
		return nil
	}
	a.saveConfig()
	return nil
}

// openLayoutMenu 列出全部键盘布局调整与重置操作。
func (a *App) openLayoutMenu() {
	step := func(target string, delta int) func(*App) tea.Cmd {
		return func(a *App) tea.Cmd { return a.adjustLayout(target, delta) }
	}
	choices := []choice{
		{label: i18n.S("重置默认布局", "reset to default layout"), action: func(a *App) tea.Cmd {
			a.resetLayoutSizes()
			return nil
		}},
		{label: i18n.S("加宽左栏", "widen left pane"), action: step("left", layoutAdjustStep)},
		{label: i18n.S("收窄左栏", "narrow left pane"), action: step("left", -layoutAdjustStep)},
		{label: i18n.S("增高提交区", "taller commits pane"), action: step("right-top", layoutAdjustStep)},
		{label: i18n.S("降低提交区", "shorter commits pane"), action: step("right-top", -layoutAdjustStep)},
		{label: i18n.S("加宽文件列", "wider files column"), action: step("drawer", layoutAdjustStep)},
		{label: i18n.S("收窄文件列", "narrower files column"), action: step("drawer", -layoutAdjustStep)},
		{label: i18n.S("增高项目区", "taller projects pane"), action: step("project", layoutAdjustStep)},
		{label: i18n.S("降低项目区", "shorter projects pane"), action: step("project", -layoutAdjustStep)},
		{label: i18n.S("增高分支区", "taller branches pane"), action: step("left-top", layoutAdjustStep)},
		{label: i18n.S("降低分支区", "shorter branches pane"), action: step("left-top", -layoutAdjustStep)},
		{label: i18n.S("增高命令区", "taller command pane"), action: step("cmd", layoutAdjustStep)},
		{label: i18n.S("降低命令区", "shorter command pane"), action: step("cmd", -layoutAdjustStep)},
	}
	a.choose(i18n.S("调整布局", "adjust layout"), choices)
}
