package ui

import (
	"context"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// uncommittedMenuChoices 是「未提交变更」伪行的右键菜单。
func (a *App) uncommittedMenuChoices() []choice {
	return []choice{
		{label: i18n.S("提交…（c）", "commit… (c)"), action: func(a *App) tea.Cmd {
			return a.commitPrompt(false)
		}},
		{label: i18n.S("全部暂存（git add -A）", "stage all (git add -A)"), action: func(a *App) tea.Cmd {
			return a.runOp("add -A", func(ctx context.Context) (string, error) {
				return a.svc.StageAll(ctx)
			})
		}},
		{label: i18n.S("全部取消暂存", "unstage all"), action: func(a *App) tea.Cmd {
			return a.runOp("reset HEAD", func(ctx context.Context) (string, error) {
				return a.svc.UnstageAll(ctx)
			})
		}},
		{submenu: true, label: i18n.S("全部丢弃（危险）", "discard everything (dangerous)"), action: func(a *App) tea.Cmd {
			a.discardAllPrompt()
			return nil
		}},
		{label: i18n.S("刷新状态", "refresh status"), action: func(a *App) tea.Cmd {
			return a.refreshCmd(false)
		}},
	}
}

// openFilesHeaderMenu 是文件区标题行的菜单（作用范围 = 全部）。
func (a *App) openFilesHeaderMenu() {
	if a.filesOwner == "work" {
		a.choose(i18n.S("工作区改动（全部）", "working changes (all)"), a.uncommittedMenuChoices())
		return
	}
	a.choose(i18n.S("文件列表", "files"), []choice{
		{label: i18n.S("全部展开", "expand all"), action: func(a *App) tea.Cmd {
			a.expandAllDirs(true)
			return nil
		}},
		{label: i18n.S("全部折叠", "collapse all"), action: func(a *App) tea.Cmd {
			a.expandAllDirs(false)
			return nil
		}},
	})
}

// expandAllDirs 展开/折叠所有目录。
func (a *App) expandAllDirs(expand bool) {
	var walk func(nodes []*fileNode)
	walk = func(nodes []*fileNode) {
		for _, n := range nodes {
			if n.dir {
				a.expanded[n.path] = expand
				walk(n.children)
			}
		}
	}
	walk(a.fileTree)
	a.rebuildFileRows()
	a.restoreFileSelection()
}

// entriesUnder 收集目录下的全部文件条目（按路径去重）。
func entriesUnder(n *fileNode) []fileEntry {
	var out []fileEntry
	seen := map[string]bool{}
	var walk func(node *fileNode)
	walk = func(node *fileNode) {
		if !node.dir {
			for _, e := range node.entries {
				if !seen[e.path] {
					seen[e.path] = true
					out = append(out, e)
				}
			}
			return
		}
		for _, c := range node.children {
			walk(c)
		}
	}
	walk(n)
	return out
}

// dirMenuChoices 是目录节点的右键菜单（作用范围 = 该目录）。
func (a *App) dirMenuChoices(n *fileNode, working bool) []choice {
	out := []choice{
		{label: i18n.S("展开/折叠", "expand/collapse"), action: func(a *App) tea.Cmd {
			a.toggleFileDir(n)
			return nil
		}},
		{label: i18n.S("复制目录路径", "copy path"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(n.path)
		}},
	}
	if !working {
		return out
	}
	files := entriesUnder(n)
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.path)
	}
	out = append(out,
		choice{label: i18n.S("暂存该目录全部文件", "stage all in directory"), action: func(a *App) tea.Cmd {
			if len(paths) == 0 {
				return nil
			}
			return a.runOp("add "+n.path, func(ctx context.Context) (string, error) {
				return a.svc.Stage(ctx, paths...)
			})
		}},
		choice{label: i18n.S("取消暂存该目录全部文件", "unstage directory"), action: func(a *App) tea.Cmd {
			if len(paths) == 0 {
				return nil
			}
			return a.runOp("unstage "+n.path, func(ctx context.Context) (string, error) {
				return a.svc.Unstage(ctx, paths...)
			})
		}},
		choice{submenu: true, label: i18n.S("丢弃该目录全部改动（危险）", "discard directory changes (dangerous)"), action: func(a *App) tea.Cmd {
			discard := discardPaths(files)
			args := strings.Join(discard, " ")
			a.confirm(i18n.S("丢弃目录 "+n.path+" 的全部改动", "discard all changes under "+n.path),
				i18n.S("该目录相关的暂存、工作区及未跟踪改动将永久丢失。", "Staged, working-tree, and untracked changes will be lost."),
				"git restore --source=HEAD --staged --worktree -- "+args+" && git clean -f -d -- "+args, true, func(a *App) tea.Cmd {
					return a.runOp("discard "+n.path, func(ctx context.Context) (string, error) {
						return a.svc.DiscardAll(ctx, discard...)
					})
				})
			return nil
		}},
	)
	return out
}

