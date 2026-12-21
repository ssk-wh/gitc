package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

func (a *App) commitActions(c *git.Commit) []choice {
	var out []choice
	if c == nil {
		return out
	}
	out = append(out,
		choice{submenu: true, label: i18n.S("在此提交新建分支并检出", "new branch here & checkout"), action: func(a *App) tea.Cmd {
			a.newBranchPrompt(c.Hash)
			return nil
		}},
		choice{submenu: true, label: i18n.S("检出此提交（分离 HEAD）", "checkout this commit (detached)"), action: func(a *App) tea.Cmd {
			a.confirm(i18n.S("检出 "+c.Short, "checkout "+c.Short),
				i18n.S("将进入分离 HEAD 状态，可随时检出其他分支返回。", "Detached HEAD; checkout a branch to return."),
				"git checkout "+c.Hash, false, func(a *App) tea.Cmd {
					return a.runOp("checkout "+c.Short, func(ctx context.Context) (string, error) {
						return a.svc.Checkout(ctx, c.Hash)
					})
				})
			return nil
		}},
		choice{submenu: true, label: i18n.S("在此提交打标签", "tag this commit"), action: func(a *App) tea.Cmd {
			a.handleGraphKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
			return nil
		}},
		choice{label: i18n.S("复制完整 sha", "copy full sha"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(c.Hash)
		}},
	)
	return out
}

func (a *App) newBranchPrompt(start string) {
	title := i18n.S("新分支名（创建并检出）", "new branch name (create and checkout)")
	if start != "" {
		title = i18n.S("新分支名（基于 "+shortSHA(start)+" 创建并检出）", "new branch name (from "+shortSHA(start)+")")
	}
	a.prompt(title, "feature/x", "", func(a *App, v string) tea.Cmd {
		name := strings.TrimSpace(v)
		if name == "" {
			return nil
		}
		return a.runOp("checkout -b "+name, func(ctx context.Context) (string, error) {
			return a.svc.CreateBranch(ctx, name, start, true)
		})
	})
}

func shortSHA(s string) string {
	if len(s) > 7 && !strings.ContainsAny(s, "/ ") {
		return s[:7]
	}
	return s
}

func (a *App) doReset(sha string, mode git.ResetMode) tea.Cmd {
	cmd := "git reset " + string(mode) + " " + sha
	run := func(a *App) tea.Cmd {
		return a.runOp("reset "+string(mode), func(ctx context.Context) (string, error) {
			return a.svc.Reset(ctx, sha, mode)
		})
	}
	if mode == git.ResetHard {
		a.confirm(i18n.S("reset --hard（危险）", "reset --hard (dangerous)"),
			i18n.S("将丢弃工作区与索引中的全部改动。可用 reflog 找回提交，但未提交改动无法恢复。",
				"All worktree and index changes will be lost. Commits can be recovered via reflog."),
			cmd, true, run)
		return nil
	}
	a.confirm(i18n.S("重置当前分支", "reset current branch"),
		i18n.S("将移动当前分支指针；可用 reflog 恢复。", "Move current branch pointer; recoverable via reflog."),
		cmd, false, run)
	return nil
}

