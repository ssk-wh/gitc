package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// openCommandOutput 打开 L 命令输出浮层并定位到末尾。
func (a *App) openCommandOutput() {
	a.overlay = overlayLog
	a.detail.offset = 1 << 30
	a.clampOverlayScroll()
}

// handleKey 处理按键。
func (a *App) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if a.modal != nil {
		return a.handleModalKey(k)
	}
	switch a.overlay {
	case overlayHelp, overlayLog:
		switch k.String() {
		case "esc", "?", "q", "L":
			a.overlay = overlayNone
		case "ctrl+p":
			a.overlay = overlayNone
			a.openCommandPalette()
		case "down":
			a.detail.offset++
		case "up":
			a.detail.offset--
		case "pgdown":
			a.detail.offset += a.pageSize()
		case "pgup":
			a.detail.offset -= a.pageSize()
		case "g", "home":
			a.detail.offset = 0
		case "G", "end":
			a.detail.offset = 1 << 30
		}
		a.clampOverlayScroll()
		return a, nil
	case overlayDetail:
		if a.detail.sel.keyboard {
			switch k.String() {
			case "esc", "v":
				a.detail.sel = textSelection{}
				return a, nil
			case "ctrl+c":
				return a, a.detailCopySelection()
			case "ctrl+p":
				a.closeDetail()
				a.openCommandPalette()
				return a, nil
			case "ctrl+left":
				a.detailCtrlHorizontal(-1)
				return a, nil
			case "ctrl+right":
				a.detailCtrlHorizontal(1)
				return a, nil
			}
			switch k.String() {
			case "left":
				a.detailMoveSelChar(-1, false)
			case "shift+left":
				a.detailMoveSelChar(-1, true)
			case "right":
				a.detailMoveSelChar(1, false)
			case "shift+right":
				a.detailMoveSelChar(1, true)
			case "up":
				a.detailMoveSelLineChar(-1, false)
			case "shift+up":
				a.detailMoveSelLineChar(-1, true)
			case "down":
				a.detailMoveSelLineChar(1, false)
			case "shift+down":
				a.detailMoveSelLineChar(1, true)
			case "pgup":
				a.detailMoveSelLineChar(-a.pageSize(), false)
			case "shift+pgup":
				a.detailMoveSelLineChar(-a.pageSize(), true)
			case "pgdown":
				a.detailMoveSelLineChar(a.pageSize(), false)
			case "shift+pgdown":
				a.detailMoveSelLineChar(a.pageSize(), true)
			case "home":
				a.detailMoveSelLineEdgeChar(false, false)
			case "shift+home":
				a.detailMoveSelLineEdgeChar(false, true)
			case "end":
				a.detailMoveSelLineEdgeChar(true, false)
			case "shift+end":
				a.detailMoveSelLineEdgeChar(true, true)
			case "g":
				a.detailMoveSelToDocEdgeChar(false, false)
			case "G":
				a.detailMoveSelToDocEdgeChar(true, false)
			}
			return a, nil
		}
		switch k.String() {
		case "v":
			a.detailBeginKeyboardSelect()
			return a, nil
		case "esc":
			if a.detail.sel.hasSelection() {
				a.detail.sel = textSelection{}
				return a, nil
			}
			a.closeDetail()
		case "q":
			a.closeDetail()
		case "ctrl+c":
			if cmd := a.detailCopySelection(); cmd != nil {
				return a, cmd
			}
		case "ctrl+left":
			if a.detail.sel.hasSelection() {
				a.detailCtrlHorizontal(-1)
			}
			return a, nil
		case "ctrl+right":
			if a.detail.sel.hasSelection() {
				a.detailCtrlHorizontal(1)
			}
			return a, nil
		case "ctrl+p":
			a.closeDetail()
			a.openCommandPalette()
		case "down":
			a.detail.offset++
		case "up":
			a.detail.offset--
		case "pgdown":
			a.detail.offset += a.pageSize()
		case "pgup":
			a.detail.offset -= a.pageSize()
		case "ctrl+d":
			a.detail.offset += a.height / 2
		case "ctrl+u":
			a.detail.offset -= a.height / 2
		case "g", "home":
			a.detail.offset = 0
		case "G", "end":
			a.detail.offset = 1 << 30
		}
		a.clampOverlayScroll()
		return a, nil
	}

	// 键盘操作时清除鼠标拖动/悬停高亮残留
	a.hoverDiv = 0
	a.dragMode = 0
	if a.searchActive {
		return a.handleSearchKey(k)
	}
	switch k.String() {
	case "ctrl+c":
		return a, tea.Quit
	case "q":
		if a.busy {
			a.setToast(i18n.S("操作进行中：等待完成，或按 Esc 取消", "operation in progress; wait, or press Esc to cancel"), true)
			return a, nil
		}
		return a, tea.Quit
	case "esc":
		if a.busy {
			if a.opCancel != nil {
				a.opCancel()
				a.opCancel = nil
			}
			a.setToast(i18n.S("已取消", "cancelled"), false)
			return a, nil
		}
		a.clearCommitSelection()
		a.filter = ""
		a.searchResults = nil
		a.searchQuery = ""
		a.searchGen++
		a.searching = false
		a.invalidateView()
		a.clampSelection()
		return a, nil
	case "ctrl+p":
		a.openCommandPalette()
		return a, nil
	case "?":
		a.overlay = overlayHelp
		a.detail.offset = 0
		return a, nil
	case "L":
		a.openCommandOutput()
		return a, nil
	case "R", "f5":
		a.setToast(i18n.S("刷新中…", "refreshing…"), false)
		return a, tea.Batch(a.refreshCmd(false), a.reloadLogCmd())
	case "tab", "right":
		a.nextPane(1)
		return a, nil
	case "shift+tab", "left":
		a.nextPane(-1)
		return a, nil
	case "alt+up":
		a.altFocus("up")
		return a, nil
	case "alt+down":
		a.altFocus("down")
		return a, nil
	case "alt+left":
		a.altFocus("left")
		return a, nil
	case "alt+right":
		a.altFocus("right")
		return a, nil
	case "/":
		a.openSearchInline()
		return a, nil
	case ":":
		a.promptGitCommand()
		return a, nil
	case "f":
		return a, a.fetch(false)
	case "F":
		return a, a.fetch(true)
	case "p":
		return a, a.pull()
	case "P":
		if a.pane == PaneBranches {
			if it := a.selectedSideItem(); it != nil && it.kind == sideTag {
				return a, a.pushTag(it.ref)
			}
		}
		return a, a.push()
	case "1":
		a.jumpToSection("branches")
		return a, nil
	case "2":
		a.jumpToSection("remote")
		return a, nil
	case "3":
		a.jumpToSection("tags")
		return a, nil
	case "4":
		a.jumpToSection("stash")
		return a, nil
	case "5":
		a.pane = PaneFiles
		a.ensureFileVisible()
		return a, nil
	case "M":
		if a.state.InProgress() {
			a.openStateMenu()
			return a, nil
		}
		a.setToast(i18n.S("当前没有进行中的合并/变基", "no operation in progress"), false)
		return a, nil
	case "T":
		a.cycleTheme()
		return a, nil
	case "b":
		a.anchorMenu()
		return a, a.openContextMenu()
	case "v":
		a.anchorMenu()
		a.openBranchFilterMenu()
		return a, nil
	case "z":
		return a, a.stashPrompt()
	case "Z":
		a.jumpToSection("stash")
		return a, nil
	case "c":
		return a, a.commitPrompt(false)
	case "A":
		return a, a.commitPrompt(true)
	case "a":
		if a.busy {
			return a, a.busyToast()
		}
		return a, a.runOp("add -A", func(ctx context.Context) (string, error) { return a.svc.StageAll(ctx) })
	case "u":
		if a.busy {
			return a, a.busyToast()
		}
		return a, a.runOp("reset HEAD", func(ctx context.Context) (string, error) { return a.svc.UnstageAll(ctx) })
	case "down":
		return a, a.move(1)
	case "up":
		return a, a.move(-1)
	case "ctrl+d", "pgdown":
		delta := a.currentViewHeight() / 2
		if a.pane == PaneContent {
			delta = a.currentViewHeight()
		}
		return a, a.move(delta)
	case "ctrl+u", "pgup":
		delta := a.currentViewHeight() / 2
		if a.pane == PaneContent {
			delta = a.currentViewHeight()
		}
		return a, a.move(-delta)
	case "g", "home":
		return a, a.moveToEdge(false)
	case "G", "end":
		return a, a.moveToEdge(true)
	}

	if k.String() == "r" && a.pane == PaneContent && a.content.retry != "" {
		return a, a.retryFileView()
	}
	if k.Type == tea.KeyRunes && (len(k.Runes) > 1 || k.Runes[0] > 127) {
		a.setToast(i18n.S("浏览模式：中文输入法可能吞掉按键，请用方向键或切换英文输入法", "browsing mode: use arrow keys or switch to an English IME"), true)
		return a, nil
	}
	switch a.pane {
	case PaneProjects:
		switch k.String() {
		case "enter":
			return a, a.activateProjectRow()
		case "b":
			a.anchorMenu()
			return a, a.openContextMenu()
		}
	case PaneBranches:
		if cmd, handled := a.handleSidebarKey(k); handled {
			return a, cmd
		}
	case PaneChanges:
		if cmd, handled := a.handleChangesKey(k); handled {
			return a, cmd
		}
	case PaneCommits:
		if cmd, handled := a.handleGraphKey(k); handled {
			return a, cmd
		}
	case PaneFiles:
		if cmd, handled := a.handleFilesKey(k); handled {
			return a, cmd
		}
	case PaneLog:
		if cmd, handled := a.handleLogKey(k); handled {
			return a, cmd
		}
	case PaneContent:
		if cmd, handled := a.handleContentKey(k); handled {
			return a, cmd
		}
	case PaneInfo:
		if cmd, handled := a.handleInfoKey(k); handled {
			return a, cmd
		}
	}
	return a, nil
}

