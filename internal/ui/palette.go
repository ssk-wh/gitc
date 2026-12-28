package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/stats"
)

// paletteCommand 是命令面板中的一条命令。
type paletteCommand struct {
	label string
	keys  string
	alias string // 额外可搜索词：英文别名 + 拼音首字母
	run   func(*App) tea.Cmd
}

// requiresCommit 表示该命令需要在提交区选中一个提交。
func (c paletteCommand) requiresCommit() bool {
	return c.keys == "y" || c.keys == "t" || strings.Contains(c.alias, "copy") ||
		strings.Contains(c.alias, "cherry-pick") || strings.Contains(c.alias, "revert")
}

// disabled 表示当前上下文不满足执行条件。
func (c paletteCommand) disabled(a *App) bool {
	return c.requiresCommit() && a.selectedCommit() == nil
}

// isDanger 表示危险操作（红色显示）。
func (c paletteCommand) isDanger() bool { return c.keys == "D" }

// paletteCommands 返回命令面板可执行的命令集合（按使用频率排序）。
func (a *App) paletteCommands() []paletteCommand {
	return []paletteCommand{
		{i18n.S("提交", "commit"), "c", "commit submit tj", func(a *App) tea.Cmd { return a.commitPrompt(false) }},
		{i18n.S("amend 提交", "amend commit"), "A", "amend commit xg tj", func(a *App) tea.Cmd { return a.commitPrompt(true) }},
		{i18n.S("全部暂存", "stage all"), "a", "stage all add zc", func(a *App) tea.Cmd {
			return a.runOp("add -A", func(ctx context.Context) (string, error) { return a.svc.StageAll(ctx) })
		}},
		{i18n.S("全部取消暂存", "unstage all"), "u", "unstage reset qxzc", func(a *App) tea.Cmd {
			return a.runOp("reset HEAD", func(ctx context.Context) (string, error) { return a.svc.UnstageAll(ctx) })
		}},
		{i18n.S("拉取", "pull"), "p", "pull lq", func(a *App) tea.Cmd { return a.pull() }},
		{i18n.S("拉取（rebase）", "pull (rebase)"), "p", "pull rebase lq", func(a *App) tea.Cmd { return a.pullWith(true) }},
		{i18n.S("推送", "push"), "P", "push ts", func(a *App) tea.Cmd { return a.push() }},
		{i18n.S("抓取", "fetch"), "f", "fetch zq", func(a *App) tea.Cmd { return a.fetch(false) }},
		{i18n.S("抓取并清理远端分支", "fetch --prune"), "F", "fetch prune zqql", func(a *App) tea.Cmd { return a.fetch(true) }},
		{i18n.S("stash 当前改动", "stash changes"), "z", "stash sc", func(a *App) tea.Cmd { return a.stashPrompt() }},
		{i18n.S("新建分支", "new branch"), "n", "branch new fz", func(a *App) tea.Cmd {
			a.newBranchPrompt("")
			return nil
		}},
		{i18n.S("搜索提交", "search commits"), "/", "search find ss", func(a *App) tea.Cmd {
			a.openSearchInline()
			return nil
		}},
		{i18n.S("运行 git 命令", "run git command"), ":", "command run git ml", func(a *App) tea.Cmd {
			a.promptGitCommand()
			return nil
		}},
		{i18n.S("按分支筛选提交", "filter commits by branch"), "v", "filter branch fz", func(a *App) tea.Cmd {
			a.anchorMenu()
			a.openBranchFilterMenu()
			return nil
		}},
		{i18n.S("选择主题…", "choose theme…"), "T", "theme zt", func(a *App) tea.Cmd {
			a.openThemePicker()
			return nil
		}},
		{i18n.S("刷新", "refresh"), "F5", "refresh sx", func(a *App) tea.Cmd {
			a.setToast(i18n.S("刷新中…", "refreshing…"), false)
			return tea.Batch(a.refreshCmd(false), a.reloadLogCmd())
		}},
		{i18n.S("查看命令日志", "command log"), "L", "log rz", func(a *App) tea.Cmd {
			a.openCommandOutput()
			return nil
		}},
		{i18n.S("复制完整 sha", "copy full sha"), "y", "copy sha fy", func(a *App) tea.Cmd {
			c := a.selectedCommit()
			if c == nil {
				a.setToast(i18n.S("请先在提交区选中一个提交", "select a commit first"), true)
				return nil
			}
			return a.copyToClipboard(c.Hash)
		}},
		{i18n.S("复制短 sha", "copy short sha"), "", "copy short sha fy", func(a *App) tea.Cmd {
			c := a.selectedCommit()
			if c == nil {
				a.setToast(i18n.S("请先在提交区选中一个提交", "select a commit first"), true)
				return nil
			}
			return a.copyToClipboard(shortSHA(c.Hash))
		}},
		{i18n.S("复制提交标题", "copy commit title"), "", "copy title fy", func(a *App) tea.Cmd {
			c := a.selectedCommit()
			if c == nil {
				a.setToast(i18n.S("请先在提交区选中一个提交", "select a commit first"), true)
				return nil
			}
			return a.copyToClipboard(c.Subject)
		}},
		{i18n.S("打标签…", "create tag…"), "t", "tag create bq", func(a *App) tea.Cmd {
			c := a.selectedCommit()
			if c == nil {
				a.setToast(i18n.S("请先在提交区选中一个提交", "select a commit first"), true)
				return nil
			}
			a.tagPrompt(c)
			return nil
		}},
		{i18n.S("丢弃全部改动（危险）", "discard all changes (dangerous)"), "D", "discard danger dq", func(a *App) tea.Cmd {
			a.discardAllPrompt()
			return nil
		}},
		{i18n.S("检出分支…", "checkout branch…"), "", "checkout branch jc", func(a *App) tea.Cmd {
			a.paletteBranchPicker(i18n.S("检出分支", "checkout branch"), func(a *App, r git.Ref) tea.Cmd {
				return a.runOp("checkout "+r.Name, func(ctx context.Context) (string, error) {
					return a.svc.Checkout(ctx, r.Name)
				})
			})
			return nil
		}},
		{i18n.S("合并分支到当前…", "merge branch into current…"), "", "merge branch hb", func(a *App) tea.Cmd {
			a.paletteBranchPicker(i18n.S("合并到当前分支", "merge into current"), func(a *App, r git.Ref) tea.Cmd {
				a.mergePrompt(r)
				return nil
			})
			return nil
		}},
		{i18n.S("rebase 到分支…", "rebase onto branch…"), "", "rebase branch", func(a *App) tea.Cmd {
			a.paletteBranchPicker(i18n.S("rebase 到分支", "rebase onto branch"), func(a *App, r git.Ref) tea.Cmd {
				a.rebasePrompt(r)
				return nil
			})
			return nil
		}},
		{i18n.S("cherry-pick 选中提交…", "cherry-pick selected commit…"), "", "cherry-pick pick", func(a *App) tea.Cmd {
			c := a.selectedCommit()
			if c == nil {
				a.setToast(i18n.S("请先在提交区选中一个提交", "select a commit first"), true)
				return nil
			}
			a.confirm(i18n.S("摘取提交 "+c.Short, "cherry-pick "+c.Short), "", "git cherry-pick "+c.Short, false, func(a *App) tea.Cmd {
				return a.runOp("cherry-pick", func(ctx context.Context) (string, error) {
					return a.svc.CherryPick(ctx, c.Hash)
				})
			})
			return nil
		}},
		{i18n.S("revert 选中提交…", "revert selected commit…"), "", "revert undo", func(a *App) tea.Cmd {
			c := a.selectedCommit()
			if c == nil {
				a.setToast(i18n.S("请先在提交区选中一个提交", "select a commit first"), true)
				return nil
			}
			a.confirm(i18n.S("撤销提交 "+c.Short, "revert "+c.Short), "", "git revert "+c.Short, false, func(a *App) tea.Cmd {
				return a.runOp("revert", func(ctx context.Context) (string, error) {
					return a.svc.Revert(ctx, c.Hash)
				})
			})
			return nil
		}},
		{i18n.S("撤销上一次操作…", "undo last action…"), "", "undo cz", func(a *App) tea.Cmd {
			return a.undoLastOp()
		}},
		{i18n.S("最近的 reflog…", "recent reflog…"), "", "reflog history ls", func(a *App) tea.Cmd {
			return a.openReflog()
		}},
		{i18n.S("添加项目…", "add project…"), "", "project add tjxm", func(a *App) tea.Cmd { return a.pickProjectDirCmd() }},
		{i18n.S("添加远程项目（SSH）…", "add remote project (SSH)…"), "", "remote ssh ycxm", func(a *App) tea.Cmd {
			return a.addRemoteProjectPrompt()
		}},
		{i18n.S("切换项目…", "switch project…"), "", "project switch qhxm", func(a *App) tea.Cmd {
			a.openProjectSwitchPicker()
			return nil
		}},
		{i18n.S("添加项目（内置目录选择器）…", "add project (built-in picker)…"), "", "add project builtin picker tjxm", func(a *App) tea.Cmd {
			a.openProjectPicker()
			return nil
		}},
		{i18n.S("新建 worktree…", "new worktree…"), "", "worktree new xj", func(a *App) tea.Cmd {
			p := a.projectByPath(a.currentProjectPath)
			if p == nil {
				a.setToast(i18n.S("请先选择一个项目", "select a project first"), true)
				return nil
			}
			a.newWorktreePrompt(*p)
			return nil
		}},
		{i18n.S("解决冲突…", "resolve conflicts…"), "", "conflict merge jcct", func(a *App) tea.Cmd {
			return a.openConflictPanel()
		}},
		{i18n.S("仓库健康检查…", "repository health…"), "", "health check jk", func(a *App) tea.Cmd {
			return a.openHealthCheckCmd()
		}},
		{i18n.S("多仓库概览…", "repositories overview…"), "", "dashboard projects dck", func(a *App) tea.Cmd {
			return a.openDashboard()
		}},
		{i18n.S("检查更新", "check for updates"), "", "update check jcgx", func(a *App) tea.Cmd {
			if cmd := a.updateCheckCmd(true); cmd != nil {
				return cmd
			}
			a.setToast(i18n.S("本地构建不支持检查更新", "update check needs a release build"), true)
			return nil
		}},
		{i18n.S("合并选中的提交（squash）…", "squash selected commits…"), "", "squash merge selected commits hb", func(a *App) tea.Cmd {
			return a.squashPrompt()
		}},
		{i18n.S("分支区：全部展开分组", "branches: expand all sections"), "", "branch sections expand all fzqk", func(a *App) tea.Cmd {
			for k := range a.collapsed {
				a.collapsed[k] = false
			}
			return nil
		}},
		{i18n.S("分支区：全部折叠分组", "branches: collapse all sections"), "", "branch sections collapse all fzqk", func(a *App) tea.Cmd {
			for _, k := range []string{"projects", "branches", "remote", "tags", "stash"} {
				a.collapsed[k] = true
			}
			return nil
		}},
		{i18n.S("调整布局…", "adjust layout…"), "", "adjust layout resize bjcy", func(a *App) tea.Cmd {
			a.openLayoutMenu()
			return nil
		}},
		{i18n.S("帮助", "help"), "?", "help bz", func(a *App) tea.Cmd {
			a.overlay = overlayHelp
			return nil
		}},
		{i18n.S("退出", "quit"), "q", "quit exit tc", func(a *App) tea.Cmd { return tea.Quit }},
	}
}

