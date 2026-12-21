package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// choiceLabel 返回菜单项的显示文本；需要下一级确认/输入/子菜单的项追加“…”标识。
func choiceLabel(c choice) string {
	label := c.label
	if c.submenu && !strings.HasSuffix(label, "…") && !strings.HasSuffix(label, "...") {
		label += "…"
	}
	return label
}

// openContextMenu 为当前面板的选中项弹出上下文菜单（键盘 b / 鼠标右键）。
func (a *App) openContextMenu() tea.Cmd {
	switch a.pane {
	case PaneProjects:
		rows := a.projectRows()
		if a.projectSel >= 0 && a.projectSel < len(rows) {
			r := rows[a.projectSel]
			if r.worktree != nil {
				a.openWorktreeMenu(r.project.Path, *r.worktree)
			} else {
				a.openProjectMenu(a.projectIndex(r.project.Path))
			}
		} else {
			a.openProjectMenu(-1)
		}
	case PaneBranches:
		it := a.selectedSideItem()
		if it == nil {
			return nil
		}
		if it.kind == sideTag {
			a.choose(a.branchMenuTitle(it), a.tagMenuChoices(it.ref))
			return nil
		}
		a.choose(a.branchMenuTitle(it), a.branchMenuChoices(it))
	case PaneCommits:
		if a.onDirtyRow() {
			a.choose(i18n.S("未提交的改动", "uncommitted changes"), a.uncommittedMenuChoices())
			return nil
		}
		c := a.selectedCommit()
		if c == nil {
			return nil
		}
		a.choose(fmt.Sprintf(i18n.S("提交 %s", "commit %s"), c.Short), a.commitMenuChoices(c))
	case PaneChanges:
		n := a.selectedChangeNode()
		if n == nil {
			a.choose(i18n.S("工作区改动（全部）", "working changes (all)"), a.uncommittedMenuChoices())
			return nil
		}
		if n.dir {
			a.choose(fmt.Sprintf(i18n.S("目录 %s", "directory %s"), sanitize.Line(n.path)), a.dirMenuChoices(n, true))
			return nil
		}
		if f := a.selectedChangeEntry(); f != nil {
			a.choose(fmt.Sprintf(i18n.S("文件 %s", "file %s"), sanitize.Line(f.path)), a.fileMenuChoices(*f, true))
		}
		return nil
	case PaneFiles:
		n := a.selectedFileNode()
		if n == nil {
			a.openFilesHeaderMenu()
			return nil
		}
		if n.dir {
			a.choose(fmt.Sprintf(i18n.S("目录 %s", "directory %s"), sanitize.Line(n.path)), a.dirMenuChoices(n, a.filesOwner == "work"))
			return nil
		}
		a.choose(fmt.Sprintf(i18n.S("文件 %s", "file %s"), sanitize.Line(n.path)), a.fileNodeMenuChoices(n, a.filesOwner == "work"))
	case PaneContent:
		a.openContentHeaderMenu()
	case PaneLog:
		a.openCommandsHeaderMenu()
	case PaneInfo:
		a.openInfoHeaderMenu()
	}
	return nil
}

// remoteRefForBranch 返回本地分支对应的远端跟踪引用。
func (a *App) remoteRefForBranch(ref git.Ref) (git.Ref, bool) {
	name := ref.Upstream
	if name == "" {
		name = "origin/" + ref.Name
	}
	for _, r := range a.refs {
		if r.Kind == git.RefRemote && r.Name == name {
			return r, true
		}
	}
	return git.Ref{}, false
}

func refIdentity(ref git.Ref) string {
	if ref.FullName != "" {
		return ref.FullName
	}
	return ref.Name
}

// tagMenuChoices 生成标签菜单；固定展示推送与本地/远端删除入口，不查询远端状态。
func (a *App) tagMenuChoices(ref git.Ref) []choice {
	name := ref.Name
	return []choice{
		{label: i18n.S("检出该标签", "checkout tag"), action: func(a *App) tea.Cmd {
			return a.runOp("checkout "+ref.Name, func(ctx context.Context) (string, error) {
				return a.svc.Checkout(ctx, refIdentity(ref))
			})
		}},
		{submenu: true, label: i18n.S("推送标签到 origin", "push tag"), action: func(a *App) tea.Cmd {
			return a.pushTag(ref)
		}},
		{submenu: true, label: i18n.S("删除标签", "delete tag"), action: func(a *App) tea.Cmd {
			return a.sidebarDelete(&sideItem{kind: sideTag, ref: ref})
		}},
		{submenu: true, label: i18n.S("删除远端标签（origin）", "delete remote tag (origin)"), action: func(a *App) tea.Cmd {
			a.confirm(i18n.S("删除远端标签 "+name, "delete remote tag "+name),
				i18n.S("会从 origin 删除该标签，不可恢复。", "Deletes the tag from origin; this cannot be undone."),
				"git push origin :refs/tags/"+name, true, func(a *App) tea.Cmd {
					return a.runOp("delete remote tag "+name, func(ctx context.Context) (string, error) {
						return a.svc.RunGitArgs(ctx, []string{"push", "origin", ":refs/tags/" + name})
					})
				})
			return nil
		}},
		{label: i18n.S("复制名称", "copy name"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(ref.Name)
		}},
	}
}

