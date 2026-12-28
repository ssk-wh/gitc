package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// isToday 判断是否为本地时间的今天。
func isToday(t time.Time) bool {
	y1, m1, d1 := t.Local().Date()
	y2, m2, d2 := time.Now().Local().Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

// relativeTime 返回相对时间文本。
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	if d < 0 {
		d = -d
	}
	switch {
	case d < time.Minute:
		return i18n.S("刚刚", "now")
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo", int(d.Hours()/(24*30)))
	default:
		return t.Format("2006-01")
	}
}

// overlayBodyRows 返回全屏覆盖层（详情/命令日志）除标题与底部提示外的可视内容行数。
// 渲染与滚动上限必须共用同一口径，避免宽屏下少滚一行。
func (a *App) overlayBodyRows() int {
	rows := a.height - 2 // 标题 + 底部提示各占 1 行
	if rows < 1 {
		rows = 1
	}
	return rows
}

// clampOverlayScroll 限制覆盖层滚动位置。
func (a *App) clampOverlayScroll() {
	var total, rows int
	switch a.overlay {
	case overlayDetail:
		total = len(a.detail.lines)
		rows = a.overlayBodyRows()
	case overlayLog:
		total = len(a.logs)
		rows = a.overlayBodyRows()
	case overlayHelp:
		rows = a.helpContentRows()
		if a.width >= helpSplitMinWidth {
			total = len(helpKeyLines())
		} else {
			total = len(helpLines())
		}
	default:
		rows = a.helpContentRows()
	}
	max := total - rows
	if max < 0 {
		max = 0
	}
	if a.detail.offset > max {
		a.detail.offset = max
	}
	if a.detail.offset < 0 {
		a.detail.offset = 0
	}
}

// viewDetailOverlay 渲染详情覆盖层。
func (a *App) viewDetailOverlay() string {
	viewH := a.overlayBodyRows()
	var lines []string
	if a.detail.loading {
		lines = []string{styleDim.Render(i18n.S("加载中…", "loading…"))}
	} else if a.detail.err != "" {
		lines = []string{styleBad.Render(a.detail.err)}
	} else {
		lines = a.detail.lines
	}
	off := a.detail.offset
	if off < 0 {
		off = 0
	}
	if off > len(lines) {
		off = len(lines)
	}
	end := off + viewH
	if end > len(lines) {
		end = len(lines)
	}
	var b strings.Builder
	title := a.detail.title
	if title == "" {
		title = a.detail.sha
	}
	b.WriteString(styleTitle.Render(truncate(title, a.width)))
	b.WriteByte('\n')
	for _, ln := range lines[off:end] {
		b.WriteString(colorizeDiffLine(ln, a.width))
		b.WriteByte('\n')
	}
	// 内容不足时补齐空行，保证底部按键提示始终固定在屏幕最后一行。
	for i := end - off; i < viewH; i++ {
		b.WriteByte('\n')
	}
	hint := truncate(i18n.S("↑/↓ 滚动  Pgup/Pgdn 翻页  Home/End 首尾  Esc 返回", "↑/↓ scroll  Pgup/Pgdn page  Home/End first/last  Esc back"), a.width)
	b.WriteString(styleDim.Render(padRight(hint, a.width)))
	return a.withOverlayScrollbar(b.String(), len(lines), off, viewH)
}

// colorizeDiffLine 为 diff/详情行着色。
func colorizeDiffLine(line string, width int) string {
	l := truncate(line, width)
	switch {
	case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
		return styleGood.Render(l)
	case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
		return styleBad.Render(l)
	case strings.HasPrefix(line, "@@"):
		return styleCyan.Render(l)
	case strings.HasPrefix(line, "commit "), strings.HasPrefix(line, "diff --git"), strings.HasPrefix(line, "index "), strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
		return styleBold.Render(l)
	}
	return l
}

// viewHelp 渲染帮助覆盖层。
func (a *App) viewHelp() string {
	viewH := a.helpContentRows()
	var b strings.Builder
	if a.width < helpSplitMinWidth {
		b.WriteByte('\n')
		lines := helpLines()
		off := clampHelpOffset(a.detail.offset, len(lines), viewH)
		end := off + viewH
		if end > len(lines) {
			end = len(lines)
		}
		for _, ln := range lines[off:end] {
			b.WriteString(truncate(ln, a.width))
			b.WriteByte('\n')
		}
	} else {
		left := helpBrandLines()
		right := helpKeyLines()
		lw := helpLeftWidth(a.width)
		rw := a.width - lw - 3
		if rw < 20 {
			rw = 20
		}
		off := clampHelpOffset(a.detail.offset, len(right), viewH)
		// 左右两栏内容都垂直居中；内容超过可视高度时从顶部开始滚动。
		leftTop := 0
		if len(left) < viewH {
			leftTop = (viewH - len(left)) / 2
		}
		rightTop := 0
		if len(right) < viewH {
			rightTop = (viewH - len(right)) / 2
		}
		for i := 0; i < viewH; i++ {
			l := ""
			if j := i - leftTop; j >= 0 && j < len(left) {
				l = left[j]
			}
			r := ""
			if j := i - rightTop; j >= 0 && off+j < len(right) {
				r = right[off+j]
			}
			line := padRight(truncate(l, lw), lw) + styleDim.Render(" │ ") + truncate(r, rw)
			b.WriteString(truncate(line, a.width))
			b.WriteByte('\n')
		}
	}
	b.WriteString(styleDim.Render(i18n.S("↑/↓ 滚动快捷键  Pgup/Pgdn 翻页  Esc 返回", "↑/↓ scroll keys  Pgup/Pgdn page  Esc back")))
	return b.String()
}