// discardAllPrompt 丢弃全部未提交改动（含未跟踪）。
func (a *App) discardAllPrompt() {
	a.confirm(i18n.S("丢弃全部未提交改动（危险）", "discard ALL uncommitted changes (dangerous)"),
		i18n.S("将重置已跟踪改动并删除未跟踪文件，无法恢复。",
			"Resets tracked changes and deletes untracked files. This cannot be undone."),
		"git reset --hard HEAD && git clean -f -d", true, func(a *App) tea.Cmd {
			return a.runOp("discard all", func(ctx context.Context) (string, error) {
				out, err := a.svc.RunGitArgs(ctx, []string{"reset", "--hard", "HEAD"})
				if err != nil {
					return out, err
				}
				out2, err := a.svc.RunGitArgs(ctx, []string{"clean", "-f", "-d"})
				return out + out2, err
			})
		})
}

// openBranchesHeaderMenu 是 BRANCHES 标题的整体菜单。
// openProjectMenu 以 focus 项目为基准生成菜单（-1 表示当前项目）。
func (a *App) openProjectMenu(focus int) {
	if focus < 0 || focus >= len(a.projects) {
		focus = a.projectIndex(a.currentPath)
	}
	if focus >= 0 {
		a.projectSel = focus
	}
	title := i18n.S("项目 "+a.svc.Name(), "projects")
	if focus >= 0 {
		title = i18n.S("项目 "+a.projects[focus].Name, "project "+a.projects[focus].Name)
	}
	choices := []choice{
		{submenu: true, label: i18n.S("添加项目…", "add project..."), action: func(a *App) tea.Cmd {
			a.setToast(i18n.S("请在弹出的系统对话框中选择项目目录…", "choose a project directory in the system dialog..."), false)
			return a.pickProjectDirCmd()
		}},
		{submenu: true, label: i18n.S("添加远程项目（SSH）…", "add remote project (SSH)..."), action: func(a *App) tea.Cmd {
			return a.addRemoteProjectPrompt()
		}},
	}
	if focus >= 0 && a.projects[focus].Path != a.currentPath {
		p := a.projects[focus]
		choices = append(choices, choice{label: i18n.S("切换到 "+p.Name, "switch to "+p.Name), action: func(a *App) tea.Cmd {
			return a.switchProject(a.projectIndex(p.Path))
		}})
	}
	for i, p := range a.projects {
		if i == focus || p.Path == a.currentPath {
			continue
		}
		p := p
		choices = append(choices, choice{label: i18n.S("切换到 "+p.Name, "switch to "+p.Name), action: func(a *App) tea.Cmd {
			return a.switchProject(a.projectIndex(p.Path))
		}})
	}
	if focus >= 0 {
		p := a.projects[focus]
		if len(a.worktrees[p.Path]) > 1 {
			expanded := !a.projectCollapsed[p.Path]
			label := i18n.S("展开 worktree", "expand worktrees")
			if expanded {
				label = i18n.S("折叠 worktree", "collapse worktrees")
			}
			choices = append(choices, choice{label: label, action: func(a *App) tea.Cmd {
				a.toggleProjectExpanded(p.Path)
				return nil
			}})
		}
		// worktree 与文件管理器都依赖本地路径，远程项目不提供。
		if !isRemoteProject(p.Path) {
			prunePath := p.Path
			choices = append(choices,
				choice{submenu: true, label: i18n.S("新建 worktree…", "new worktree..."), action: func(a *App) tea.Cmd {
					a.newWorktreePrompt(p)
					return nil
				}},
				choice{label: i18n.S("清理失效 worktree 记录（prune）", "prune invalid worktrees"), action: func(a *App) tea.Cmd {
					return a.runOp("worktree prune", func(ctx context.Context) (string, error) {
						baseSvc, err := a.openRepo(prunePath)
						if err != nil {
							return "", err
						}
						return baseSvc.PruneWorktrees(ctx)
					})
				}},
				choice{label: i18n.S("在文件管理器中打开", "open in file manager"), action: func(a *App) tea.Cmd {
					return a.openInFileManager(p.Path)
				}},
			)
		}
		if len(a.projects) > 1 {
			choices = append(choices, choice{label: i18n.S("移除项目 "+p.Name, "remove project "+p.Name), action: func(a *App) tea.Cmd {
				return a.removeProject(p)
			}})
		}
	}
	a.choose(title, choices)
}

