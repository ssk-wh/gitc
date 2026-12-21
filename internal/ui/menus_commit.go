package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// commitUnpushed 判断提交是否只在本地：从当前 HEAD 可达，且不从任何远端引用可达。
func (a *App) commitUnpushed(c *git.Commit) bool {
	if c == nil || c.Hash == "" || a.status.Detached || a.status.Branch == "" || a.status.OID == "" {
		return false
	}
	byHash := make(map[string]*git.Commit, len(a.commits))
	for i := range a.commits {
		byHash[a.commits[i].Hash] = &a.commits[i]
	}
	reachable := func(starts []string) map[string]bool {
		seen := map[string]bool{}
		stack := append([]string(nil), starts...)
		for len(stack) > 0 {
			h := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if h == "" || seen[h] {
				continue
			}
			seen[h] = true
			if cm := byHash[h]; cm != nil {
				stack = append(stack, cm.Parents...)
			}
		}
		return seen
	}
	if !reachable([]string{a.status.OID})[c.Hash] {
		return false
	}
	var remoteTips []string
	for _, r := range a.refs {
		if r.Kind == git.RefRemote && r.Target != "" {
			remoteTips = append(remoteTips, r.Target)
		}
	}
	if len(remoteTips) == 0 {
		return a.status.Upstream != ""
	}
	return !reachable(remoteTips)[c.Hash]
}

// commitMenuChoices 是提交上下文菜单。
func (a *App) commitMenuChoices(c *git.Commit) []choice {
	var out []choice
	if a.commitUnpushed(c) {
		out = append(out, choice{label: i18n.S("推送当前分支", "push current branch"), action: func(a *App) tea.Cmd {
			return a.push()
		}})
	}
	if a.filter == "" && a.searchResults == nil {
		if n := a.commitSelectionCount(); n >= 2 {
			out = append(out, choice{submenu: true, label: fmt.Sprintf(i18n.S("合并 %d 个提交", "squash %d commits"), n), action: func(a *App) tea.Cmd {
				return a.squashPrompt()
			}})
		}
	}
	out = append(out, []choice{
		{submenu: true, label: i18n.S("查看提交详情", "view details"), action: func(a *App) tea.Cmd {
			return a.openCommitDetail(c.Hash)
		}},
		{submenu: true, label: i18n.S("编辑提交信息（改写历史）", "edit commit message"), action: func(a *App) tea.Cmd {
			return a.loadCommitMessageCmd(c.Hash)
		}},
		{submenu: true, label: i18n.S("检出此提交（分离 HEAD）", "checkout detached"), action: func(a *App) tea.Cmd {
			a.confirm(i18n.S("检出 "+c.Short, "checkout "+c.Short),
				i18n.S("将进入分离 HEAD 状态。", "Detached HEAD."), "git checkout "+c.Hash, false,
				func(a *App) tea.Cmd {
					return a.runOp("checkout "+c.Short, func(ctx context.Context) (string, error) {
						return a.svc.Checkout(ctx, c.Hash)
					})
				})
			return nil
		}},
		{submenu: true, label: i18n.S("在此提交新建分支并检出", "new branch here"), action: func(a *App) tea.Cmd {
			a.newBranchPrompt(c.Hash)
			return nil
		}},
		{submenu: true, label: i18n.S("打标签", "tag"), action: func(a *App) tea.Cmd {
			a.tagPrompt(c)
			return nil
		}},
		{submenu: true, label: i18n.S("摘取提交(cherry-pick)", "cherry-pick"), action: func(a *App) tea.Cmd {
			a.cherryPickPrompt(c)
			return nil
		}},
		{submenu: true, label: i18n.S("撤销提交(revert)", "revert"), action: func(a *App) tea.Cmd {
			a.revertPrompt(c)
			return nil
		}},
		{submenu: true, label: i18n.S("重置(reset)", "reset"), action: func(a *App) tea.Cmd {
			a.choose(i18n.S("重置当前分支到 "+c.Short, "reset current to "+c.Short), []choice{
				{submenu: true, label: i18n.S("软重置", "soft"), action: func(a *App) tea.Cmd { return a.doReset(c.Hash, git.ResetSoft) }},
				{submenu: true, label: i18n.S("混合重置", "mixed"), action: func(a *App) tea.Cmd { return a.doReset(c.Hash, git.ResetMixed) }},
				{submenu: true, label: i18n.S("硬重置", "hard"), action: func(a *App) tea.Cmd { return a.doReset(c.Hash, git.ResetHard) }},
			})
			return nil
		}},
		{label: i18n.S("复制完整 sha", "copy sha"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(c.Hash)
		}},
		{label: i18n.S("复制短 sha", "copy short sha"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(shortSHA(c.Hash))
		}},
		{label: i18n.S("复制提交标题", "copy title"), action: func(a *App) tea.Cmd {
			return a.copyToClipboard(c.Subject)
		}},
	}...)
	return out
}

