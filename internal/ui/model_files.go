package ui

import (
	"sort"
	"strings"
)

// selectedFile 返回文件区当前选中的文件条目；目录或空返回 nil。
func (a *App) selectedFile() *fileEntry {
	n := a.selectedFileNode()
	if n == nil || n.dir || len(n.entries) == 0 {
		return nil
	}
	// 优先展示工作区（未暂存）条目
	for i := range n.entries {
		if !n.entries[i].staged {
			return &n.entries[i]
		}
	}
	return &n.entries[0]
}

// setFiles 更新文件列表并重建树形视图。
func (a *App) setFiles(files []fileEntry) {
	selPath, off := "", a.fileOff
	if n := a.selectedFileNode(); n != nil {
		selPath = n.path
	}
	a.files = files
	a.rebuildFileTree()
	a.restoreFileSelectionAt(selPath, off)
}

// buildFileTree 依据文件路径构建目录树（同名文件合并条目）并按展开状态生成可见行。
func buildFileTree(files []fileEntry, expanded map[string]bool) ([]*fileNode, []fileRow) {
	return buildFileTreeDefault(files, expanded, false)
}

// buildFileTreeDefault 构建树；defaultExpand 控制未记录过的目录是否默认展开。
func buildFileTreeDefault(files []fileEntry, expanded map[string]bool, defaultExpand bool) ([]*fileNode, []fileRow) {
	roots := []*fileNode{}
	dirs := map[string]*fileNode{}
	for _, fe := range files {
		raw := strings.ReplaceAll(fe.path, "\\", "/")
		if raw == "" {
			continue
		}
		if strings.HasSuffix(raw, "/") {
			// git 对整目录未跟踪时只给一个 "docs/" 占位：显示为可操作的目录条目，
			// 不再生成空文件名；可整目录暂存/丢弃。
			name := strings.Trim(raw, "/") + "/"
			roots = append(roots, &fileNode{name: name, path: raw, entries: []fileEntry{fe}})
			continue
		}
		path := strings.Trim(raw, "/")
		parts := strings.Split(path, "/")
		cur := &roots
		curPath := ""
		for i, part := range parts {
			if i == len(parts)-1 {
				found := false
				for _, n := range *cur {
					if !n.dir && n.path == fe.path {
						n.entries = append(n.entries, fe)
						found = true
						break
					}
				}
				if !found {
					*cur = append(*cur, &fileNode{name: part, path: fe.path, entries: []fileEntry{fe}})
				}
				break
			}
			if curPath == "" {
				curPath = part
			} else {
				curPath += "/" + part
			}
			n := dirs[curPath]
			if n == nil {
				n = &fileNode{name: part, path: curPath, dir: true}
				dirs[curPath] = n
				*cur = append(*cur, n)
			}
			cur = &n.children
		}
	}
	sortFileTree(roots)
	var rows []fileRow
	var walk func(nodes []*fileNode, depth int)
	walk = func(nodes []*fileNode, depth int) {
		for _, n := range nodes {
			rows = append(rows, fileRow{node: n, depth: depth})
			if n.dir {
				exp, seen := expanded[n.path]
				if !seen {
					exp = defaultExpand
				}
				if exp {
					walk(n.children, depth+1)
				}
			}
		}
	}
	walk(roots, 0)
	return roots, rows
}

// sortFileTree 目录优先、名称排序。
func sortFileTree(nodes []*fileNode) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].dir != nodes[j].dir {
			return nodes[i].dir
		}
		return nodes[i].name < nodes[j].name
	})
	for _, n := range nodes {
		if n.dir {
			sortFileTree(n.children)
		}
	}
}

// rebuildFileTree 重建右侧抽屉文件树。
func (a *App) rebuildFileTree() {
	a.fileTree, a.fileRows = buildFileTreeDefault(a.files, a.expanded, true)
}

// rebuildFileRows 按当前展开状态刷新抽屉可见行。
func (a *App) rebuildFileRows() {
	a.fileTree, a.fileRows = buildFileTreeDefault(a.files, a.expanded, true)
}

// rebuildChanges 重建左下工作区改动树。
func (a *App) rebuildChanges() {
	var selPath string
	if n := a.selectedChangeNode(); n != nil {
		selPath = n.path
	}
	a.changes = a.workingFileEntries()
	a.changesTree, a.changesRows = buildFileTreeDefault(a.changes, a.changesExpanded, true)
	a.changeSel = 0
	if selPath != "" {
		for i, r := range a.changesRows {
			if r.node.path == selPath {
				a.changeSel = i
				break
			}
		}
	}
	a.ensureChangeVisible()
}