// openWorktreeMenu 是项目区 worktree 子行的右键菜单。
func (a *App) openWorktreeMenu(projectPath string, wt git.Worktree) {
	choices := []choice{}
	invalid := worktreeInvalid(wt)
	if wt.Path != a.currentPath && !invalid {
		choices = append(choices, choice{label: i18n.S("切换到此 worktree", "switch to this worktree"), action: func(a *App) tea.Cmd {
			return a.switchToWorktree(projectPath, wt.Path)
		}})
	}
	if !invalid {
		wtPath := wt.Path
		choices = append(choices, choice{label: i18n.S("在文件管理器中打开", "open in file manager"), action: func(a *App) tea.Cmd {
			return a.openInFileManager(wtPath)
		}})
		// 主 worktree 不会被 prune，锁定它没有意义。
		if !wt.Main {
			if wt.Locked {
				choices = append(choices, choice{label: i18n.S("解锁 worktree", "unlock worktree"), action: func(a *App) tea.Cmd {
					return a.runOp("worktree unlock "+filepath.Base(wtPath), func(ctx context.Context) (string, error) {
						baseSvc, err := a.openRepo(projectPath)
						if err != nil {
							return "", err
						}
						return baseSvc.UnlockWorktree(ctx, wtPath)
					})
				}})
			} else {
				choices = append(choices, choice{label: i18n.S("锁定 worktree", "lock worktree"), action: func(a *App) tea.Cmd {
					return a.runOp("worktree lock "+filepath.Base(wtPath), func(ctx context.Context) (string, error) {
						baseSvc, err := a.openRepo(projectPath)
						if err != nil {
							return "", err
						}
						return baseSvc.LockWorktree(ctx, wtPath, "")
					})
				}})
			}
		}
	}
	if invalid {
		choices = append(choices, choice{label: i18n.S("清理失效 worktree 记录", "prune invalid worktree"), action: func(a *App) tea.Cmd {
			return a.runOp("worktree prune", func(ctx context.Context) (string, error) {
				baseSvc, err := a.openRepo(projectPath)
				if err != nil {
					return "", err
				}
				return baseSvc.PruneWorktrees(ctx)
			})
		}})
	}
	if p := a.projectByPath(projectPath); p != nil && !invalid {
		p := *p
		choices = append(choices,
			choice{submenu: true, label: i18n.S("新建 worktree…", "new worktree..."), action: func(a *App) tea.Cmd {
				a.newWorktreePrompt(p)
				return nil
			}},
		)
	}
	// 当前打开的 worktree 也提供删除入口：确认后先切回父项目主路径再执行删除。
	if !wt.Main && !invalid {
		path := wt.Path
		isCurrent := path == a.currentPath
		choices = append(choices, choice{submenu: true, label: i18n.S("删除 worktree（危险）", "delete worktree (dangerous)"), action: func(a *App) tea.Cmd {
			desc := i18n.S("会删除该工作树目录及其中未提交改动。", "Deletes the worktree directory and its uncommitted changes.")
			if isCurrent {
				desc = i18n.S("当前正打开该 worktree，删除后会切换到主项目。该工作树目录及其中未提交改动也会被删除。",
					"You are viewing this worktree; it will switch back to the main project. The worktree directory and its uncommitted changes will be deleted.")
			}
			a.confirm(i18n.S("删除 worktree "+filepath.Base(path), "delete worktree "+filepath.Base(path)),
				desc,
				"git worktree remove --force "+path, true, func(a *App) tea.Cmd {
					a.pendingRemoveWorktreePath = path
					a.pendingRemoveWorktreeProject = projectPath
					return a.runOp("remove worktree "+filepath.Base(path), func(ctx context.Context) (string, error) {
						baseSvc, err := a.openRepo(projectPath)
						if err != nil {
							return "", err
						}
						return baseSvc.RemoveWorktree(ctx, path, true)
					})
				})
			return nil
		}})
	}
	choices = append(choices, choice{label: i18n.S("复制路径", "copy path"), action: func(a *App) tea.Cmd {
		return a.copyToClipboard(wt.Path)
	}})
	a.choose(i18n.S("worktree "+worktreeLabel(wt), "worktree "+worktreeLabel(wt)), choices)
}

// openInFileManager 用系统文件管理器打开目录，失败时提示。
func (a *App) openInFileManager(path string) tea.Cmd {
	if isRemoteProject(path) {
		a.setToast(i18n.S("远程项目没有本地目录可打开", "remote project has no local directory"), true)
		return nil
	}
	if a.openDir == nil {
		a.setToast(i18n.S("当前环境不支持打开文件管理器", "file manager is unavailable"), true)
		return nil
	}
	if err := a.openDir(path); err != nil {
		a.setToast(i18n.S("打开文件管理器失败: ", "open file manager failed: ")+firstLine(err.Error()), true)
	}
	return nil
}
