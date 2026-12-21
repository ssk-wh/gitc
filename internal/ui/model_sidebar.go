package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

// sidebarLines 生成侧栏显示行（含分组标题）。
type sideLine struct {
	text    string
	header  bool
	itemIdx int    // -1 表示标题
	section string // 所属分组（标题行也带）
}

func (a *App) sidebarLines() []sideLine {
	var lines []sideLine
	for _, sec := range []string{"branches", "remote", "tags", "stash"} {
		n := a.sectionCount(sec)
		if n == 0 && sec != "branches" {
			continue
		}
		collapsed := a.collapsed[sec]
		arrow := "▾"
		if collapsed {
			arrow = "▸"
		}
		lines = append(lines, sideLine{text: arrow + " " + sectionTitle(sec, n), header: true, itemIdx: -1, section: sec})
		if collapsed {
			continue
		}
		for i, it := range a.sideItems {
			if it.section == sec {
				lines = append(lines, sideLine{text: it.label, itemIdx: i, section: sec})
			}
		}
	}
	if len(lines) == 0 {
		lines = append(lines, sideLine{text: i18n.S("  （无引用）", "  (no refs)"), header: true, itemIdx: -1, section: "branches"})
	}
	return lines
}

// toggleSection 折叠/展开分组。
func (a *App) toggleSection(section string) {
	if section == "" {
		return
	}
	a.collapsed[section] = !a.collapsed[section]
	// 折叠后若选中项被隐藏，移动到可见项
	if a.collapsed[section] {
		if it := a.selectedSideItem(); it != nil && it.section == section {
			lines := a.sidebarLines()
			for _, ln := range lines {
				if ln.itemIdx >= 0 {
					a.sideSel = ln.itemIdx
					a.sideSelKey = a.sideItems[a.sideSel].key
					break
				}
			}
			a.commitBranchSelection()
			a.persistWorkspaceSelection()
		}
	}
	a.ensureSideVisible()
}

func (a *App) sectionCount(section string) int {
	n := 0
	for _, it := range a.sideItems {
		if it.section == section {
			n++
		}
	}
	return n
}

func sectionTitle(section string, n int) string {
	name := strings.ToUpper(section)
	switch section {
	case "branches":
		name = "LOCAL"
	case "remote":
		name = "REMOTE"
	case "tags":
		name = "TAGS"
	case "stash":
		name = "STASH"
	case "projects":
		name = i18n.S("项目", "PROJECTS")
	case "changes":
		name = i18n.S("CHANGES", "CHANGES")
	}
	if n > 0 {
		return fmt.Sprintf("%s (%d)", name, n)
	}
	return name
}

// finishSidebarRebuild 在启动恢复分支选中项后，把选中项滚入可视区一次。
func (a *App) finishSidebarRebuild() {
	if a.restoreBranchPending && len(a.sideItems) > 0 {
		a.ensureSideVisible()
		a.restoreBranchPending = false
	}
}

func (a *App) ensureSideVisible() {
	lines := a.sidebarLines()
	if len(lines) == 0 {
		return
	}
	target := 0
	for i, ln := range lines {
		if ln.itemIdx == a.sideSel {
			target = i
			break
		}
	}
	h := a.branchViewHeight()
	if target < a.sideOff {
		a.sideOff = target
	}
	if target >= a.sideOff+h {
		a.sideOff = target - h + 1
	}
	if maxOff := len(lines) - h; a.sideOff > maxOff {
		a.sideOff = maxOff
	}
	if a.sideOff < 0 {
		a.sideOff = 0
	}
}

// refsByTarget 建立提交 -> 引用 的映射。
func (a *App) refsAt(hash string) []git.Ref {
	var out []git.Ref
	for _, r := range a.refs {
		if r.Target == hash {
			out = append(out, r)
		}
	}
	// 本地分支优先
	sort.SliceStable(out, func(i, j int) bool { return refOrder(out[i].Kind) < refOrder(out[j].Kind) })
	return out
}

func refOrder(kind string) int {
	switch kind {
	case git.RefLocal:
		return 0
	case git.RefRemote:
		return 1
	case git.RefTag:
		return 2
	case git.RefStash:
		return 3
	}
	return 4
}

// refBadge 是提交行上的一个引用徽标；本地分支与同名远端合并为 branch|remote。
type refBadge struct {
	label string
	kind  string
	name  string
}

// refBadges 返回提交的徽标，顺序为本地分支、远程分支、tag。
func (a *App) refBadges(hash string) []refBadge {
	var locals, remotes, tags []git.Ref
	for _, r := range a.refsAt(hash) {
		switch r.Kind {
		case git.RefLocal:
			locals = append(locals, r)
		case git.RefRemote:
			remotes = append(remotes, r)
		case git.RefTag:
			tags = append(tags, r)
		}
	}
	sort.SliceStable(locals, func(i, j int) bool { return locals[i].Name < locals[j].Name })
	sort.SliceStable(remotes, func(i, j int) bool { return remotes[i].Name < remotes[j].Name })
	sort.SliceStable(tags, func(i, j int) bool { return tags[i].Name < tags[j].Name })
	merged := make([]bool, len(remotes))
	remoteParts := make([][]string, len(locals))
	for ri, r := range remotes {
		best, bestLen := -1, -1
		for li, l := range locals {
			if strings.HasSuffix(r.Name, "/"+l.Name) && len(l.Name) > bestLen {
				best, bestLen = li, len(l.Name)
			}
		}
		if best >= 0 {
			if remote := strings.TrimSuffix(r.Name, "/"+locals[best].Name); remote != "" {
				remoteParts[best] = append(remoteParts[best], remote)
				merged[ri] = true
			}
		}
	}
	out := make([]refBadge, 0, len(locals)+len(remotes)+len(tags))
	for li, l := range locals {
		label := l.Name
		if l.Head {
			label = "*" + label
		}
		parts := append([]string{label}, remoteParts[li]...)
		out = append(out, refBadge{label: strings.Join(parts, "|"), kind: git.RefLocal, name: l.Name})
	}
	for i, r := range remotes {
		if !merged[i] {
			out = append(out, refBadge{label: r.Name, kind: git.RefRemote, name: r.Name})
		}
	}
	for _, t := range tags {
		out = append(out, refBadge{label: t.Name, kind: git.RefTag, name: t.Name})
	}
	return out
}
