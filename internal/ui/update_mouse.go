package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// handleSearchKey 处理行内搜索按键。
func (a *App) handleSearchKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		a.searchActive = false
		a.filter = ""
		a.searchResults = nil
		a.searchQuery = ""
		a.searchGen++
		a.searching = false
		a.clearCommitSelection()
		a.invalidateView()
		a.graphSel, a.graphOff = 0, 0
		return a, nil
	case "enter":
		q := strings.TrimSpace(a.searchInput.Value())
		a.searchActive = false
		if q == "" {
			a.filter = ""
			a.searchResults = nil
			a.searchGen++
			a.searching = false
			a.invalidateView()
			return a, nil
		}
		a.filter = q
		a.invalidateView()
		return a, a.runSearch(q)
	case "ctrl+c":
		return a, tea.Quit
	}
	var cmd tea.Cmd
	a.searchInput, cmd = a.searchInput.Update(k)
	a.filter = strings.TrimSpace(a.searchInput.Value())
	a.searchResults = nil
	a.searchQuery = ""
	a.invalidateView()
	a.graphSel, a.graphOff = 0, 0
	return a, cmd
}

// isDoubleClick 判断同一目标 600ms 内的第二次点击。
func (a *App) isDoubleClick(key string) bool {
	now := time.Now()
	dbl := now.Sub(a.lastClick) < 600*time.Millisecond && a.lastClickKey == key
	a.lastClick = now
	a.lastClickKey = key
	return dbl
}

// updateListHover 按鼠标坐标更新列表悬停高亮；只做视觉高亮，不改变当前选中，
// 避免鼠标划过覆盖选中/上次选择。
func (a *App) updateListHover(m tea.MouseMsg) {
	a.hoverRow = -1
	a.hoverProject = -1
	a.hoverSide = -1
	a.hoverFile = -1
	a.hoverChange = -1
	p, row, ok := a.hitTest(m.X, m.Y)
	if !ok || row < 0 {
		return
	}
	switch p {
	case PaneCommits:
		idx := a.graphOff + row
		if idx >= 0 && idx < a.totalRows() {
			a.hoverRow = idx
		}
	case PaneProjects:
		idx := a.projectOff + row
		if rows := a.projectRows(); idx >= 0 && idx < len(rows) {
			a.hoverProject = idx
		}
	case PaneBranches:
		idx := a.sideOff + row
		lines := a.sidebarLines()
		if idx >= 0 && idx < len(lines) && lines[idx].itemIdx >= 0 {
			a.hoverSide = lines[idx].itemIdx
		}
	case PaneFiles:
		idx := a.fileOff + row
		if idx >= 0 && idx < len(a.fileRows) {
			a.hoverFile = idx
		}
	case PaneChanges:
		idx := a.changeOff + row
		if idx >= 0 && idx < len(a.changesRows) {
			a.hoverChange = idx
		}
	}
}