func (a *App) branchMenuTitle(it *sideItem) string {
	if it.kind == sideStash {
		return i18n.S("Stash "+it.stash.Selector, "stash "+it.stash.Selector)
	}
	kind := map[sideKind]string{
		sideBranch: i18n.S("本地分支", "local branch"),
		sideRemote: i18n.S("远端分支", "remote branch"),
		sideTag:    i18n.S("标签", "tag"),
	}[it.kind]
	return kind + " " + it.ref.Name
}

// isCurrentBranch 判断本地分支是否为当前检出分支。
func (a *App) isCurrentBranch(ref git.Ref) bool {
	if ref.Kind != git.RefLocal {
		return false
	}
	if ref.Head {
		return true
	}
	return a.status.Branch != "" && ref.Name == a.status.Branch
}

// pullMenuChoices 拉取当前分支最新提交：普通 merge 与 rebase 两种方式。
func (a *App) pullMenuChoices() []choice {
	return []choice{
		{label: i18n.S("拉取最新提交", "pull latest"), action: func(a *App) tea.Cmd {
			return a.pullWith(false)
		}},
		{label: i18n.S("拉取最新提交（rebase）", "pull latest (rebase)"), action: func(a *App) tea.Cmd {
			return a.pullWith(true)
		}},
	}
}