// filteredPalette 按输入框内容过滤命令（匹配名称或快捷键，不区分大小写）。
func (a *App) filteredPalette() []paletteCommand {
	all := a.paletteCommands()
	if a.modal == nil || a.modal.kind != modalCommand {
		return all
	}
	q := strings.ToLower(strings.TrimSpace(a.modal.input.Value()))
	if q == "" {
		return all
	}
	out := make([]paletteCommand, 0, len(all))
	for _, c := range all {
		if strings.Contains(strings.ToLower(c.label), q) ||
			strings.Contains(strings.ToLower(c.keys), q) ||
			strings.Contains(strings.ToLower(c.alias), q) {
			out = append(out, c)
		}
	}
	return out
}

// openCommandPalette 打开命令面板（Ctrl+P）。
func (a *App) openCommandPalette() {
	a.modalHover = 0
	stats.Record("palette", 0, true)
	ti := newTextInput(i18n.S("输入命令关键词", "search commands"))
	a.modal = &modal{kind: modalCommand, title: i18n.S("命令面板", "Command palette"), input: ti, hover: -1}
}

// runPaletteCommand 关闭面板并执行命令。
func (a *App) runPaletteCommand(c paletteCommand) tea.Cmd {
	if c.disabled(a) {
		a.modal = nil
		a.setToast(i18n.S("该命令需要先在提交区选中一个提交", "select a commit first"), true)
		return nil
	}
	a.modal = nil
	if c.run != nil {
		return c.run(a)
	}
	return nil
}

