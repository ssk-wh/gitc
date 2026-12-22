package ui

import (
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
)

func (a *App) jumpToSection(section string) {
	if a.collapsed[section] {
		a.collapsed[section] = false
	}
	for i, it := range a.sideItems {
		if it.section == section {
			a.sideSel = i
			a.sideSelKey = it.key
			a.pane = PaneBranches
			a.ensureSideVisible()
			a.commitBranchSelection()
			a.persistWorkspaceSelection()
			return
		}
	}
	if section == "stash" {
		a.setToast(i18n.S("没有 stash", "no stashes"), false)
	}
}

// —— 弹窗按键 ——

func (a *App) handleModalKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	m := a.modal
	switch m.kind {
	case modalConfirm:
		switch k.String() {
		case "y", "Y", "enter":
			a.modal = nil
			if m.onConfirm != nil {
				return a, m.onConfirm(a)
			}
		case "n", "N", "esc", "q":
			a.modal = nil
		}
		return a, nil
	case modalChoice:
		switch k.String() {
		case "down":
			m.hover = -1
			m.sel++
			if m.sel >= len(m.choices) {
				m.sel = 0
			}
		case "up":
			m.hover = -1
			m.sel--
			if m.sel < 0 {
				m.sel = len(m.choices) - 1
			}
		case "pgdown":
			m.hover = -1
			if len(m.choices) > 0 {
				m.sel += a.choiceVisibleRows()
				if m.sel >= len(m.choices) {
					m.sel = len(m.choices) - 1
				}
			}
		case "pgup":
			m.hover = -1
			m.sel -= a.choiceVisibleRows()
			if m.sel < 0 {
				m.sel = 0
			}
		case "enter", " ":
			a.modal = nil
			if m.sel < len(m.choices) && m.choices[m.sel].action != nil {
				return a, m.choices[m.sel].action(a)
			}
		case "esc":
			a.modal = nil
		default:
			s := k.String()
			if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
				idx := int(s[0] - '1')
				if idx < len(m.choices) {
					a.modal = nil
					if m.choices[idx].action != nil {
						return a, m.choices[idx].action(a)
					}
				}
			}
		}
		return a, nil
	case modalCommand:
		switch k.String() {
		case "esc":
			a.modal = nil
		case "up":
			m.hover = -1
			if m.sel > 0 {
				m.sel--
			}
		case "down":
			m.hover = -1
			if cmds := a.filteredPalette(); m.sel < len(cmds)-1 {
				m.sel++
			}
		case "pgup":
			m.hover = -1
			m.sel -= paletteVisibleRows(a.height)
			if m.sel < 0 {
				m.sel = 0
			}
		case "pgdown":
			m.hover = -1
			m.sel += paletteVisibleRows(a.height)
			if cmds := a.filteredPalette(); m.sel >= len(cmds) {
				m.sel = len(cmds) - 1
			}
			if m.sel < 0 {
				m.sel = 0
			}
		case "enter":
			cmds := a.filteredPalette()
			if m.sel >= 0 && m.sel < len(cmds) {
				return a, a.runPaletteCommand(cmds[m.sel])
			}
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(k)
			m.sel, m.listOff, m.hover = 0, 0, -1
			return a, cmd
		}
		return a, nil
	case modalRemoteDir:
		return a, a.handleRemoteDirKey(k)
	case modalDirPicker:
		entries := 2 + len(m.dirs)
		switch k.String() {
		case "esc", "q":
			a.modal = nil
		case "up":
			if m.sel > 0 {
				m.sel--
			}
		case "down":
			if m.sel < entries-1 {
				m.sel++
			}
		case "pgup":
			m.sel -= 8
			if m.sel < 0 {
				m.sel = 0
			}
		case "pgdown":
			m.sel += 8
			if m.sel >= entries {
				m.sel = entries - 1
			}
		case "left", "backspace":
			parent := filepath.Dir(m.dir)
			if parent != m.dir {
				a.loadProjectDir(parent)
			}
		case "s":
			return a, a.chooseProjectDir(m.dir)
		case "enter", " ":
			switch {
			case m.sel == 0:
				return a, a.chooseProjectDir(m.dir)
			case m.sel == 1:
				if parent := filepath.Dir(m.dir); parent != m.dir {
					a.loadProjectDir(parent)
				}
			case m.sel-2 < len(m.dirs):
				a.loadProjectDir(filepath.Join(m.dir, m.dirs[m.sel-2]))
			}
		}
		return a, nil
	case modalInput:
		switch k.String() {
		case "esc":
			a.modal = nil
			if m.onCancel != nil {
				return a, m.onCancel(a)
			}
			return a, nil
		case "enter":
			v := m.input.Value()
			a.modal = nil
			if m.onSubmit != nil {
				return a, m.onSubmit(a, v)
			}
			return a, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		if m.onChange != nil {
			if c := m.onChange(a, m.input.Value()); c != nil {
				cmd = tea.Batch(cmd, c)
			}
		}
		return a, cmd
	case modalText:
		switch k.String() {
		case "esc":
			a.modal = nil
			if m.onCancel != nil {
				return a, m.onCancel(a)
			}
			return a, nil
		case "ctrl+s":
			v := m.text.Value()
			a.modal = nil
			if m.onSubmit != nil {
				return a, m.onSubmit(a, v)
			}
			return a, nil
		}
		var cmd tea.Cmd
		m.text, cmd = m.text.Update(k)
		return a, cmd
	case modalWorktree, modalTag:
		switch k.String() {
		case "esc":
			a.modal = nil
			return a, nil
		case "ctrl+s":
			path, branch := strings.TrimSpace(m.input.Value()), strings.TrimSpace(m.input2.Value())
			a.modal = nil
			if m.onSubmit2 != nil {
				return a, m.onSubmit2(a, path, branch)
			}
			return a, nil
		case "tab", "down":
			m.input.Blur()
			_ = m.input2.Focus()
			return a, nil
		case "shift+tab", "up":
			m.input2.Blur()
			_ = m.input.Focus()
			return a, nil
		}
		var cmd tea.Cmd
		if m.input.Focused() {
			m.input, cmd = m.input.Update(k)
		} else {
			m.input2, cmd = m.input2.Update(k)
		}
		return a, cmd
	}
	return a, nil
}