func (a *App) branchMenuChoices(it *sideItem) []choice {
	ref := it.ref
	switch it.kind {
	case sideBranch:
		out := []choice{}
		if a.isCurrentBranch(ref) {
			// 拉取只作用于当前分支，只在当前分支菜单里显示。
			out = append(out, a.pullMenuChoices()...)
		}
		out = append(out, []choice{
			{label: i18n.S("检出该分支", "checkout"), action: func(a *App) tea.Cmd {
				if ref.Head {
					a.setToast(i18n.S("已在当前分支", "already on this branch"), false)
					return nil
				}
				return a.runOp("checkout "+ref.Name, func(ctx context.Context) (string, error) {
					return a.svc.Checkout(ctx, ref.Name)
				})
			}},
			{submenu: true, label: i18n.S("基于该分支新建并检出", "new branch here"), action: func(a *App) tea.Cmd {
				start := ref.Name
				a.newBranchPrompt(start)
				return nil
			}},
			{submenu: true, label: i18n.S("重命名", "rename"), action: func(a *App) tea.Cmd {
				a.renameBranchPrompt(ref)
				return nil
			}},
			{submenu: true, label: i18n.S("删除（安全）", "delete (safe)"), action: func(a *App) tea.Cmd {
				return a.sidebarDelete(&sideItem{kind: sideBranch, ref: ref})
			}},
			{submenu: true, label: i18n.S("强制删除", "force delete"), action: func(a *App) tea.Cmd {
				a.forceDeleteBranch(ref)
				return nil
			}},
			{submenu: true, label: i18n.S("合并到当前分支", "merge into current"), action: func(a *App) tea.Cmd {
				a.mergePrompt(ref)
				return nil
			}},
			{submenu: true, label: i18n.S("将当前分支变基到该分支", "rebase current onto this"), action: func(a *App) tea.Cmd {
				a.rebasePrompt(ref)
				return nil
			}},
			{label: i18n.S("只看该分支的提交", "show commits of this branch"), action: func(a *App) tea.Cmd {
				return a.setBranchFilter(refIdentity(ref), "", ref.Name)
			}},
			{submenu: true, label: i18n.S("设为当前分支上游", "set as upstream"), action: func(a *App) tea.Cmd {
				cur := a.status.Branch
				if cur == "" {
					a.setToast(i18n.S("当前为分离 HEAD，无法设置上游", "detached HEAD; cannot set upstream"), true)
					return nil
				}
				def := "origin/" + ref.Name
				a.prompt(i18n.S("上游引用（默认 "+def+"）", "upstream (default "+def+")"), def, def, func(a *App, v string) tea.Cmd {
					v = strings.TrimSpace(v)
					if v == "" {
						return nil
					}
					return a.runOp("set-upstream "+v, func(ctx context.Context) (string, error) {
						return a.svc.SetUpstream(ctx, cur, v)
					})
				})
				return nil
			}},
		}...)
		if !ref.Head {
			out = append(out, choice{submenu: true, label: i18n.S("对比与当前分支", "compare with current"), action: func(a *App) tea.Cmd {
				return a.compareBranchCmd(ref)
			}})
		}
		if ref.Upstream != "" {
			name := ref.Name
			out = append(out, choice{label: i18n.S("取消上游（"+ref.Upstream+"）", "unset upstream ("+ref.Upstream+")"), action: func(a *App) tea.Cmd {
				return a.runOp("unset-upstream "+name, func(ctx context.Context) (string, error) {
					return a.svc.UnsetUpstream(ctx, name)
				})
			}})
		}
		remote, hasRemote := a.remoteRefForBranch(ref)
		if !hasRemote {
			out = append(out, choice{label: i18n.S("推送该分支到 origin", "push to origin"), action: func(a *App) tea.Cmd {
				name := ref.Name
				return a.runOp("push "+name, func(ctx context.Context) (string, error) {
					return a.svc.RunGitArgs(ctx, []string{"push", "origin", name})
				})
			}})
		} else if remote.Target != ref.Target {
			out = append(out,
				choice{label: i18n.S("推送该分支到 origin", "push to origin"), action: func(a *App) tea.Cmd {
					name := ref.Name
					return a.runOp("push "+name, func(ctx context.Context) (string, error) {
						return a.svc.RunGitArgs(ctx, []string{"push", "origin", name})
					})
				}},
				choice{submenu: true, label: i18n.S("强制推送（--force-with-lease）", "force push (with-lease)"), action: func(a *App) tea.Cmd {
					name := ref.Name
					a.confirm(i18n.S("强制推送 "+name, "force push "+name),
						i18n.S("将覆盖远端分支，使用 --force-with-lease 保护。", "Overwrites remote branch using --force-with-lease."),
						"git push --force-with-lease origin "+name, true, func(a *App) tea.Cmd {
							return a.runOp("push --force-with-lease "+name, func(ctx context.Context) (string, error) {
								return a.svc.RunGitArgs(ctx, []string{"push", "--force-with-lease", "origin", name})
							})
						})
					return nil
				}},
			)
		}
		out = append(out, choice{label: i18n.S("复制分支名", "copy branch name"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(ref.Name)
		}})
		return out
	case sideRemote:
		out := []choice{}
		if a.status.Upstream != "" && ref.Name == a.status.Upstream {
			// 该远端分支就是当前分支的上游时，可直接拉取。
			out = append(out, a.pullMenuChoices()...)
		}
		out = append(out, []choice{
			{label: i18n.S("检出/创建跟踪分支 "+ref.Name, "checkout tracking "+ref.Name), action: func(a *App) tea.Cmd {
				return a.sidebarEnter(&sideItem{kind: sideRemote, ref: ref})
			}},
			{submenu: true, label: i18n.S("合并到当前分支", "merge into current"), action: func(a *App) tea.Cmd {
				a.mergePrompt(ref)
				return nil
			}},
			{submenu: true, label: i18n.S("将当前分支变基到该分支", "rebase current onto this"), action: func(a *App) tea.Cmd {
				a.rebasePrompt(ref)
				return nil
			}},
			{label: i18n.S("对比与当前分支", "compare with current"), action: func(a *App) tea.Cmd {
				return a.compareBranchCmd(ref)
			}},
			{submenu: true, label: i18n.S("设为当前分支上游", "set as upstream"), action: func(a *App) tea.Cmd {
				cur := a.status.Branch
				if cur == "" {
					a.setToast(i18n.S("当前为分离 HEAD，无法设置上游", "detached HEAD; cannot set upstream"), true)
					return nil
				}
				target := refIdentity(ref)
				return a.runOp("set-upstream "+target, func(ctx context.Context) (string, error) {
					return a.svc.SetUpstream(ctx, cur, target)
				})
			}},
			{submenu: true, label: i18n.S("删除远端分支", "delete remote branch"), action: func(a *App) tea.Cmd {
				return a.sidebarDelete(&sideItem{kind: sideRemote, ref: ref})
			}},
			{label: i18n.S("复制名称", "copy name"), action: func(a *App) tea.Cmd {
				return a.copyToClipboard(ref.Name)
			}},
		}...)
		return out
	case sideTag:
		return a.tagMenuChoices(ref)
	case sideProject:
		var out []choice
		if it.project.Path != a.currentPath {
			out = append(out, choice{label: i18n.S("切换到该项目", "switch to project"), action: func(a *App) tea.Cmd {
				return a.switchProject(a.projectIndex(it.project.Path))
			}})
		}
		if it.project.Path != a.currentPath {
			out = append(out, choice{label: i18n.S("移除该项目", "remove project"), action: func(a *App) tea.Cmd {
				return a.removeProject(it.project)
			}})
		}
		out = append(out, choice{label: i18n.S("复制路径", "copy path"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(it.project.Path)
		}})
		return out
	case sideStash:
		st := it.stash
		return []choice{
			{submenu: true, label: i18n.S("查看内容", "view"), action: func(a *App) tea.Cmd {
				return a.openStashDiff(st)
			}},
			{label: i18n.S("应用", "apply"), action: func(a *App) tea.Cmd {
				return a.runOp("stash apply", func(ctx context.Context) (string, error) {
					return a.svc.StashApply(ctx, st.Hash)
				})
			}},
			{label: i18n.S("弹出", "pop"), action: func(a *App) tea.Cmd {
				return a.runOp("stash pop", func(ctx context.Context) (string, error) {
					return a.svc.StashPop(ctx, st.Hash)
				})
			}},
			{submenu: true, label: i18n.S("删除", "drop"), action: func(a *App) tea.Cmd {
				return a.stashAction(st, "drop")
			}},
		}
	}
	return nil
}