func clampHelpOffset(off, total, viewH int) int {
	max := total - viewH
	if max < 0 {
		max = 0
	}
	if off > max {
		off = max
	}
	if off < 0 {
		off = 0
	}
	return off
}

// helpLogo 是加粗块状像素风的 Gitc 字标；GIT 用默认文字色，C 用提交选中色。
var helpLogo = [][4]string{
	{"██████", "██", "██████", "██████"},
	{"██    ", "██", "  ██  ", "██    "},
	{"██ ███", "██", "  ██  ", "██    "},
	{"██  ██", "██", "  ██  ", "██    "},
	{"██████", "██", "  ██  ", "██████"},
}

// helpLogoLines 渲染块状像素 Gitc 字标。
func helpLogoLines() []string {
	lines := make([]string, 0, len(helpLogo))
	for _, row := range helpLogo {
		line := "  " + styleTitle.Render(row[0]) + " " + styleTitle.Render(row[1]) + " " +
			styleTitle.Render(row[2]) + " " + styleSel.Render(row[3])
		lines = append(lines, line)
	}
	return lines
}

// helpBrandLines 返回帮助页左栏：品牌图标、描述与 GitHub 信息。
func helpBrandLines() []string {
	lines := helpLogoLines()
	lines = append(lines, "",
		"  "+styleTitle.Render(i18n.S("终端里的 Git 工作台", "a fast terminal Git workspace")),
		"  "+styleDim.Render(i18n.S("流式加载 · 键鼠操作 · 跨平台", "streaming · mouse & keyboard · cross-platform")),
		"",
		"  "+styleTitle.Render(i18n.S("项目信息", "Project")),
		"  "+styleAccent.Render(padRight(i18n.S("官网", "Website"), 9))+i18n.S("https://ssk-wh.github.io/gitc/", "https://ssk-wh.github.io/gitc/en/"),
		"  "+styleAccent.Render(padRight("GitHub", 9))+"https://github.com/ssk-wh/gitc",
		"  "+styleAccent.Render(padRight(i18n.S("发布页", "Releases"), 9))+"https://github.com/ssk-wh/gitc/releases",
		"  "+styleAccent.Render(padRight(i18n.S("问题反馈", "Issues"), 9))+"https://github.com/ssk-wh/gitc/issues",
		"  "+styleAccent.Render(padRight(i18n.S("升级", "Update"), 9))+"gitc --update",
	)
	return lines
}

// helpKeyLines 返回帮助页右栏：快捷键标题与按键说明。
func helpKeyLines() []string {
	lines := []string{}
	for _, r := range helpRows() {
		lines = append(lines, "  "+styleAccent.Render(padRight(r[0], 22))+r[1])
	}
	return lines
}

// helpSplitMinWidth 是启用双栏帮助页的最小宽度，保证左栏网址完整显示。
const helpSplitMinWidth = 104

func helpLeftWidth(width int) int {
	return 50
}

