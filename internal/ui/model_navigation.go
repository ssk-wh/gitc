package ui

// nextPane 循环切换焦点。
func (a *App) nextPane(delta int) {
	order := []Pane{PaneProjects, PaneBranches, PaneInfo, PaneCommits, PaneFiles, PaneContent, PaneLog}
	idx := -1
	for i, p := range order {
		if p == a.pane {
			idx = i
			break
		}
	}
	for i := 0; i < len(order); i++ {
		if idx < 0 {
			idx = 0
		} else {
			idx = (idx + delta + len(order)) % len(order)
		}
		p := order[idx]
		if p == PaneLog && len(a.commands) == 0 {
			continue
		}
		if p == PaneProjects && !a.panelLayout().split {
			continue
		}
		a.pane = p
		break
	}
	a.ensurePaneVisible()
}

// altFocus 处理 Alt+方向键的区域切换。
// 上/下按空间行移动；文件与内容同排时用左/右切换，日志区在其下方。
func (a *App) altFocus(dir string) {
	if !a.panelLayout().split {
		return
	}
	hasLog := len(a.commands) > 0
	switch dir {
	case "up":
		switch a.pane {
		case PaneInfo:
			a.pane = PaneBranches
		case PaneBranches:
			a.pane = PaneProjects
		case PaneFiles, PaneContent:
			a.pane = PaneCommits
		case PaneLog:
			a.pane = PaneFiles
		}
	case "down":
		switch a.pane {
		case PaneProjects:
			a.pane = PaneBranches
		case PaneBranches:
			a.pane = PaneInfo
		case PaneCommits:
			a.pane = PaneFiles
		case PaneFiles, PaneContent:
			if hasLog {
				a.pane = PaneLog
			}
		}
	case "left":
		switch a.pane {
		case PaneCommits:
			a.pane = PaneBranches
		case PaneFiles:
			a.pane = PaneInfo
		case PaneContent:
			a.pane = PaneFiles
		case PaneLog:
			a.pane = PaneInfo
		}
	case "right":
		switch a.pane {
		case PaneProjects, PaneBranches:
			a.pane = PaneCommits
		case PaneInfo:
			a.pane = PaneFiles
		case PaneFiles:
			a.pane = PaneContent
		}
	}
	a.ensurePaneVisible()
}

// ensurePaneVisible 让各区的选中项滚入可视范围。
func (a *App) ensurePaneVisible() {
	switch a.pane {
	case PaneProjects:
		a.ensureProjectVisible()
	case PaneBranches:
		a.ensureSideVisible()
	case PaneChanges:
		a.ensureChangeVisible()
	case PaneCommits:
		a.ensureGraphVisible()
	case PaneFiles:
		a.ensureFileVisible()
	case PaneContent:
		a.clampContentScroll()
	case PaneLog:
		a.clampCmdOffset()
	case PaneInfo:
		a.clampInfoOffset()
	}
}

// projectViewHeight 返回项目区可视行数。
func (a *App) projectViewHeight() int {
	h := a.panelLayout().projH - 2
	if h < 1 {
		h = 1
	}
	return h
}

// clampProjectSelection 把项目区选中行修正到有效范围：
// 越界时优先回退到当前仓库所在项目行，避免默认落到最底部项目。
func (a *App) clampProjectSelection(rows []projectRow) {
	if len(rows) == 0 {
		a.projectSel, a.projectOff = 0, 0
		return
	}
	if a.projectSel >= 0 && a.projectSel < len(rows) {
		return
	}
	if i := a.currentProjectRowIndex(); i >= 0 && i < len(rows) {
		a.projectSel = i
		return
	}
	if a.projectSel >= len(rows) {
		a.projectSel = len(rows) - 1
	}
	if a.projectSel < 0 {
		a.projectSel = 0
	}
}

// ensureProjectVisible 修正项目区滚动。
func (a *App) ensureProjectVisible() {
	rows := a.projectRows()
	if len(rows) == 0 {
		a.projectSel, a.projectOff = 0, 0
		return
	}
	a.clampProjectSelection(rows)
	h := a.projectViewHeight()
	if a.projectSel < a.projectOff {
		a.projectOff = a.projectSel
	}
	if a.projectSel >= a.projectOff+h {
		a.projectOff = a.projectSel - h + 1
	}
	if maxOff := len(rows) - h; a.projectOff > maxOff {
		a.projectOff = maxOff
	}
	if a.projectOff < 0 {
		a.projectOff = 0
	}
}

// ensureFileVisible 修正文件区滚动。
func (a *App) ensureFileVisible() {
	h := a.fileViewHeight()
	if a.fileSel >= len(a.fileRows) {
		a.fileSel = len(a.fileRows) - 1
	}
	if a.fileSel < 0 {
		a.fileSel = 0
	}
	if a.fileSel < a.fileOff {
		a.fileOff = a.fileSel
	}
	if a.fileSel >= a.fileOff+h {
		a.fileOff = a.fileSel - h + 1
	}
	if a.fileOff < 0 {
		a.fileOff = 0
	}
}

// clampContentScroll 限制内容区滚动。
func (a *App) clampContentScroll() {
	max := len(a.content.lines) - a.contentViewHeight()
	if max < 0 {
		max = 0
	}
	if a.content.offset > max {
		a.content.offset = max
	}
	if a.content.offset < 0 {
		a.content.offset = 0
	}
}

// selectedSideItem 返回当前侧栏条目。
func (a *App) selectedSideItem() *sideItem {
	if a.sideSel < 0 || a.sideSel >= len(a.sideItems) {
		return nil
	}
	return &a.sideItems[a.sideSel]
}

// moveSidebar 移动侧栏选中项并同步 key。
func (a *App) moveSidebar(delta int) {
	if len(a.sideItems) == 0 {
		return
	}
	a.sideSel += delta
	if a.sideSel < 0 {
		a.sideSel = 0
	}
	if a.sideSel >= len(a.sideItems) {
		a.sideSel = len(a.sideItems) - 1
	}
	a.sideSelKey = a.sideItems[a.sideSel].key
	a.ensureSideVisible()
	a.commitBranchSelection()
	a.persistWorkspaceSelection()
}

// jumpSection 在侧栏中跳到上一个/下一个非空分组。
func (a *App) jumpSection(dir int) {
	if len(a.sideItems) == 0 {
		return
	}
	sections := []string{}
	for _, it := range a.sideItems {
		if len(sections) == 0 || sections[len(sections)-1] != it.section {
			sections = append(sections, it.section)
		}
	}
	cur := ""
	if it := a.selectedSideItem(); it != nil {
		cur = it.section
	}
	idx := 0
	for i, s := range sections {
		if s == cur {
			idx = i
		}
	}
	idx += dir
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sections) {
		idx = len(sections) - 1
	}
	target := sections[idx]
	for i, it := range a.sideItems {
		if it.section == target {
			a.sideSel = i
			break
		}
	}
	a.sideSelKey = a.sideItems[a.sideSel].key
	a.ensureSideVisible()
	a.commitBranchSelection()
	a.persistWorkspaceSelection()
}