// handleContentKey 处理内容区按键。
func (a *App) handleContentKey(k tea.KeyMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "]":
		a.moveHunk(1)
		return nil, true
	case "[":
		a.moveHunk(-1)
		return nil, true
	case "s":
		if a.contentHunkActive() {
			return a.stageHunk(), true
		}
	}
	if k.String() == "enter" && a.content.entry.path != "" {
		if a.filesOwner == "work" {
			return a.openWorkingFileDiff(a.content.entry), true
		}
		sha := strings.TrimPrefix(a.filesOwner, "c:")
		if sha != "" {
			return a.openCommitFileDiff(sha, a.content.title, a.content.entry.path), true
		}
	}
	return nil, false
}

func (a *App) busyToast() tea.Cmd {
	a.setToast(i18n.S("上一个操作尚未完成，按 Esc 取消", "previous operation still running, press Esc to cancel"), true)
	return nil
}

// sameRefs 比较引用列表是否一致。
func sameRefs(a, b []git.Ref) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]string, len(a))
	for _, r := range a {
		seen[r.FullName] = r.Target
	}
	for _, r := range b {
		if seen[r.FullName] != r.Target {
			return false
		}
	}
	return true
}

// currentViewHeight 返回当前面板可视行数。
func (a *App) currentViewHeight() int {
	switch a.pane {
	case PaneProjects:
		return a.projectViewHeight()
	case PaneBranches:
		return a.branchViewHeight()
	case PaneChanges:
		return a.changesViewHeight()
	case PaneFiles:
		return a.fileViewHeight()
	case PaneContent:
		return a.contentViewHeight()
	case PaneInfo:
		return a.infoViewHeight()
	case PaneLog:
		return a.commandViewHeight()
	}
	return a.commitViewHeight()
}