// fileNodeMenuChoices 根据节点下所有条目生成菜单：
// 同时存在已暂存/未暂存条目时，两个操作都提供，避免状态显示错误。
func (a *App) fileNodeMenuChoices(n *fileNode, working bool) []choice {
	if n == nil {
		return nil
	}
	if !working {
		path := n.path
		return []choice{
			{label: i18n.S("在文件管理器中打开", "open in file manager"), action: func(a *App) tea.Cmd {
				return a.revealLocalFile(path)
			}},
			{label: i18n.S("复制路径", "copy path"), action: func(a *App) tea.Cmd {
				return a.copyToClipboard(path)
			}},
		}
	}
	var hasStaged, hasUnstaged, untracked bool
	var pick fileEntry
	for _, e := range n.entries {
		if e.untracked {
			untracked = true
		}
		if e.staged {
			hasStaged = true
		} else if !hasUnstaged {
			hasUnstaged = true
			pick = e
		}
	}
	if !hasUnstaged && len(n.entries) > 0 {
		pick = n.entries[0]
	}
	path := n.path
	var out []choice
	if hasUnstaged {
		out = append(out, choice{label: i18n.S("暂存该文件", "stage file"), action: func(a *App) tea.Cmd {
			return a.runOp("stage "+path, func(ctx context.Context) (string, error) {
				return a.svc.Stage(ctx, path)
			})
		}})
	}
	if hasStaged {
		out = append(out, choice{label: i18n.S("取消暂存", "unstage file"), action: func(a *App) tea.Cmd {
			return a.runOp("unstage "+path, func(ctx context.Context) (string, error) {
				return a.svc.Unstage(ctx, path)
			})
		}})
	}
	if len(n.entries) > 0 {
		out = append(out, choice{submenu: true, label: i18n.S("丢弃改动（危险）", "discard changes"), action: func(a *App) tea.Cmd {
			return a.discardFilePrompt(pick)
		}})
	}
	if untracked {
		name := path
		out = append(out, choice{label: i18n.S("添加到 .gitignore", "add to .gitignore"), action: func(a *App) tea.Cmd {
			return a.runOp("ignore "+name, func(ctx context.Context) (string, error) {
				return a.svc.Ignore(ctx, name)
			})
		}})
	}
	return out
}

func (a *App) fileMenuChoices(f fileEntry, working bool) []choice {
	if !working {
		return []choice{
			{label: i18n.S("在文件管理器中打开", "open in file manager"), action: func(a *App) tea.Cmd {
				return a.revealLocalFile(f.path)
			}},
			{label: i18n.S("复制路径", "copy path"), action: func(a *App) tea.Cmd {
				return a.copyToClipboard(f.path)
			}},
		}
	}
	var out []choice
	if working {
		label := i18n.S("暂存该文件", "stage file")
		if f.staged {
			label = i18n.S("取消暂存", "unstage file")
		}
		out = append(out, choice{label: label, action: func(a *App) tea.Cmd {
			path := f.path
			if f.staged {
				return a.runOp("unstage "+path, func(ctx context.Context) (string, error) {
					return a.svc.Unstage(ctx, path)
				})
			}
			return a.runOp("stage "+path, func(ctx context.Context) (string, error) {
				return a.svc.Stage(ctx, path)
			})
		}})
		if !f.unmerged {
			out = append(out, choice{submenu: true, label: i18n.S("丢弃改动（危险）", "discard changes"), action: func(a *App) tea.Cmd {
				return a.discardFilePrompt(f)
			}})
		}
	}
	return out
}

// forceDeleteBranch 强制删除分支（带确认）。
func (a *App) forceDeleteBranch(ref git.Ref) {
	if ref.Head {
		a.setToast(i18n.S("不能删除当前分支", "cannot delete current branch"), true)
		return
	}
	name := ref.Name
	a.confirm(i18n.S("强制删除分支 "+name+"（危险）", "force delete branch "+name+" (dangerous)"),
		i18n.S("即使未合并也会删除；可用 reflog 恢复。", "Deletes even if unmerged; recoverable via reflog."),
		"git branch -D "+name, true, func(a *App) tea.Cmd {
			return a.runOp("branch -D "+name, func(ctx context.Context) (string, error) {
				return a.svc.DeleteBranch(ctx, name, true)
			})
		})
}