// openProjectSwitchPicker 列出已有项目供命令面板键盘切换。
func (a *App) openProjectSwitchPicker() {
	if len(a.projects) == 0 {
		a.setToast(i18n.S("没有项目", "no projects"), false)
		return
	}
	choices := make([]choice, 0, len(a.projects))
	for i, p := range a.projects {
		idx, pf := i, p
		label := pf.Name
		if pf.Path == a.currentProjectPath || pf.Path == a.currentPath {
			label += i18n.S("（当前）", " (current)")
		}
		choices = append(choices, choice{label: label, action: func(a *App) tea.Cmd {
			return a.switchProject(idx)
		}})
	}
	a.choose(i18n.S("切换项目", "switch project"), choices)
}

// paletteBranchPicker 列出本地分支供命令面板使用。
func (a *App) paletteBranchPicker(title string, run func(*App, git.Ref) tea.Cmd) {
	refs := make([]git.Ref, 0, len(a.refs))
	for _, r := range a.refs {
		if r.Kind == git.RefLocal {
			refs = append(refs, r)
		}
	}
	if len(refs) == 0 {
		a.setToast(i18n.S("没有本地分支", "no local branches"), false)
		return
	}
	choices := make([]choice, 0, len(refs))
	for _, r := range refs {
		ref := r
		label := ref.Name
		if ref.Head {
			label += i18n.S("（当前）", " (current)")
		}
		choices = append(choices, choice{label: label, action: func(a *App) tea.Cmd {
			return run(a, ref)
		}})
	}
	a.choose(title, choices)
}

