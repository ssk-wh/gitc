package ui

// infoViewHeight 是左下提交信息区可显示行数。
func (a *App) infoViewHeight() int {
	l := a.panelLayout()
	h := l.bodyH - 2
	if l.split {
		h = l.leftBotH - 2
	}
	if h < 1 {
		h = 1
	}
	return h
}

// clampInfoOffset 限制提交信息滚动。
func (a *App) clampInfoOffset() {
	max := a.infoLineCount() - a.infoViewHeight()
	if max < 0 {
		max = 0
	}
	if a.infoOff > max {
		a.infoOff = max
	}
	if a.infoOff < 0 {
		a.infoOff = 0
	}
}

// infoLineCount 返回提交信息面板（按当前宽度换行后）的行数。
func (a *App) infoLineCount() int {
	w := a.panelLayout().leftW
	if w < 10 {
		w = 10
	}
	return len(a.infoLines(w))
}

// branchViewHeight 是左侧分支区可显示行数（宽窄屏分别取分支面板高度）。
func (a *App) branchViewHeight() int {
	l := a.panelLayout()
	h := l.bodyH - 2
	if l.split {
		h = l.leftTopH - 2
	}
	if h < 1 {
		h = 1
	}
	return h
}

// changesViewHeight 是左下改动区可显示行数。
func (a *App) changesViewHeight() int {
	l := a.panelLayout()
	h := l.bodyH - 2
	if l.split {
		h = l.leftMidH - 2
	}
	if h < 1 {
		h = 1
	}
	return h
}

// selectedChangeRow 返回改动区选中行。
func (a *App) selectedChangeRow() *fileRow {
	if a.changeSel < 0 || a.changeSel >= len(a.changesRows) {
		return nil
	}
	return &a.changesRows[a.changeSel]
}

// selectedChangeNode 返回改动区选中节点。
func (a *App) selectedChangeNode() *fileNode {
	row := a.selectedChangeRow()
	if row == nil {
		return nil
	}
	return row.node
}

// selectedChangeEntry 返回改动区选中文件条目。
func (a *App) selectedChangeEntry() *fileEntry {
	n := a.selectedChangeNode()
	if n == nil || n.dir || len(n.entries) == 0 {
		return nil
	}
	for i := range n.entries {
		if !n.entries[i].staged {
			return &n.entries[i]
		}
	}
	return &n.entries[0]
}

// ensureChangeVisible 修正改动区滚动。
func (a *App) ensureChangeVisible() {
	h := a.changesViewHeight()
	if a.changeSel >= len(a.changesRows) {
		a.changeSel = len(a.changesRows) - 1
	}
	if a.changeSel < 0 {
		a.changeSel = 0
	}
	if a.changeSel < a.changeOff {
		a.changeOff = a.changeSel
	}
	if a.changeSel >= a.changeOff+h {
		a.changeOff = a.changeSel - h + 1
	}
	if a.changeOff < 0 {
		a.changeOff = 0
	}
}

// toggleChangeDir 展开/折叠改动区目录。
func (a *App) toggleChangeDir(n *fileNode) {
	if n == nil || !n.dir {
		return
	}
	cur, seen := a.changesExpanded[n.path]
	if !seen {
		cur = true
	}
	a.changesExpanded[n.path] = !cur
	a.changesTree, a.changesRows = buildFileTreeDefault(a.changes, a.changesExpanded, true)
	for i, r := range a.changesRows {
		if r.node.path == n.path {
			a.changeSel = i
			break
		}
	}
	a.ensureChangeVisible()
}

// restoreFileSelection 按当前选中节点恢复位置。
func (a *App) restoreFileSelection() {
	selPath, off := "", a.fileOff
	if n := a.selectedFileNode(); n != nil {
		selPath = n.path
	}
	a.restoreFileSelectionAt(selPath, off)
}

func (a *App) restoreFileSelectionAt(selPath string, off int) {
	if len(a.fileRows) == 0 {
		a.fileSel, a.fileOff = 0, 0
		return
	}
	a.fileSel = 0
	found := false
	if selPath != "" {
		for i, r := range a.fileRows {
			if r.node.path == selPath {
				a.fileSel = i
				found = true
				break
			}
		}
	}
	if !found {
		for i, r := range a.fileRows {
			if !r.node.dir {
				a.fileSel = i
				break
			}
		}
	}
	maxOff := len(a.fileRows) - a.fileViewHeight()
	if maxOff < 0 {
		maxOff = 0
	}
	a.fileOff = maxInt(0, minInt(off, maxOff))
	a.ensureFileVisible()
}
