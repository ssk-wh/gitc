package ui

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// joinFooter 左右两段对齐：右侧贴右，宽度不足时左侧省略。
func joinFooter(left, right string, width int) string {
	rw := strWidth(right)
	if rw >= width {
		return truncate(right, width)
	}
	avail := width - rw - 1
	if strWidth(left) > avail {
		if avail < 1 {
			return truncate(right, width)
		}
		left = truncate(left, avail)
	}
	pad := width - strWidth(left) - rw
	if pad < 1 {
		pad = 1
	}
	return left + strings.Repeat(" ", pad) + right
}

// viewFooter 渲染底部：左侧版本/提示，右侧按键说明。
func (a *App) viewFooter() string {
	// 搜索：行内输入框在左，提示在右
	if a.searchActive {
		left := styleAccent.Render("/ 搜索: ") + a.searchInput.View()
		right := styleDim.Render(i18n.S("⏎ 全历史  Esc 清除", "⏎ history  Esc clear"))
		return joinFooter(left, right, a.width)
	}
	var msg string
	if a.bgHover && len(a.bgTasks) > 0 {
		// 悬停“执行中”指示时，通知区显示正在执行的命令。
		msg = styleAccent.Render(truncate(i18n.S("执行中: ", "running: ")+a.bgLabel(), a.width/2))
	} else if a.toast != "" {
		switch {
		case a.toastTip:
			msg = styleAccent.Render(truncate(a.toast, a.width/2))
		case a.toastErr:
			msg = styleBad.Render("✘ " + truncate(a.toast, a.width/2))
		default:
			// 普通通知不显示对勾；对勾只用于命令历史里的“执行成功”。
			msg = styleGood.Render(truncate(a.toast, a.width/2))
		}
	} else if a.filter != "" {
		f := fmt.Sprintf(i18n.S("过滤: %s（%d 条）", "filter: %s (%d)"), a.filter, len(a.visibleCommits()))
		if a.searching {
			f += "  " + i18n.S("搜索全部历史中…", "searching full history…")
		}
		msg = styleAccent.Render(f)
	} else if a.searchResults != nil {
		msg = styleAccent.Render(fmt.Sprintf(i18n.S("全历史搜索: %s（%d 条，Esc 退出）", "history search: %s (%d, Esc to exit)"), a.searchQuery, len(a.searchResults)))
	}
	sep := styleDim.Render("  ·  ")
	left := a.viewHeader()
	if msg != "" {
		left += sep + msg
	}
	return joinFooter(left, styleDim.Render(a.contextHints()), a.width)
}

type tipShowMsg struct{ gen int }

// tips 是底部轮换展示的使用技巧。
var tips = [][2]string{
	{"Ctrl+P 打开命令面板，搜索并执行所有操作", "Ctrl+P opens the command palette to search and run any action"},
	{"按 / 搜索提交，Enter 可搜全部历史", "press / to search; Enter searches full history"},
	{"Shift+↑↓ 多选提交后按 b 可合并", "Shift-select commits, then press b to squash"},
	{"F5 刷新，L 查看命令输出", "F5 refreshes; L shows command output"},
	{"空格暂存文件，c 提交", "Space stages a file; c commits"},
	{"b 菜单可复制路径或在文件管理器中打开", "press b on a file to copy its path or reveal it"},
	{"Tab 切换区域，Ctrl+P 搜索“布局”可调整布局", "Tab switches panes; Ctrl+P → adjust layout resizes panes"},
	{"z 储藏改动，Z 跳到储藏分组", "z stashes changes; Z jumps to stashes"},
	{"v 筛选提交显示的分支", "v filters commits by branch"},
	{"? 查看完整帮助", "? opens full help"},
	{"gitc --update 更新到最新版本", "gitc --update upgrades to the latest release"},
	{"支持添加多个项目，自动保存为工作区", "add multiple projects; the workspace is saved automatically"},
	{"按 : 运行 git 命令（交互式命令请在终端执行）", "press : to run a git command (interactive ones in a terminal)"},
	{"项目区按 b 可新建 worktree", "press b on a project to create a worktree"},
	{"文件区 +/- 可全部展开或折叠目录", "press +/- in files to expand or collapse all directories"},
	{"diff 详情页按 Esc 返回（右键双击或侧键同样可用）", "press Esc to return from diff details (right double-click or mouse back also works)"},
	{"diff 详情页：拖动或双击选词，v 按行选择，Ctrl+C 复制", "diff details: drag or double-click to select words, v selects lines, Ctrl+C copies"},
}

func (a *App) tipsBlocked() bool {
	return a.toast != "" || a.busy || a.modal != nil || a.filter != "" || a.searchActive || a.searchResults != nil
}

var (
	tipInitialMin = 10 * time.Second
	tipInitialMax = 30 * time.Second
	tipRetryMax   = 10 * time.Second
)

func randomTipDelay(min, max time.Duration) time.Duration {
	if max <= min {
		return min
	}
	return min + time.Duration(rand.Int63n(int64(max-min)+1))
}

func tipShowCmd(gen int, delay time.Duration) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg { return tipShowMsg{gen: gen} })
}

