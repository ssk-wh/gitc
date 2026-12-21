package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// progressMsg 是一条实时进度（fetch/push/pull）。
type progressMsg struct {
	id   int
	line string
}

// toastExpireMsg 在提示显示 1 秒后触发；只清除对应世代的消息。
type toastExpireMsg struct{ gen int }

func toastExpireCmd(gen int, ttl time.Duration) tea.Cmd {
	return tea.Tick(ttl, func(time.Time) tea.Msg { return toastExpireMsg{gen: gen} })
}

// Update 包装 update，在提示变化时追加自动消失定时器。
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	oldToast, oldGen := a.toast, a.toastGen
	model, cmd := a.update(msg)
	if a.toast != "" && (a.toast != oldToast || a.toastGen != oldGen) {
		cmd = tea.Batch(cmd, toastExpireCmd(a.toastGen, a.toastTTL))
	}
	// 刚进入加载/执行状态时（如启动加载历史），补启动旋转动画，
	// 否则底部图标会静止不动。
	if (a.busy || a.loadingLog || a.searching || len(a.bgTasks) > 0) && !a.ticking {
		a.ticking = true
		cmd = tea.Batch(cmd, spinnerTickCmd())
	}
	return model, cmd
}

// update 处理消息。
// update 分发消息；各消息的具体处理见 update_handlers_*.go。
func (a *App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case toastExpireMsg:
		return a.onToastExpireMsg(m)
	case tipShowMsg:
		return a.onTipShowMsg(m)
	case tea.WindowSizeMsg:
		return a.onWindowSizeMsg(m)
	case tea.KeyMsg:
		return a.handleKey(m)
	case tea.MouseMsg:
		return a.handleMouse(m)
	case spinnerTickMsg:
		return a.onSpinnerTickMsg(m)
	case commandMsg:
		return a.onCommandMsg(m)
	case copyMsg:
		return a.onCopyMsg(m)
	case progressMsg:
		return a.onProgressMsg(m)
	case autoRefreshTickMsg:
		return a.onAutoRefreshTickMsg(m)
	case refreshMsg:
		return a.onRefreshMsg(m)
	case logBatchMsg:
		return a.onLogBatchMsg(m)
	case opDoneMsg:
		return a.onOpDoneMsg(m)
	case squashMessagesMsg:
		return a.onSquashMessagesMsg(m)
	case dirPickedMsg:
		return a.onDirPickedMsg(m)
	case remoteConnectMsg:
		return a.onRemoteConnectMsg(m)
	case remoteDirMsg:
		return a.onRemoteDirMsg(m)
	case remoteDrivesMsg:
		return a.onRemoteDrivesMsg(m)
	case remoteSessionMsg:
		return a.onRemoteSessionMsg(m)
	case remotePickMsg:
		return a.onRemotePickMsg(m)
	case worktreesMsg:
		return a.onWorktreesMsg(m)
	case projectBranchesMsg:
		return a.onProjectBranchesMsg(m)
	case dashboardMsg:
		return a.onDashboardMsg(m)
	case reflogMsg:
		return a.onReflogMsg(m)
	case updateCheckMsg:
		return a.onUpdateCheckMsg(m)
	case commitMessageMsg:
		return a.onCommitMessageMsg(m)
	case compareMsg:
		return a.onCompareMsg(m)
	case detailMsg:
		return a.onDetailMsg(m)
	case filesMsg:
		return a.onFilesMsg(m)
	case contentMsg:
		return a.onContentMsg(m)
	case searchDoneMsg:
		return a.onSearchDoneMsg(m)
	}
	return a, nil
}
