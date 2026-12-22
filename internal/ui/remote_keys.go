package ui

import (
	"path"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// remoteParent 返回远程目录的上级（支持 POSIX 与 C:/ 盘符路径）。
func remoteParent(dir string) string {
	d := strings.TrimRight(dir, "/")
	if isWindowsDriveRootPath(d) {
		return d + "/"
	}
	p := path.Dir(dir)
	if p == "" || p == "." {
		return "/"
	}
	if isWindowsDriveRootPath(p) {
		return p + "/"
	}
	return p
}

// isWindowsDriveRootPath 判断 C: 形式。
func isWindowsDriveRootPath(p string) bool {
	return len(p) == 2 && p[1] == ':' &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}

// remoteChild 拼接远程子路径（盘符条目 D: 直接跳到 D:/）。
func remoteChild(dir, name string) string {
	if isWindowsDriveRootPath(name) {
		return strings.ToUpper(name) + "/"
	}
	return path.Join(dir, name)
}

// remoteDirActivate 处理回车/点击当前高亮行。
func (a *App) remoteDirActivate() tea.Cmd {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || m.remoteLoad {
		return nil
	}
	switch {
	case m.sel <= 0:
		return a.remotePick(m.dir)
	case m.sel == 1:
		if parent := remoteParent(m.dir); parent != m.dir {
			return a.remoteEnterDir(parent)
		}
	case m.sel-2 < len(m.dirs):
		return a.remoteEnterDir(remoteChild(m.dir, m.dirs[m.sel-2]))
	}
	return nil
}

// handleRemoteDirKey 处理目录浏览弹窗的键盘操作。
func (a *App) handleRemoteDirKey(k tea.KeyMsg) tea.Cmd {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir {
		return nil
	}
	entries := 2 + len(m.dirs)
	switch k.String() {
	case "esc", "q":
		a.modal = nil
	case "up":
		m.hover = -1
		if m.sel > 0 {
			m.sel--
		}
	case "down":
		m.hover = -1
		if m.sel < entries-1 {
			m.sel++
		}
	case "pgup":
		m.hover = -1
		m.sel -= a.remoteDirRows()
		if m.sel < 0 {
			m.sel = 0
		}
	case "pgdown":
		m.hover = -1
		m.sel += a.remoteDirRows()
		if m.sel >= entries {
			m.sel = entries - 1
		}
	case "left", "backspace":
		if parent := remoteParent(m.dir); parent != m.dir {
			return a.remoteEnterDir(parent)
		}
	case "tab", "shift+tab":
		if m.isWindows && len(m.drives) > 0 {
			cur := strings.ToUpper(m.dir[:1])
			idx := 0
			for i, d := range m.drives {
				if d == cur+":" {
					idx = i
				}
			}
			if k.String() == "shift+tab" {
				idx = (idx - 1 + len(m.drives)) % len(m.drives)
			} else {
				idx = (idx + 1) % len(m.drives)
			}
			return a.remoteEnterDir(m.drives[idx] + "/")
		}
	case "s":
		return a.remotePick(m.dir)
	case "enter", " ":
		return a.remoteDirActivate()
	}
	return nil
}

// remoteDirRows 返回目录列表可见行数（渲染与命中检测共用）。
func (a *App) remoteDirRows() int {
	rows := a.height - 14
	if a.modal != nil && a.modal.kind == modalRemoteDir && a.modal.isWindows {
		rows-- // 盘符标签占一行
	}
	if rows < 5 {
		rows = 5
	}
	if rows > 14 {
		rows = 14
	}
	return rows
}

// remoteDirFirstLine 返回目录列表首行在弹窗中的行号（含边框与上下内边距）。
func remoteDirFirstLine(m *modal) int {
	// Windows：边框+内边距+标题+空行+盘符标签+空行
	// POSIX：  边框+内边距+标题+空行+当前路径+空行
	return 6
}

// remoteDriveTabAt 把鼠标坐标映射到盘符标签；命中返回标签下标。
func (a *App) remoteDriveTabAt(x, y int) (int, bool) {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || !m.isWindows || len(m.drives) == 0 {
		return 0, false
	}
	lines := a.modalBoxLines()
	if len(lines) == 0 {
		return 0, false
	}
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	if y-y0 != 4 || x < x0 || x >= x0+boxW {
		return 0, false
	}
	plain := ansi.Strip(lines[4])
	col := x - x0
	for i, d := range m.drives {
		start, ok := displayColumn(plain, d)
		if ok && col >= start && col < start+strWidth(d) {
			return i, true
		}
	}
	return 0, false
}

// remoteDirRowAt 把鼠标坐标映射到目录列表行；命中返回条目下标。
func (a *App) remoteDirRowAt(x, y int) (int, bool) {
	m := a.modal
	if m == nil || m.kind != modalRemoteDir || m.remoteLoad {
		return 0, false
	}
	lines := a.modalBoxLines()
	if len(lines) == 0 {
		return 0, false
	}
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	rel := y - y0
	if x < x0 || x >= x0+boxW {
		return 0, false
	}
	// 边框(1) + 标题(1) + 空行(1) + 路径(1) + [盘符标签(1)] + 空行(1) = 列表首行。
	first := remoteDirFirstLine(m)
	rows := a.remoteDirRows()
	if rel < first || rel >= first+rows {
		return 0, false
	}
	idx := m.listOff + rel - first
	if idx < 0 || idx >= 2+len(m.dirs) {
		return 0, false
	}
	return idx, true
}