func (a *App) tipText() string {
	if len(tips) == 0 {
		return ""
	}
	t := tips[a.tipIndex%len(tips)]
	return i18n.S("小技巧  ", "Tip  ") + i18n.S(t[0], t[1])
}

func (a *App) setTipToast(s string) {
	a.toast = sanitize.Secrets(sanitize.Line(s))
	a.toastErr = false
	a.toastTip = true
	a.toastGen++
	a.toastTTL = 10 * time.Second
}

func (a *App) contextHints() string {
	if a.modal != nil && a.modal.kind == modalInput {
		return i18n.S("⏎ 确认  Esc 取消", "⏎ confirm  Esc cancel")
	}
	if a.width < 80 {
		return "↑↓ ⏎ c p/P f / b ? q"
	}
	if a.dragMode != 0 {
		switch a.dragMode {
		case 7:
			return fmt.Sprintf(i18n.S("拖动中：项目区 %d 行", "dragging: projects %d rows"), a.panelLayout().projH)
		case 1:
			return fmt.Sprintf(i18n.S("拖动中：左栏 %d 列", "dragging: left %d cols"), a.panelLayout().leftW)
		case 4:
			return fmt.Sprintf(i18n.S("拖动中：分支区 %d 行", "dragging: branches %d rows"), a.panelLayout().leftTopH)
		case 2:
			return fmt.Sprintf(i18n.S("拖动中：提交区 %d 行", "dragging: commits %d rows"), a.panelLayout().rightTopH)
		case 5:
			return fmt.Sprintf(i18n.S("拖动中：命令区 %d 行", "dragging: commands %d rows"), a.panelLayout().cmdH)
		case 3:
			return fmt.Sprintf(i18n.S("拖动中：文件列 %d 列", "dragging: files %d cols"), a.drawerSplit(a.panelLayout().rightW))
		}
	}
	if a.hoverDiv != 0 {
		return i18n.S("拖动调整大小（双击复位）", "drag to resize (double-click resets)")
	}
	if a.searchActive {
		return i18n.S("输入实时过滤（hash/提交信息）  ⏎ 搜索全部历史  Esc 清除", "type to filter (hash/message)  ⏎ full history  Esc clear")
	}
	if a.state.InProgress() {
		return i18n.S("冲突/中断态：M 继续或终止；Space 暂存已解决文件", "in progress: M to continue/abort; Space stages resolved files")
	}
	if a.busy {
		return i18n.S("Esc 取消当前操作", "Esc cancel operation")
	}
	if a.content.retry != "" {
		return i18n.S("r 重试  Tab 切换面板", "r retry  Tab switch pane")
	}
	switch a.pane {
	case PaneBranches:
		return i18n.S("↑↓ 选择  ⏎ 检出  b/右键 菜单  Tab 切区  / 搜索  ? 帮助", "↑↓ select  ⏎ checkout  b/right-click menu  Tab switch  / search  ? help")
	case PaneChanges:
		return i18n.S("↑↓ 选择  Space 暂存  d 丢弃  D 全部丢弃  a/u 全部  b/右键 菜单", "↑↓ select  Space stage  d discard  D discard all  a/u all  b/right-click menu")
	case PaneFiles:
		if a.filesOwner != "work" {
			return i18n.S("↑↓ 切换文件  ⏎ 内容区  b 菜单", "↑↓ files  ⏎ content  b menu")
		}
		f := a.selectedFile()
		if f != nil && f.staged {
			return i18n.S("↑↓ 切换文件  ⏎ 内容区  Space 取消暂存  d 丢弃  b 菜单", "↑↓ files  ⏎ content  Space unstage  d discard  b menu")
		}
		return i18n.S("↑↓ 切换文件  ⏎ 内容区  Space 暂存  d 丢弃  b 菜单", "↑↓ files  ⏎ content  Space stage  d discard  b menu")
	case PaneContent:
		if a.contentHunkActive() {
			if a.content.entry.staged {
				return i18n.S("↑↓ 滚动  [ ] 切换 hunk  s 取消暂存 hunk  b 菜单", "↑↓ scroll  [ ] hunk  s unstage hunk  b menu")
			}
			return i18n.S("↑↓ 滚动  [ ] 切换 hunk  s 暂存 hunk  b 菜单", "↑↓ scroll  [ ] hunk  s stage hunk  b menu")
		}
		return i18n.S("↑↓ 滚动  Pgup/Pgdn 翻页  / 搜索  Tab 切区  b 菜单", "↑↓ scroll  Pgup/Pgdn page  / search  Tab switch  b menu")
	case PaneLog:
		return i18n.S("↑↓/滚轮 查看历史  G 最新  b/右键 菜单", "↑↓/wheel history  G latest  b/right-click menu")
	case PaneInfo:
		return i18n.S("↑↓/滚轮 阅读提交信息  ⏎ 完整详情  b/右键 菜单", "↑↓/wheel read info  ⏎ details  b/right-click menu")
	default:
		return i18n.S("↑↓ 选择提交  Shift 多选  ⏎ 详情  b 菜单  Tab 切区  / 搜索", "↑↓ select  Shift range  ⏎ details  b menu  Tab pane  / search")
	}
}
