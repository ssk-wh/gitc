package ui

import (
	"math/rand"

	tea "github.com/charmbracelet/bubbletea"
)

// onToastExpireMsg 处理 toastExpireMsg 消息。
func (a *App) onToastExpireMsg(m toastExpireMsg) (tea.Model, tea.Cmd) {
	if m.gen == a.toastGen && !a.toastPersistent {
		a.toast = ""
		a.toastErr = false
		a.toastTip = false
	}
	return a, nil
}

// onTipShowMsg 处理 tipShowMsg 消息。
func (a *App) onTipShowMsg(m tipShowMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.tipGen || a.tipDone {
		return a, nil
	}
	if a.tipsBlocked() {
		a.tipGen++
		return a, tipShowCmd(a.tipGen, randomTipDelay(0, tipRetryMax))
	}
	a.tipIndex = rand.Intn(len(tips))
	a.tipDone = true
	a.setTipToast(a.tipText())
	return a, nil
}

// onWindowSizeMsg 处理 tea.WindowSizeMsg 消息。
func (a *App) onWindowSizeMsg(m tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	// 使用终端上报的完整高度：AltScreen 渲染器会把输出行数限制在终端高度内，
	// 不再预留一行，避免屏幕最下方出现未使用的空白行。
	height := m.Height
	if height < 0 {
		height = 0
	}
	resized := a.width > 0 && (a.width != m.Width || a.height != height)
	a.width, a.height = m.Width, height
	a.clampSelection()
	a.ensureProjectVisible()
	a.ensureSideVisible()
	a.ensureFileVisible()
	a.ensureChangeVisible()
	if resized {
		// 尺寸变化后强制整屏重绘，避免终端保留旧帧造成残影/重复行。
		return a, tea.ClearScreen
	}
	return a, nil
}

// onSpinnerTickMsg 处理 spinnerTickMsg 消息。
func (a *App) onSpinnerTickMsg(m spinnerTickMsg) (tea.Model, tea.Cmd) {
	if a.busy || a.loadingLog || a.searching || len(a.bgTasks) > 0 {
		a.spinner++
		a.ticking = true
		return a, spinnerTickCmd()
	}
	a.ticking = false
	return a, nil
}