// handleSidebarKey 处理侧栏按键。
func (a *App) handleSidebarKey(k tea.KeyMsg) (tea.Cmd, bool) {
	it := a.selectedSideItem()
	switch k.String() {
	case "]", "l":
		a.jumpSection(1)
		return nil, true
	case "[", "h":
		a.jumpSection(-1)
		return nil, true
	case "-":
		if it := a.selectedSideItem(); it != nil {
			a.collapsed[it.section] = true
			a.toggleSection(it.section)
			a.toggleSection(it.section)
		}
		return nil, true
	case "+", "=":
		if it := a.selectedSideItem(); it != nil {
			a.collapsed[it.section] = false
		}
		return nil, true
	case "enter":
		return a.sidebarEnter(it), true
	case " ":
		if it != nil && it.kind == sideStash {
			return a.runOp("stash apply", func(ctx context.Context) (string, error) {
				return a.svc.StashApply(ctx, it.stash.Hash)
			}), true
		}
		return a.sidebarSpace(it), true
	case "d":
		return a.sidebarDelete(it), true
	case "D":
		if it != nil && it.kind == sideBranch && !it.ref.Head {
			name := it.ref.Name
			a.confirm(i18n.S("强制删除分支 "+name+"（危险）", "force delete branch "+name+" (dangerous)"),
				i18n.S("即使分支未合并也会删除。可用 reflog 恢复。", "Deletes even if unmerged. Recoverable via reflog."),
				"git branch -D "+name, true, func(a *App) tea.Cmd {
					return a.runOp("branch -D "+name, func(ctx context.Context) (string, error) {
						return a.svc.DeleteBranch(ctx, name, true)
					})
				})
			return nil, true
		}
	case "r":
		if it != nil && it.kind == sideBranch {
			a.renameBranchPrompt(it.ref)
			return nil, true
		}
	case "m":
		if it != nil && (it.kind == sideBranch || it.kind == sideRemote) {
			a.mergePrompt(it.ref)
			return nil, true
		}
	case "B":
		if it != nil && (it.kind == sideBranch || it.kind == sideRemote) {
			a.rebasePrompt(it.ref)
			return nil, true
		}
	case "o":
		if it != nil && it.kind == sideStash {
			return a.stashAction(it.stash, "pop"), true
		}
	case "n":
		a.newBranchPrompt("HEAD")
		return nil, true
	}
	return nil, false
}

func (a *App) sidebarEnter(it *sideItem) tea.Cmd {
	if it == nil {
		return nil
	}
	switch it.kind {
	case sideProject:
		return a.switchProject(a.projectIndex(it.project.Path))
	case sideBranch:
		if it.ref.Head {
			a.setToast(i18n.S("已在当前分支", "already on this branch"), false)
			return nil
		}
		return a.runOp("checkout "+it.ref.Name, func(ctx context.Context) (string, error) {
			return a.svc.Checkout(ctx, it.ref.Name)
		})
	case sideRemote:
		return a.runOp("checkout "+it.ref.Name, func(ctx context.Context) (string, error) {
			return a.svc.CheckoutRemoteBranch(ctx, refIdentity(it.ref))
		})
	case sideTag:
		return a.runOp("checkout "+it.ref.Name, func(ctx context.Context) (string, error) {
			return a.svc.Checkout(ctx, refIdentity(it.ref))
		})
	case sideStash:
		return a.openStashDiff(it.stash)
	case sideFile:
		return a.openFileDiff(fileTitle(it), it.file.Path, it.staged, it.untracked)
	}
	return nil
}

func fileTitle(it *sideItem) string {
	label := it.file.Label(it.staged)
	return label + " " + it.file.Path
}

func (a *App) sidebarSpace(it *sideItem) tea.Cmd {
	if it == nil || it.kind != sideFile {
		return nil
	}
	if a.busy {
		return a.busyToast()
	}
	if it.staged {
		path := it.file.Path
		return a.runOp("unstage "+path, func(ctx context.Context) (string, error) {
			return a.svc.Unstage(ctx, path)
		})
	}
	path := it.file.Path
	return a.runOp("stage "+path, func(ctx context.Context) (string, error) {
		return a.svc.Stage(ctx, path)
	})
}

