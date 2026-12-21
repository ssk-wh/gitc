package ui

import (
	"context"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// projectByPath 返回路径对应的项目。
func (a *App) projectByPath(path string) *projectEntry {
	for i := range a.projects {
		if a.projects[i].Path == path {
			return &a.projects[i]
		}
	}
	return nil
}

// newWorktreePrompt 输入路径与新分支名创建 worktree。
func (a *App) newWorktreePrompt(p projectEntry) {
	base := filepath.Join(filepath.Dir(p.Path), p.Name+"-wt")
	branchName := "wt/" + strings.ReplaceAll(p.Name, " ", "-")
	iw := a.width - 8
	if iw > 120 {
		iw = 120
	}
	if iw < 24 {
		iw = 24
	}
	iw -= 6
	if iw < 12 {
		iw = 12
	}
	pathInput := newTextInput("")
	pathInput.Prompt = "路  径："
	pathInput.PromptStyle = styleAccent
	pathInput.Width = iw
	pathInput.SetValue(base)
	pathInput.CursorEnd()
	pathInput.Focus()
	branchInput := newTextInput("")
	branchInput.Prompt = "分支名："
	branchInput.PromptStyle = styleAccent
	branchInput.Width = iw
	branchInput.SetValue(branchName)
	branchInput.CursorEnd()
	branchInput.Blur()
	a.modal = &modal{
		kind:   modalWorktree,
		title:  i18n.S("新建 worktree（Ctrl+S 创建）", "new worktree (Ctrl+S creates)"),
		input:  pathInput,
		input2: branchInput,
		onSubmit2: func(a *App, path, branch string) tea.Cmd {
			if path == "" || branch == "" {
				a.setToast(i18n.S("worktree 路径和分支名都不能为空", "worktree path and branch are required"), true)
				return nil
			}
			baseSvc, err := a.openRepo(p.Path)
			if err != nil {
				a.setToast(i18n.S("打开项目失败: ", "open project failed: ")+firstLine(err.Error()), true)
				return nil
			}
			return a.runOp("worktree add", func(ctx context.Context) (string, error) {
				return baseSvc.AddWorktree(ctx, path, branch)
			})
		},
	}
}

func (a *App) openBranchesHeaderMenu() {
	a.choose(i18n.S("分支（整体操作）", "branches (overall)"), []choice{
		{label: i18n.S("全部展开", "expand all"), action: func(a *App) tea.Cmd {
			for k := range a.collapsed {
				a.collapsed[k] = false
			}
			return nil
		}},
		{label: i18n.S("全部折叠", "collapse all"), action: func(a *App) tea.Cmd {
			for _, k := range []string{"projects", "branches", "remote", "tags", "stash"} {
				a.collapsed[k] = true
			}
			return nil
		}},
		{label: i18n.S("抓取", "fetch"), action: func(a *App) tea.Cmd { return a.fetch(false) }},
		{label: i18n.S("抓取并清理", "fetch --prune"), action: func(a *App) tea.Cmd { return a.fetch(true) }},
	})
}

// openContentHeaderMenu 是 CONTENT 标题的整体菜单。
func (a *App) openContentHeaderMenu() {
	a.choose(i18n.S("内容（整体操作）", "content (overall)"), []choice{
		{label: i18n.S("滚动到顶部", "scroll to top"), action: func(a *App) tea.Cmd {
			a.content.offset = 0
			return nil
		}},
		{label: i18n.S("滚动到底部", "scroll to bottom"), action: func(a *App) tea.Cmd {
			a.content.offset = len(a.content.lines)
			a.clampContentScroll()
			return nil
		}},
		{label: i18n.S("复制全部内容", "copy all content"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(strings.Join(a.content.lines, "\n"))
		}},
	})
}

// openSectionMenu 是分组标题的右键菜单（作用范围 = 该分组）。
func (a *App) openSectionMenu(section string) {
	name := strings.ToUpper(section)
	choices := []choice{
		{label: i18n.S("展开本组", "expand section"), action: func(a *App) tea.Cmd {
			a.collapsed[section] = false
			return nil
		}},
		{label: i18n.S("折叠本组", "collapse section"), action: func(a *App) tea.Cmd {
			a.collapsed[section] = true
			return nil
		}},
	}
	switch section {
	case "branches":
		choices = append(choices,
			choice{submenu: true, label: i18n.S("新建分支", "new branch"), action: func(a *App) tea.Cmd {
				a.newBranchPrompt("HEAD")
				return nil
			}},
		)
	case "remote":
		choices = append(choices,
			choice{label: i18n.S("抓取", "fetch"), action: func(a *App) tea.Cmd { return a.fetch(false) }},
			choice{label: i18n.S("抓取并清理", "fetch --prune"), action: func(a *App) tea.Cmd { return a.fetch(true) }},
		)
	case "tags":
		choices = append(choices,
			choice{submenu: true, label: i18n.S("在 HEAD 打标签", "tag HEAD"), action: func(a *App) tea.Cmd {
				a.promptText(i18n.S("打标签：第一行标签名，第二行备注（Ctrl+S 创建）", "tag: name on line 1, message on line 2 (Ctrl+S creates)"), "v1.0", "", func(a *App, v string) tea.Cmd {
					name, msg := parseTagInput(v)
					if name == "" {
						return nil
					}
					return a.runOp("tag "+name, func(ctx context.Context) (string, error) {
						return a.svc.CreateTag(ctx, name, "HEAD", msg)
					})
				})
				return nil
			}},
		)
	case "stash":
		choices = append(choices,
			choice{submenu: true, label: i18n.S("新建储藏", "new stash"), action: func(a *App) tea.Cmd {
				return a.stashPrompt()
			}},
		)
	}
	a.choose(i18n.S("分组 ", "section ")+name, choices)
}

// openCommandsHeaderMenu 是命令历史标题的菜单。
func (a *App) openCommandsHeaderMenu() {
	a.choose(i18n.S("命令历史（整体操作）", "command history (overall)"), []choice{
		{label: i18n.S("打开命令输出界面", "open command output"), action: func(a *App) tea.Cmd {
			a.openCommandOutput()
			return nil
		}},
		{label: i18n.S("复制全部", "copy all"), action: func(a *App) tea.Cmd {
			lines := make([]string, 0, len(a.commands))
			for _, e := range a.commands {
				lines = append(lines, e.at.Format("15:04:05")+"  "+sanitize.Secrets(sanitize.Line(e.line)))
			}
			return a.copyToClipboard(strings.Join(lines, string(rune(10))))
		}},
		{label: i18n.S("清空", "clear"), action: func(a *App) tea.Cmd {
			a.commands = nil
			a.cmdOffset = 0
			if a.pane == PaneLog {
				a.pane = PaneCommits
			}
			return nil
		}},
		{label: i18n.S("刷新状态", "refresh"), action: func(a *App) tea.Cmd {
			return a.refreshCmd(false)
		}},
	})
}

// openInfoHeaderMenu 是提交信息标题的菜单。
func (a *App) openInfoHeaderMenu() {
	choices := []choice{
		{label: i18n.S("滚动到顶部", "scroll to top"), action: func(a *App) tea.Cmd {
			a.infoOff = 0
			return nil
		}},
		{label: i18n.S("滚动到底部", "scroll to bottom"), action: func(a *App) tea.Cmd {
			a.infoOff = a.infoLineCount()
			a.clampInfoOffset()
			return nil
		}},
	}
	if c := a.selectedCommit(); c != nil && !a.onDirtyRow() {
		subject := c.Subject
		sha := c.Hash
		choices = append(choices,
			choice{label: i18n.S("复制提交标题", "copy title"), action: func(a *App) tea.Cmd {
				return a.copyToClipboard(subject)
			}},
			choice{label: i18n.S("复制完整 sha", "copy sha"), action: func(a *App) tea.Cmd {
				return a.copyToClipboard(sha)
			}},
			choice{label: i18n.S("复制短 sha", "copy short sha"), action: func(a *App) tea.Cmd {
				return a.copyToClipboard(shortSHA(sha))
			}},
			choice{submenu: true, label: i18n.S("查看完整详情", "view full details"), action: func(a *App) tea.Cmd {
				return a.openCommitDetail(sha)
			}},
		)
	}
	a.choose(i18n.S("提交信息（整体操作）", "commit info (overall)"), choices)
}
