package ui

import (
	"sort"
	"strings"
	"time"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// 尺寸计算
func (a *App) graphHeight() int {
	h := a.height - 2
	if h < 3 {
		h = 3
	}
	return h
}

func (a *App) sidebarVisible() bool { return a.width >= 90 && a.height >= 15 }

func (a *App) sidebarWidth() int {
	w := a.width / 4
	if w < 24 {
		w = 24
	}
	if w > 34 {
		w = 34
	}
	return w
}

func (a *App) graphWidth() int {
	w := a.width
	if a.sidebarVisible() {
		w -= a.sidebarWidth() + 1
	}
	if w < 20 {
		w = 20
	}
	return w
}

func (a *App) bodyHeight() int { return a.graphHeight() }

// dirtyOffset 返回图区顶部未提交伪行占用的行数。
func (a *App) dirtyOffset() int {
	if a.status.Dirty() {
		return 1
	}
	return 0
}

// clearCommitSelection 清除 Ctrl 多选区间。
func (a *App) clearCommitSelection() { a.commitAnchor = -1 }

// commitSelectionRows 返回多选区间 [lo,hi]（至少两行才有效）。
func (a *App) commitSelectionRows() (lo, hi int, ok bool) {
	if a.commitAnchor < 0 {
		return 0, 0, false
	}
	lo, hi = a.commitAnchor, a.graphSel
	if lo > hi {
		lo, hi = hi, lo
	}
	if lo < a.dirtyOffset() || hi >= a.totalRows() || hi <= lo {
		return 0, 0, false
	}
	return lo, hi, true
}

// commitSelectionCount 返回多选提交数（未多选返回 0）。
func (a *App) commitSelectionCount() int {
	lo, hi, ok := a.commitSelectionRows()
	if !ok {
		return 0
	}
	return hi - lo + 1
}

// rowInCommitSelection 判断提交行是否在多选区间内。
func (a *App) rowInCommitSelection(row int) bool {
	lo, hi, ok := a.commitSelectionRows()
	return ok && row >= lo && row <= hi
}

func (a *App) totalRows() int { return len(a.visibleCommits()) + a.dirtyOffset() }

func (a *App) onDirtyRow() bool { return a.graphSel == 0 && a.dirtyOffset() == 1 }

// visibleCommits 返回当前应展示的提交（搜索结果 / 本地过滤 / 全部）。
func (a *App) visibleCommits() []git.Commit {
	if a.searchResults != nil {
		return a.searchResults
	}
	if a.filter == "" {
		return a.commits
	}
	return a.filteredCommits()
}

func (a *App) filteredCommits() []git.Commit {
	if a.viewCache == nil {
		q := strings.ToLower(a.filter)
		res := make([]git.Commit, 0, len(a.commits))
		for _, c := range a.commits {
			if strings.Contains(strings.ToLower(c.Subject), q) ||
				strings.Contains(strings.ToLower(c.Author), q) ||
				strings.HasPrefix(c.Hash, q) {
				res = append(res, c)
			}
		}
		a.viewCache = res
	}
	return a.viewCache
}

// viewLayout 返回当前可见提交的图布局（过滤时重算）。
func (a *App) viewLayout() *graph.Layout {
	if a.searchResults == nil && a.filter == "" {
		return a.layout
	}
	if a.graphCache == nil {
		b := graph.NewBuilder()
		b.SetColorOf(a.commitColor)
		for _, c := range a.visibleCommits() {
			b.Add(graph.Commit{Hash: c.Hash, Parents: c.Parents})
		}
		a.graphCache = b.Layout()
	}
	return a.graphCache
}

// selectedCommit 返回当前选中的提交；选中伪行时返回 nil。
func (a *App) selectedCommit() *git.Commit {
	vc := a.visibleCommits()
	idx := a.graphSel - a.dirtyOffset()
	if idx < 0 || idx >= len(vc) {
		return nil
	}
	return &vc[idx]
}

// clampSelection 修正选中行与滚动偏移。
func (a *App) clampSelection() {
	total := a.totalRows()
	if total == 0 {
		a.graphSel, a.graphOff = 0, 0
		return
	}
	if a.graphSel >= total {
		a.graphSel = total - 1
	}
	if a.graphSel < 0 {
		a.graphSel = 0
	}
	a.ensureGraphVisible()
}

func (a *App) ensureGraphVisible() {
	h := a.commitViewHeight()
	if a.graphSel < a.graphOff {
		a.graphOff = a.graphSel
	}
	if a.graphSel >= a.graphOff+h {
		a.graphOff = a.graphSel - h + 1
	}
	if a.graphOff < 0 {
		a.graphOff = 0
	}
}

// restoreSelection 在重载后按 sha 恢复选中行。
func (a *App) restoreSelection() {
	if a.selHash == "" {
		a.clampSelection()
		return
	}
	vc := a.visibleCommits()
	for i, c := range vc {
		if c.Hash == a.selHash {
			a.graphSel = i + a.dirtyOffset()
			a.ensureGraphVisible()
			return
		}
	}
	a.clampSelection()
}

// rememberSelection 记录当前选中提交。
func (a *App) rememberSelection() {
	if c := a.selectedCommit(); c != nil {
		a.selHash = c.Hash
	} else {
		a.selHash = ""
	}
}

// rebuildSidebar 重新构建侧栏并保持选中项稳定。
func (a *App) rebuildSidebar() {
	defer a.finishSidebarRebuild()
	key := a.sideSelKey
	var items []sideItem
	add := func(it sideItem) { items = append(items, it) }

	// 分支按 tip 提交时间倒序（用户要求默认按最新提交时间排序）。
	tipTime := make(map[string]time.Time, len(a.commits))
	for _, c := range a.commits {
		tipTime[c.Hash] = c.When
	}
	sortRefs := func(refs []git.Ref) {
		sort.SliceStable(refs, func(i, j int) bool {
			ti, tj := tipTime[refs[i].Target], tipTime[refs[j].Target]
			if !ti.Equal(tj) {
				return ti.After(tj)
			}
			return refs[i].Name < refs[j].Name
		})
	}
	locals := make([]git.Ref, 0, 8)
	for _, ref := range a.refs {
		if ref.Kind == git.RefLocal {
			locals = append(locals, ref)
		}
	}
	sortRefs(locals)
	for _, ref := range locals {
		mark := "  "
		if ref.Head {
			mark = "* "
		}
		add(sideItem{kind: sideBranch, label: mark + sanitize.Line(ref.Name), key: "b:" + ref.Name, section: "branches", ref: ref})
	}
	remotes := make([]git.Ref, 0, 8)
	for _, ref := range a.refs {
		if ref.Kind == git.RefRemote {
			remotes = append(remotes, ref)
		}
	}
	sortRefs(remotes)
	for _, ref := range remotes {
		add(sideItem{kind: sideRemote, label: "  " + sanitize.Line(ref.Name), key: "r:" + ref.Name, section: "remote", ref: ref})
	}
	tags := make([]git.Ref, 0, 8)
	for _, ref := range a.refs {
		if ref.Kind == git.RefTag {
			tags = append(tags, ref)
		}
	}
	sortRefs(tags)
	for _, ref := range tags {
		add(sideItem{kind: sideTag, label: "  " + sanitize.Line(ref.Name), key: "t:" + ref.Name, section: "tags", ref: ref})
	}
	for _, st := range a.stashes {
		label := "  " + st.Selector
		subject := sanitize.Line(st.Subject)
		if i := strings.Index(subject, ":"); i >= 0 && strings.HasPrefix(subject, "WIP on") {
			subject = strings.TrimSpace(subject[i+1:])
		}
		if subject != "" {
			label += " " + subject
		}
		add(sideItem{kind: sideStash, label: label, key: "s:" + st.Selector, section: "stash", stash: st})
	}

	a.sideItems = items
	if key != "" {
		for i, it := range items {
			if it.key == key {
				a.sideSel = i
				return
			}
		}
		// 原选中分支已被删除或列表变化：优先回退到当前分支，保持有效选中项。
		if a.status.Branch != "" {
			headKey := "b:" + a.status.Branch
			for i, it := range items {
				if it.key == headKey {
					a.sideSel = i
					a.sideSelKey = it.key
					return
				}
			}
		}
	}
	if a.sideSel >= len(items) {
		a.sideSel = len(items) - 1
	}
	if a.sideSel < 0 {
		a.sideSel = 0
	}
	if len(items) > 0 && a.sideSel < len(items) {
		a.sideSelKey = items[a.sideSel].key
	} else {
		a.sideSelKey = ""
	}
}

// workingFileEntries 把工作区状态转为文件区条目。
func (a *App) workingFileEntries() []fileEntry {
	var out []fileEntry
	for _, f := range a.status.Staged {
		out = append(out, fileEntry{path: f.Path, origPath: f.OrigPath, status: f.Label(true), staged: true})
	}
	for _, f := range a.status.Unstaged {
		out = append(out, fileEntry{path: f.Path, origPath: f.OrigPath, status: f.Label(false), unmerged: f.Unmerged})
	}
	for _, f := range a.status.Untracked {
		out = append(out, fileEntry{path: f.Path, status: "?", untracked: true})
	}
	return out
}

// selectedFileRow 返回文件区当前选中行。
func (a *App) selectedFileRow() *fileRow {
	if a.fileSel < 0 || a.fileSel >= len(a.fileRows) {
		return nil
	}
	return &a.fileRows[a.fileSel]
}

// selectedFileNode 返回当前选中的文件/目录节点。
func (a *App) selectedFileNode() *fileNode {
	row := a.selectedFileRow()
	if row == nil {
		return nil
	}
	return row.node
}
