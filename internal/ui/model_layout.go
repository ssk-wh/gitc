package ui

// toggleFileDir 展开/折叠目录。
func (a *App) toggleFileDir(n *fileNode) {
	if n == nil || !n.dir {
		return
	}
	cur, seen := a.expanded[n.path]
	if !seen {
		cur = true
	}
	a.expanded[n.path] = !cur
	a.rebuildFileRows()
	for i, r := range a.fileRows {
		if r.node.path == n.path {
			a.fileSel = i
			break
		}
	}
	a.ensureFileVisible()
}

// panelLayout 计算布局：左侧分支区（全高）+ 右侧提交区/固定抽屉。
type panelLayout struct {
	split     bool
	leftW     int
	rightW    int
	bodyH     int
	projH     int
	leftTopH  int
	leftMidH  int
	leftBotH  int
	rightTopH int
	rightBotH int
	drawerH   int
	cmdH      int
}

func (a *App) panelLayout() panelLayout {
	bodyH := a.bodyHeight()
	if a.width < 100 {
		return panelLayout{split: false, leftW: a.width, bodyH: bodyH}
	}
	lw := a.leftW
	if lw <= 0 {
		lw = a.width * 27 / 100
	}
	if lw < 24 {
		lw = 24
	}
	maxW := a.width - 42
	if maxW < 24 {
		maxW = 24
	}
	if lw > maxW {
		lw = maxW
	}
	clampTop := func(v int) int {
		if v <= 0 {
			v = bodyH * 48 / 100
		}
		if v < 8 {
			v = 8
		}
		if v > bodyH-8 {
			v = bodyH - 8
		}
		if v < 3 {
			v = 3
		}
		return v
	}
	top := clampTop(a.rightTopH)
	bot := bodyH - top
	cmdH := 0
	if len(a.commands) > 0 {
		cmdH = a.cmdH
		if cmdH <= 0 {
			cmdH = 6
			if bot < 12 {
				cmdH = 3
			}
		}
		if cmdH > bot-5 {
			cmdH = bot - 5
		}
		if cmdH < 2 {
			cmdH = 2
		}
	}
	drawerH := bot - 1 - cmdH
	if cmdH > 0 {
		drawerH--
	}
	if drawerH < 3 {
		drawerH = 3
	}
	// 左上角项目区：项目 + 展开的 worktree；支持手动拖动高度
	projH := a.projectH
	if projH <= 0 {
		projH = len(a.projectRows()) + 2
		if projH < 3 {
			projH = 3
		}
		if projH > 7 {
			projH = 7
		}
	}
	if projH > bodyH-10 {
		projH = bodyH - 10
	}
	if projH < 3 {
		projH = 3
	}
	avail := bodyH - projH - 1
	// 左侧分支 + 提交信息；提交信息默认高度与文件区（抽屉）一致
	ltop := a.leftTopH
	if ltop <= 0 {
		ltop = avail - drawerH - 1
	}
	if ltop < 4 {
		ltop = 4
	}
	if ltop > avail-4 {
		ltop = avail - 4
	}
	linfo := avail - ltop - 1
	if linfo < 4 {
		linfo = 4
		ltop = avail - linfo - 1
	}
	return panelLayout{
		split:     true,
		leftW:     lw,
		rightW:    a.width - lw - 1,
		bodyH:     bodyH,
		projH:     projH,
		leftTopH:  ltop,
		leftBotH:  linfo,
		rightTopH: top,
		rightBotH: bot,
		drawerH:   drawerH,
		cmdH:      cmdH,
	}
}

// commandViewHeight 是命令历史区可显示行数。
func (a *App) commandViewHeight() int {
	l := a.panelLayout()
	h := l.bodyH - 2
	if l.split && l.cmdH > 0 {
		h = l.cmdH - 2
	}
	if h < 1 {
		h = 1
	}
	return h
}

// clampCmdOffset 限制命令历史滚动。
func (a *App) clampCmdOffset() {
	avail := a.commandViewHeight()
	max := len(a.commands) - avail
	if max < 0 {
		max = 0
	}
	if a.cmdOffset > max {
		a.cmdOffset = max
	}
	if a.cmdOffset < 0 {
		a.cmdOffset = 0
	}
}

// SetLeftWidth 设置分支区宽度（来自配置）。
func (a *App) SetLeftWidth(w int) { a.leftW = w }

// SetDrawerLeft 设置抽屉文件列宽度（来自配置）。
func (a *App) SetDrawerLeft(w int) { a.drawerLeftW = w }

// SetRightTop 设置提交区高度（来自配置）。
func (a *App) SetRightTop(h int) { a.rightTopH = h }

// SetLeftTop 设置左侧分支区高度（来自配置）。
func (a *App) SetLeftTop(h int) { a.leftTopH = h }

// SetLeftMid 设置左侧改动区高度（来自配置）。
func (a *App) SetLeftMid(h int) { a.leftMidH = h }

// LeftWidth 返回当前分支区宽度（供保存配置）。
func (a *App) LeftWidth() int { return a.panelLayout().leftW }

// commitViewHeight 是提交区可显示行数（去掉面板标题）。
func (a *App) commitViewHeight() int {
	l := a.panelLayout()
	h := l.bodyH - 2
	if l.split {
		h = l.rightTopH - 2
	}
	if h < 1 {
		h = 1
	}
	return h
}

// drawerHeight 是抽屉总高度（含双列标题行）。
func (a *App) drawerHeight() int {
	if a.panelLayout().split {
		h := a.panelLayout().drawerH
		if h < 3 {
			h = 3
		}
		return h
	}
	h := a.panelLayout().bodyH - 7
	if h < 3 {
		h = 3
	}
	return h
}

// drawerBodyHeight 是抽屉内容行数（去掉标题行）。
func (a *App) drawerBodyHeight() int {
	h := a.drawerHeight() - 2
	if h < 1 {
		h = 1
	}
	return h
}

// fileViewHeight 是文件列可显示行数。
func (a *App) fileViewHeight() int { return a.drawerBodyHeight() }

// contentViewHeight 是内容列可显示行数。
func (a *App) contentViewHeight() int { return a.drawerBodyHeight() }
