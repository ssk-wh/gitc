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
	// Windows Terminal 在最大化/指定行数时，resize 上报的高度可能比实际内容区多 1 行；
	// 多输出一行会让终端滚动，旧帧残留表现为整屏文本重复。这里预留 1 行安全余量。
	height := m.Height
	if height > 1 {
		height--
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