// openThemePicker 列出全部内置主题供选择。
func (a *App) openThemePicker() {
	choices := make([]choice, 0, len(ThemeOrder))
	for _, name := range ThemeOrder {
		n := name
		label := n
		if n == a.themeName {
			label += i18n.S("（当前）", " (current)")
		}
		choices = append(choices, choice{label: label, action: func(a *App) tea.Cmd {
			a.applyThemeSettings(n, a.themeColors)
			a.cfg.Theme = n
			a.saveConfig()
			a.setToast("主题: "+n, false)
			return nil
		}})
	}
	a.choose(i18n.S("选择主题", "choose theme"), choices)
}

// paletteVisibleRows 是命令面板一次显示的列表行数。
// 固定开销：边框 2 + 上下 padding 2 + 标题 1 + 空行 2 + 输入框 1 + 空行/提示 2 = 10 行；
// 高度不足 11 行时隐藏底部提示行，开销降为 9 行。
func paletteVisibleRows(height int) int {
	overhead := 10
	if height < 11 {
		overhead = 9
	}
	rows := height - overhead
	if rows < 1 {
		rows = 1
	}
	if rows > 10 {
		rows = 10
	}
	return rows
}

// paletteGeometry 返回命令面板的绘制几何（clamp 规则与 viewModalOverlay 一致）。
func (a *App) paletteGeometry() (lines []string, x0, y0, boxW int) {
	lines = a.modalBoxLines()
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 = (a.width - boxW) / 2
	y0 = (a.height - len(lines)) / 2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	return
}

// paletteInside 判断坐标是否落在命令面板内（点击面板内空白不关闭面板）。
func (a *App) paletteInside(x, y int) bool {
	if a.modal == nil || a.modal.kind != modalCommand {
		return false
	}
	lines, x0, y0, boxW := a.paletteGeometry()
	if len(lines) == 0 {
		return false
	}
	return x >= x0 && x < x0+boxW && y >= y0 && y < y0+len(lines) && y < a.height
}

// paletteIndexAt 返回坐标对应的命令下标（用于鼠标点击/悬停）。
func (a *App) paletteIndexAt(x, y int) (int, bool) {
	if a.modal == nil || a.modal.kind != modalCommand {
		return 0, false
	}
	lines, x0, y0, boxW := a.paletteGeometry()
	if len(lines) == 0 {
		return 0, false
	}
	// 内容区从边框内一行开始：标题、空行、输入框、空行，之后是列表。
	rel := y - (y0 + 2)
	if rel < 0 || x < x0 || x >= x0+boxW || y >= a.height {
		return 0, false
	}
	idx := rel - 4 + a.modal.listOff
	cmds := a.filteredPalette()
	if idx < 0 || idx >= len(cmds) {
		return 0, false
	}
	// 只命中当前可见行。
	if rel < 4 || rel >= 4+paletteVisibleRows(a.height) {
		return 0, false
	}
	return idx, true
}