// handleMouse 处理鼠标点击、双击、右键菜单与滚轮。
func (a *App) handleMouse(m tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.modal != nil {
		if a.modal.kind == modalChoice {
			switch {
			case m.Action == tea.MouseActionMotion:
				// 悬停只做视觉高亮，不改变键盘/点击选中的菜单项。
				if idx, ok := a.choiceIndexAt(m.X, m.Y); ok {
					a.modal.hover = idx
				} else {
					a.modal.hover = -1
				}
				return a, nil
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft:
				a.modalPress = a.modal
				return a, a.modalClick(m)
			case m.Button == tea.MouseButtonWheelUp:
				if a.modal.sel > 0 {
					a.modal.sel--
				}
				return a, nil
			case m.Button == tea.MouseButtonWheelDown:
				if a.modal.sel < len(a.modal.choices)-1 {
					a.modal.sel++
				}
				return a, nil
			}
		}
		if a.modal.kind == modalCommand {
			switch {
			case m.Action == tea.MouseActionMotion:
				// 悬停只做视觉高亮，不改变键盘选中的命令。
				if idx, ok := a.paletteIndexAt(m.X, m.Y); ok {
					a.modal.hover = idx
				} else {
					a.modal.hover = -1
				}
				return a, nil
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft:
				a.modalPress = a.modal
				if idx, ok := a.paletteIndexAt(m.X, m.Y); ok {
					cmds := a.filteredPalette()
					if idx < len(cmds) {
						return a, a.runPaletteCommand(cmds[idx])
					}
				}
				// 点击面板内空白（标题/输入框/提示）不关闭，只有点击面板外才关闭。
				if !a.paletteInside(m.X, m.Y) {
					a.modal = nil
				}
				return a, nil
			case m.Button == tea.MouseButtonWheelUp:
				if a.modal.sel > 0 {
					a.modal.sel--
				}
				return a, nil
			case m.Button == tea.MouseButtonWheelDown:
				if cmds := a.filteredPalette(); a.modal.sel < len(cmds)-1 {
					a.modal.sel++
				}
				return a, nil
			}
			return a, nil
		}
		if a.modal.kind == modalRemoteDir {
			switch {
			case m.Action == tea.MouseActionMotion:
				a.modalHover = a.modalButtonAt(m.X, m.Y)
				if idx, ok := a.remoteDirRowAt(m.X, m.Y); ok {
					a.modal.hover = idx
				} else {
					a.modal.hover = -1
				}
				if idx, ok := a.remoteDriveTabAt(m.X, m.Y); ok {
					a.modal.hoverDrive = idx
				} else {
					a.modal.hoverDrive = -1
				}
				return a, nil
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonWheelUp:
				if a.modal.sel > 0 {
					a.modal.sel--
				}
				return a, nil
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonWheelDown:
				if a.modal.sel < 1+len(a.modal.dirs) {
					a.modal.sel++
				}
				return a, nil
			}
		}
		if a.modal.kind == modalDirPicker {
			switch {
			case m.Action == tea.MouseActionMotion:
				a.modalDirPickerHoverRow(m.X, m.Y)
				return a, nil
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonWheelUp:
				if a.modal.sel > 0 {
					a.modal.sel--
				}
				return a, nil
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonWheelDown:
				if a.modal.sel < 1+len(a.modal.dirs) {
					a.modal.sel++
				}
				return a, nil
			}
		}
		if a.modal.kind == modalText {
			switch {
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonWheelUp:
				scrollTextArea(&a.modal.text, -3)
				return a, nil
			case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonWheelDown:
				scrollTextArea(&a.modal.text, 3)
				return a, nil
			}
		}
		if a.modal.kind != modalChoice && m.Action == tea.MouseActionMotion {
			a.modalHover = a.modalButtonAt(m.X, m.Y)
			return a, nil
		}
		if m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft {
			return a, a.modalClick(m)
		}
		// 部分终端在滚轮后只上报 release：仅当当前仍是同一个选择菜单时才允许关闭，
		// 避免 Press 已执行动作并弹出确认框/输入框后，随后的 Release 把它误关。
		if m.Action == tea.MouseActionRelease && m.Button == tea.MouseButtonLeft {
			if a.modal.kind == modalChoice && (a.modalPress == nil || a.modal == a.modalPress) {
				if _, ok := a.choiceIndexAt(m.X, m.Y); !ok {
					a.modal = nil
				}
			}
			a.modalPress = nil
		}
		return a, nil
	}
	if a.overlay != overlayNone {
		// 帮助与命令输出：左键点击任意处返回，滚轮继续可滚动。
		if (a.overlay == overlayHelp || a.overlay == overlayLog) &&
			m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft {
			a.overlay = overlayNone
			return a, nil
		}
		if a.overlay == overlayDetail && m.Button == tea.MouseButtonBackward && (m.Action == tea.MouseActionPress || m.Action == tea.MouseActionRelease) {
			a.closeDetail()
			return a, nil
		}
		if a.overlay == overlayDetail && m.Button == tea.MouseButtonRight {
			// 有些终端只上报 release；成对 press/release 只按一次点击计数。
			switch m.Action {
			case tea.MouseActionPress:
				a.rightPressed = true
				if a.isDoubleClick("overlay:detail") {
					a.closeDetail()
				}
				return a, nil
			case tea.MouseActionRelease:
				if a.rightPressed {
					a.rightPressed = false
					return a, nil
				}
				if a.isDoubleClick("overlay:detail") {
					a.closeDetail()
				}
				return a, nil
			}
		}
		if a.overlay == overlayDetail {
			if m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft {
				a.detailMousePress(m.X, m.Y)
				return a, nil
			}
			if m.Action == tea.MouseActionMotion && a.detail.sel.dragging {
				a.detailMouseDrag(m.X, m.Y)
				return a, nil
			}
			if m.Action == tea.MouseActionRelease && m.Button == tea.MouseButtonLeft && a.detail.sel.dragging {
				return a, a.detailMouseRelease(m.X, m.Y)
			}
		}
		switch m.Button {
		case tea.MouseButtonWheelUp:
			a.detail.offset -= 3
		case tea.MouseButtonWheelDown:
			a.detail.offset += 3
		default:
			return a, nil
		}
		a.clampOverlayScroll()
		return a, nil
	}
	if m.Action == tea.MouseActionMotion {
		hint := updateHintText(a.latestVersion)
		inside := a.updateAvailable && !a.searchActive && a.updateBadgeW > 0 &&
			m.Y == a.height-1 && m.X >= a.updateBadgeX && m.X < a.updateBadgeX+a.updateBadgeW && m.X < a.width
		if inside {
			if !a.toastPersistent {
				a.setToast(hint, false)
			}
			a.updateHintOn = true
		} else if a.updateHintOn {
			if !a.toastPersistent && a.toast == hint {
				a.toast = ""
			}
			a.updateHintOn = false
		}
		// 底部“执行中”指示的悬停命中。
		if a.bgX1 > a.bgX0 {
			a.bgHover = m.Y == a.height-1 && m.X >= a.bgX0 && m.X < a.bgX1
		} else {
			a.bgHover = false
		}
	}
	if a.panelLayout().split {
		l := a.panelLayout()
		ly := m.Y
		switch m.Action {
		case tea.MouseActionMotion:
			if a.dragMode != 0 {
				a.dragTo(m.X, m.Y)
				return a, nil
			}
			a.hoverX, a.hoverY = m.X, m.Y
			switch {
			case m.X == l.leftW:
				a.hoverDiv = 1
			case m.X < l.leftW && ly == l.projH:
				a.hoverDiv = 7
			case m.X < l.leftW && ly == l.projH+1+l.leftTopH:
				a.hoverDiv = 4
			case m.X > l.leftW && ly == l.rightTopH:
				a.hoverDiv = 2
			case l.cmdH > 0 && m.X > l.leftW && ly == l.rightTopH+1+l.drawerH:
				a.hoverDiv = 5
			case m.X == l.leftW+1+a.drawerSplit(l.rightW) && ly > l.rightTopH && ly < l.rightTopH+1+l.drawerH:
				a.hoverDiv = 3
			default:
				a.hoverDiv = 0
			}
			a.updateListHover(m)
			return a, nil
		case tea.MouseActionRelease:
			if a.dragMode != 0 {
				a.dragMode = 0
				a.hoverDiv = 0
				a.saveConfig()
				return a, nil
			}
		case tea.MouseActionPress:
			if m.Button != tea.MouseButtonLeft {
				break
			}
			detect := func(mode int, key string, reset func()) bool {
				if a.isDoubleClick(key) {
					reset()
					a.dragMode = 0
					a.saveConfig()
					return true
				}
				a.dragMode = mode
				a.hoverDiv = 0
				a.dragTo(m.X, m.Y)
				return true
			}
			switch {
			case m.X == l.leftW:
				if detect(1, "div:left", func() { a.leftW = 0 }) {
					return a, nil
				}
			case m.X < l.leftW && ly == l.projH:
				if detect(7, "div:project", func() { a.projectH = 0 }) {
					return a, nil
				}
			case m.X < l.leftW && ly == l.projH+1+l.leftTopH:
				if detect(4, "div:lefttop", func() { a.leftTopH = 0 }) {
					return a, nil
				}
			case m.X > l.leftW && ly == l.rightTopH:
				if detect(2, "div:top", func() { a.rightTopH = 0 }) {
					return a, nil
				}
			case l.cmdH > 0 && m.X > l.leftW && ly == l.rightTopH+1+l.drawerH:
				if detect(5, "div:cmd", func() { a.cmdH = 0 }) {
					return a, nil
				}
			case m.X == l.leftW+1+a.drawerSplit(l.rightW) && ly > l.rightTopH && ly < l.rightTopH+1+l.drawerH:
				if detect(3, "div:vert", func() { a.drawerLeftW = 0 }) {
					return a, nil
				}
			}
		}
	}
	if !a.panelLayout().split && m.Action == tea.MouseActionMotion {
		a.updateListHover(m)
		return a, nil
	}
	switch m.Button {
	case tea.MouseButtonWheelUp:
		pane := a.pane
		if p, _, ok := a.hitTest(m.X, m.Y); ok {
			pane = p
		}
		return a, a.scrollPane(pane, -3)
	case tea.MouseButtonWheelDown:
		pane := a.pane
		if p, _, ok := a.hitTest(m.X, m.Y); ok {
			pane = p
		}
		return a, a.scrollPane(pane, 3)
	}
	if m.Action != tea.MouseActionPress {
		return a, nil
	}
	switch m.Button {
	case tea.MouseButtonLeft:
		cmd, _ := a.mouseClick(m, false)
		return a, cmd
	case tea.MouseButtonRight:
		a.modalAnchorX, a.modalAnchorY = m.X, m.Y
		cmd, _ := a.mouseClick(m, true)
		pane, row, ok := a.hitTest(m.X, m.Y)
		if !ok {
			return a, cmd
		}
		a.pane = pane
		if pane == PaneBranches && row >= 0 {
			lines := a.sidebarLines()
			idx := a.sideOff + row
			if idx >= 0 && idx < len(lines) && lines[idx].itemIdx < 0 {
				a.openSectionMenu(lines[idx].section)
				return a, cmd
			}
		}
		if row < 0 {
			switch pane {
			case PaneProjects:
				a.openProjectMenu(-1)
			case PaneBranches:
				a.openBranchesHeaderMenu()
			case PaneChanges:
				a.choose(i18n.S("工作区改动（全部）", "working changes (all)"), a.uncommittedMenuChoices())
			case PaneFiles:
				a.openFilesHeaderMenu()
			case PaneContent:
				a.openContentHeaderMenu()
			case PaneLog:
				a.openCommandsHeaderMenu()
			case PaneInfo:
				a.openInfoHeaderMenu()
			}
			return a, cmd
		}
		menu := a.openContextMenu()
		if menu == nil {
			return a, cmd
		}
		return a, tea.Batch(cmd, menu)
	}
	return a, nil
}