func (a *App) sidebarDelete(it *sideItem) tea.Cmd {
	if it == nil {
		return nil
	}
	switch it.kind {
	case sideProject:
		return a.switchProject(a.projectIndex(it.project.Path))
	case sideBranch:
		if it.ref.Head {
			a.setToast(i18n.S("不能删除当前分支", "cannot delete current branch"), true)
			return nil
		}
		name := it.ref.Name
		a.confirm(i18n.S("删除分支 "+name, "delete branch "+name),
			i18n.S("将删除本地分支；未合并时需二次确认。误删可用 reflog 恢复。",
				"Delete local branch. Unmerged branches need extra confirmation. Recoverable via reflog."),
			"git branch -d "+name, true, func(a *App) tea.Cmd {
				return a.runOp("branch -d "+name, func(ctx context.Context) (string, error) {
					out, err := a.svc.DeleteBranch(ctx, name, false)
					if err != nil {
						return out, err
					}
					return out, nil
				})
			})
		return nil
	case sideRemote:
		ref := refIdentity(it.ref)
		a.confirm(i18n.S("删除远端分支 "+it.ref.Name, "delete remote branch "+it.ref.Name),
			i18n.S("将在远端仓库删除该分支。", "This deletes the branch on the remote."),
			"git push --delete "+it.ref.Name, true, func(a *App) tea.Cmd {
				return a.runOp("push --delete "+it.ref.Name, func(ctx context.Context) (string, error) {
					return a.svc.DeleteRemoteBranch(ctx, ref)
				})
			})
		return nil
	case sideTag:
		a.confirm(i18n.S("删除标签 "+it.ref.Name, "delete tag "+it.ref.Name),
			i18n.S("仅删除本地标签。", "Deletes the local tag only."),
			"git tag -d "+it.ref.Name, true, func(a *App) tea.Cmd {
				return a.runOp("tag -d "+it.ref.Name, func(ctx context.Context) (string, error) {
					return a.svc.DeleteTag(ctx, it.ref.Name)
				})
			})
		return nil
	case sideStash:
		return a.stashAction(it.stash, "drop")
	case sideFile:
		return a.discardFilePrompt(fileEntry{
			path:      it.file.Path,
			origPath:  it.file.OrigPath,
			status:    it.file.Label(it.staged),
			staged:    it.staged,
			untracked: it.untracked,
			unmerged:  it.file.Unmerged,
		})
	}
	return nil
}

func (a *App) stashAction(st git.Stash, action string) tea.Cmd {
	if action == "drop" {
		a.confirm(i18n.S("删除 stash "+st.Selector, "drop stash "+st.Selector),
			st.Subject, "git stash drop "+st.Selector, true, func(a *App) tea.Cmd {
				return a.runOp("stash drop", func(ctx context.Context) (string, error) {
					return a.svc.StashDrop(ctx, st.Hash)
				})
			})
		return nil
	}
	if action == "pop" {
		return a.runOp("stash pop", func(ctx context.Context) (string, error) {
			return a.svc.StashPop(ctx, st.Hash)
		})
	}
	return nil
}

func (a *App) renameBranchPrompt(ref git.Ref) {
	a.prompt(i18n.S("重命名分支 "+ref.Name, "rename branch "+ref.Name), "new-name", ref.Name, func(a *App, v string) tea.Cmd {
		name := strings.TrimSpace(v)
		if name == "" || name == ref.Name {
			return nil
		}
		return a.runOp("branch -m "+name, func(ctx context.Context) (string, error) {
			return a.svc.RenameBranch(ctx, ref.Name, name)
		})
	})
}

func (a *App) mergePrompt(ref git.Ref) {
	a.confirm(i18n.S("合并 "+ref.Name+" 到当前分支", "merge "+ref.Name+" into current"),
		i18n.S("冲突时会在顶部显示冲突态，可在 M 菜单继续或终止。", "On conflicts use the M menu to continue or abort."),
		"git merge --no-edit "+ref.Name, false, func(a *App) tea.Cmd {
			return a.runOp("merge "+ref.Name, func(ctx context.Context) (string, error) {
				return a.svc.Merge(ctx, refIdentity(ref))
			})
		})
}

func (a *App) rebasePrompt(ref git.Ref) {
	a.confirm(i18n.S("将当前分支 rebase 到 "+ref.Name, "rebase current onto "+ref.Name),
		i18n.S("会改写当前分支历史。冲突时可在 M 菜单继续或终止。", "This rewrites current branch history. Use the M menu on conflicts."),
		"git rebase "+ref.Name, true, func(a *App) tea.Cmd {
			return a.runOp("rebase "+ref.Name, func(ctx context.Context) (string, error) {
				return a.svc.Rebase(ctx, refIdentity(ref))
			})
		})
}