// helpRows 是快捷键数据，供单栏与双栏布局复用。
func helpRows() [][2]string {
	return [][2]string{
		{"↑↓", i18n.S("当前区选择/滚动；内容区方向键上下翻页", "select/scroll in current pane")},
		{"Pgup / Pgdn", i18n.S("翻页（内容区整页滚动）", "page up/down (full page in content)")},
		{"[ / ] · s", i18n.S("内容区：切换 hunk / 暂存当前 hunk", "content: switch hunk / stage current hunk")},
		{"Tab / ←→", i18n.S("按顺序切换 7 个区域", "cycle 7 panes")},
		{"Alt+方向键", i18n.S("按空间位置切换区域（左3/右4）", "spatial focus across panes")},
		{"Space / d / D", i18n.S("工作区文件区：暂存 / 丢弃所选 / 全部丢弃", "worktree files: stage / discard selected / discard all")},
		{"Shift+↑↓/Home/End", i18n.S("提交区连续多选提交（配合 b 菜单可合并）", "select a range of commits (then b menu to squash)")},
		{"v / 右键 COMMITS 标题", i18n.S("选择要显示的分支（提交视图筛选）", "filter commits by branch")},
		{"b / 右键标题", i18n.S("按 b 对当前区整体生效（分支/改动/提交/文件/内容标题菜单）", "b opens the current pane menu (right-click titles also works)")},
		{"Enter", i18n.S("分支检出 / 提交详情 / 文件聚焦内容区", "checkout / commit details / focus content")},
		{"Space", i18n.S("文件区暂存/取消暂存；未提交伪行打开菜单", "stage/unstage file; menu on uncommitted row")},
		{"c / A", i18n.S("提交 / amend（多行信息 Ctrl+S 提交）", "commit / amend (Ctrl+S submit)")},
		{"a / u", i18n.S("全部暂存 / 全部取消暂存", "stage all / unstage all")},
		{"f / F", i18n.S("fetch / fetch --prune", "fetch / fetch --prune")},
		{"p / P", i18n.S("pull / push", "pull / push")},
		{"z / Z", i18n.S("stash / 跳到 stash 分组", "stash / focus stashes")},
		{"b", i18n.S("打开当前区上下文菜单（也可用鼠标右键）", "open pane context menu (or right-click)")},
		{"C / V / X", i18n.S("cherry-pick / revert / reset", "cherry-pick / revert / reset")},
		{"t / y", i18n.S("打标签 / 复制 sha", "tag / copy sha")},
		{"m / B / d / D / r / n", i18n.S("分支：合并 / rebase / 删除 / 强制删除 / 重命名 / 新建", "branch: merge / rebase / delete / force-delete / rename / new")},
		{"o", i18n.S("stash：pop（菜单中还有 apply/drop）", "stash pop (apply/drop in menu)")},
		{"- / +", i18n.S("分支区分组折叠/展开；文件区全部折叠/展开目录（也可点击标题）", "branches: collapse/expand section; files: collapse/expand all directories")},
		{"拖动 / Ctrl+P", i18n.S("分隔线可拖动；也可 Ctrl+P 搜索“调整布局”用键盘调整或重置（双击复位）", "drag dividers, or Ctrl+P → adjust layout to resize or reset from the keyboard")},
		{"滚轮", i18n.S("在分支/提交/文件区移动，在内容区滚动", "scroll lists and content")},
		{"/", i18n.S("行内搜索（实时过滤，⏎ 搜全部历史）", "inline search (live filter, ⏎ full history)")},
		{":", i18n.S("运行 git 命令（交互式请用终端）", "run git command (interactive ones in a terminal)")},
		{"M", i18n.S("冲突态 continue / abort", "resolve merge/rebase: continue / abort")},
		{"T", i18n.S("切换主题（default/light/ocean/forest/fire/rose/high-contrast）", "cycle theme")},
		{"Ctrl+P", i18n.S("命令面板：搜索并执行常用操作", "command palette: search and run common actions")},
		{"F5 / R / L / ?", i18n.S("刷新 / 命令日志 / 帮助", "refresh / command log / help")},
		{"b / 右键项目", i18n.S("添加项目 / 切换 / 新建 / 锁定 / prune 失效记录 / 文件管理器打开", "add/switch project / new / lock / prune / reveal in file manager")},
		{"Esc / 右键双击", i18n.S("提交/文件 diff 详情页返回", "return from commit/file diff detail")},
		{"q / Ctrl+C", i18n.S("退出", "quit")},
	}
}

// helpLines 是窄屏 / 兼容用的单栏帮助内容。
func helpLines() []string {
	lines := helpLogoLines()
	lines = append(lines, "",
		"  "+styleTitle.Render(i18n.S("终端里的 Git 工作台", "a fast terminal Git workspace")),
		"  "+styleDim.Render(i18n.S("流式加载 · 键鼠操作 · 跨平台", "streaming · mouse & keyboard · cross-platform")),
		"",
		"  "+styleTitle.Render(i18n.S("项目信息", "Project")),
		"  "+styleAccent.Render(padRight("GitHub", 12))+"https://github.com/ssk-wh/gitc",
		"  "+styleAccent.Render(padRight(i18n.S("发布页", "Releases"), 12))+"https://github.com/ssk-wh/gitc/releases",
		"  "+styleAccent.Render(padRight(i18n.S("问题反馈", "Issues"), 12))+"https://github.com/ssk-wh/gitc/issues",
		"  "+styleAccent.Render(padRight(i18n.S("升级", "Update"), 12))+i18n.S("gitc --update（或重新运行安装脚本）", "gitc --update (or rerun the installer)"),
		"",
		"  "+styleDim.Render(strings.Repeat("─", 64)),
		"",
		"  "+styleTitle.Render(i18n.S("快捷键", "Keybindings")),
	)
	for _, r := range helpRows() {
		lines = append(lines, "  "+styleAccent.Render(padRight(r[0], 22))+r[1])
	}
	return lines
}

// helpContentRows 返回帮助页除去底部提示后可用的内容行数。
func (a *App) helpContentRows() int {
	rows := a.height - 1
	if a.width < helpSplitMinWidth {
		rows--
	}
	if rows < 1 {
		rows = 1
	}
	return rows
}