// parseTagInput 解析两行输入：第一行标签名，第二行备注。
func parseTagInput(v string) (name, msg string) {
	nl := string(rune(10))
	v = strings.ReplaceAll(v, string(rune(13))+nl, nl)
	parts := strings.SplitN(v, nl, 2)
	name = strings.TrimSpace(parts[0])
	if len(parts) > 1 {
		msg = strings.TrimSpace(parts[1])
	}
	// 兼容旧的 name:message 写法
	if len(parts) == 1 && msg == "" {
		if i := indexByte(name, ':'); i > 0 {
			name, msg = strings.TrimSpace(name[:i]), strings.TrimSpace(name[i+1:])
		}
	}
	return name, msg
}

func (a *App) tagPrompt(c *git.Commit) {
	nameInput := newTextInput("v1.0")
	nameInput.Prompt = "标签名："
	nameInput.PromptStyle = styleAccent
	nameInput.Focus()
	noteInput := newTextInput(i18n.S("备注可留空", "optional note"))
	noteInput.Prompt = "备  注："
	noteInput.PromptStyle = styleAccent
	noteInput.Blur()
	a.modal = &modal{
		kind:   modalTag,
		title:  i18n.S("打标签（Ctrl+S 创建）", "tag (Ctrl+S creates)"),
		input:  nameInput,
		input2: noteInput,
		onSubmit2: func(a *App, name, msg string) tea.Cmd {
			name = strings.TrimSpace(name)
			if name == "" {
				a.setToast(i18n.S("标签名不能为空", "tag name required"), true)
				return nil
			}
			return a.runOp("tag "+name, func(ctx context.Context) (string, error) {
				return a.svc.CreateTag(ctx, name, c.Hash, strings.TrimSpace(msg))
			})
		},
	}
}

func (a *App) cherryPickPrompt(c *git.Commit) {
	a.confirm(i18n.S("摘取提交", "cherry-pick commit"),
		fmt.Sprintf("%s %s", c.Short, c.Subject), "git cherry-pick "+c.Hash, false,
		func(a *App) tea.Cmd {
			return a.runOp("cherry-pick", func(ctx context.Context) (string, error) {
				return a.svc.CherryPick(ctx, c.Hash)
			})
		})
}

func (a *App) revertPrompt(c *git.Commit) {
	a.confirm(i18n.S("撤销提交", "revert commit"),
		fmt.Sprintf("%s %s", c.Short, c.Subject), "git revert --no-edit "+c.Hash, false,
		func(a *App) tea.Cmd {
			return a.runOp("revert", func(ctx context.Context) (string, error) {
				return a.svc.Revert(ctx, c.Hash)
			})
		})
}

func discardPaths(files []fileEntry) []string {
	paths := make([]string, 0, len(files)*2)
	seen := map[string]bool{}
	for _, f := range files {
		for _, path := range []string{f.path, f.origPath} {
			if path != "" && !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
		}
	}
	return paths
}

func (a *App) discardFilePrompt(f fileEntry) tea.Cmd {
	if f.unmerged {
		a.setToast(i18n.S("冲突文件请先处理冲突，或使用全部丢弃", "resolve conflicts first, or use discard all"), true)
		return nil
	}
	paths := discardPaths([]fileEntry{f})
	title := i18n.S("丢弃改动 "+f.path, "discard changes "+f.path)
	desc := i18n.S("仅恢复工作区内容，暂存改动将保留。", "Restores working-tree content only; staged changes are kept.")
	command := "git checkout -- " + strings.Join(paths, " ")
	if f.staged {
		desc = i18n.S("该文件的暂存、工作区及未跟踪改动将永久丢失。", "Staged, working-tree, and untracked changes to this file will be lost.")
		command = "git restore --source=HEAD --staged --worktree -- " + strings.Join(paths, " ") + " && git clean -f -d -- " + strings.Join(paths, " ")
	} else if f.untracked {
		desc = i18n.S("该未跟踪文件或目录将被永久删除。", "The untracked file or directory will be deleted permanently.")
		command = "git clean -f -d -- " + strings.Join(paths, " ")
	}
	a.confirm(title, desc, command, true, func(a *App) tea.Cmd {
		return a.runOp("discard "+f.path, func(ctx context.Context) (string, error) {
			if f.staged {
				return a.svc.DiscardAll(ctx, paths...)
			}
			return a.svc.Discard(ctx, f.untracked, paths...)
		})
	})
	return nil
}
