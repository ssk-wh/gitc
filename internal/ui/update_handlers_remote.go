package ui

import (
	"errors"
	"reflect"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/platform"
)

// onDirPickedMsg 处理 dirPickedMsg 消息。
func (a *App) onDirPickedMsg(m dirPickedMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.projectGen {
		return a, nil
	}
	switch {
	case errors.Is(m.err, platform.ErrCanceled):
		return a, nil
	case errors.Is(m.err, platform.ErrUnavailable):
		a.setToast(i18n.S("系统目录选择不可用，使用内置选择器", "system picker unavailable, using built-in picker"), false)
		a.openProjectPicker()
	case m.err != nil:
		a.setToast(i18n.S("选择目录失败: ", "pick directory failed: ")+firstLine(m.err.Error()), true)
	case m.path != "":
		return a, a.chooseProjectDir(m.path)
	}
	return a, nil
}

// onRemoteConnectMsg 处理 remoteConnectMsg 消息。
func (a *App) onRemoteConnectMsg(m remoteConnectMsg) (tea.Model, tea.Cmd) {
	return a, a.handleRemoteConnect(m)
}

// onRemoteDirMsg 处理 remoteDirMsg 消息。
func (a *App) onRemoteDirMsg(m remoteDirMsg) (tea.Model, tea.Cmd) {
	a.handleRemoteDirMsg(m)
	return a, nil
}

// onRemoteDrivesMsg 处理 remoteDrivesMsg 消息。
func (a *App) onRemoteDrivesMsg(m remoteDrivesMsg) (tea.Model, tea.Cmd) {
	a.handleRemoteDrivesMsg(m)
	return a, nil
}

// onRemoteSessionMsg 处理 remoteSessionMsg 消息。
func (a *App) onRemoteSessionMsg(m remoteSessionMsg) (tea.Model, tea.Cmd) {
	if m.err == nil && m.sess != nil {
		a.setSession(m.host, m.sess)
		// 当前打开的正是该主机时，把会话挂到 Repo，只读命令改走会话。
		if r, ok := a.svc.(*git.Repo); ok && remoteHostOf(serviceRoot(a.svc)) == m.host {
			r.SetRemoteSession(m.sess)
		}
	}
	return a, nil
}

// onRemotePickMsg 处理 remotePickMsg 消息。
func (a *App) onRemotePickMsg(m remotePickMsg) (tea.Model, tea.Cmd) {
	return a, a.handleRemotePickMsg(m)
}

// finishWorktreesLoading 解除本次涉及项目的 worktree 加载状态。
// projects 为空时按兼容方式清空全部加载状态（旧消息/测试手工消息）。
func (a *App) finishWorktreesLoading(projects []string) {
	if len(projects) == 0 {
		a.loadingWorktrees = map[string]bool{}
	} else {
		for _, p := range projects {
			delete(a.loadingWorktrees, cleanProjectPath(p))
		}
	}
	a.worktreesLoading = len(a.loadingWorktrees) > 0
}

// onWorktreesMsg 处理 worktreesMsg 消息。
func (a *App) onWorktreesMsg(m worktreesMsg) (tea.Model, tea.Cmd) {
	a.finishWorktreesLoading(m.projects)
	if m.gen != a.worktreesGen {
		return a, nil
	}
	oldSelKey := a.selectedProjectRowKey()
	changed := false
	for p, list := range m.list {
		valid := make([]git.Worktree, 0, len(list))
		for i := range list {
			list[i].Path = cleanProjectPath(list[i].Path)
			if worktreeInvalid(list[i]) {
				continue
			}
			valid = append(valid, list[i])
		}
		list = valid
		if reflect.DeepEqual(a.worktrees[p], list) {
			continue
		}
		changed = true
		a.worktrees[p] = list
		if len(list) > 0 && list[0].Branch != "" {
			a.projectBranch[p] = list[0].Branch
		}
	}
	if !changed {
		if a.restoreProjectPending {
			if cmd := a.finishStartupRestore(); cmd != nil {
				return a, cmd
			}
		}
		return a, nil
	}
	if a.restoreProjectPending {
		// 启动恢复的 worktree 行需要在 worktree 列表加载后才能定位。
		if cmd := a.finishStartupRestore(); cmd != nil {
			return a, cmd
		}
	} else if oldSelKey != "" {
		// 列表变化导致行下标偏移时，按稳定标识保持当前选中行。
		if i := a.findProjectRowByKey(oldSelKey); i >= 0 {
			a.projectSel = i
		} else if i := a.currentProjectRowIndex(); i >= 0 {
			a.projectSel = i
		}
	} else if i := a.currentProjectRowIndex(); i >= 0 {
		a.projectSel = i
	}
	a.ensureProjectVisible()
	return a, nil
}

// onProjectBranchesMsg 处理 projectBranchesMsg 消息。
func (a *App) onProjectBranchesMsg(m projectBranchesMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.projectBranchesGen {
		return a, nil
	}
	for p, b := range m.branches {
		a.projectBranch[p] = b
	}
	if a.currentPath != "" && a.status.Branch != "" {
		a.projectBranch[a.currentPath] = a.status.Branch
	}
	return a, nil
}
