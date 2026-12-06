package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/stats"
)

// hunkRange 是 unified diff 中一个 hunk 的行范围 [start, end)（含 @@ 行）。
type hunkRange struct{ start, end int }

// splitDiffLines 把原始 diff 拆成行（保留 tab，兼容 CRLF）。
func splitDiffLines(diff string) []string {
	if strings.TrimSpace(diff) == "" {
		return nil
	}
	diff = strings.ReplaceAll(diff, "\r\n", "\n")
	return strings.Split(strings.TrimRight(diff, "\n"), "\n")
}

// parseHunks 解析 diff 中的 hunk 边界。
func parseHunks(lines []string) []hunkRange {
	var out []hunkRange
	cur := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "@@") {
			if cur >= 0 {
				out = append(out, hunkRange{cur, i})
			}
			cur = i
		}
	}
	if cur >= 0 {
		out = append(out, hunkRange{cur, len(lines)})
	}
	return out
}

// buildHunkPatch 构造只包含指定 hunk 的补丁（diff header + hunk）。
func buildHunkPatch(lines []string, hunks []hunkRange, idx int) string {
	if idx < 0 || idx >= len(hunks) || len(hunks) == 0 {
		return ""
	}
	headerEnd := hunks[0].start
	if headerEnd <= 0 || headerEnd > len(lines) {
		return ""
	}
	h := hunks[idx]
	if h.start < 0 || h.end > len(lines) || h.start >= h.end {
		return ""
	}
	var b strings.Builder
	for _, l := range lines[:headerEnd] {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	for _, l := range lines[h.start:h.end] {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String()
}

// moveHunk 切换当前 hunk 并滚动到其起始位置。
func (a *App) moveHunk(delta int) {
	if len(a.contentHunks) == 0 {
		return
	}
	a.hunkIdx += delta
	if a.hunkIdx < 0 {
		a.hunkIdx = 0
	}
	if a.hunkIdx >= len(a.contentHunks) {
		a.hunkIdx = len(a.contentHunks) - 1
	}
	h := a.contentHunks[a.hunkIdx]
	a.content.offset = h.start
	if a.content.offset > 2 {
		a.content.offset -= 2
	}
	a.clampContentScroll()
}

// stageHunk 暂存内容区当前 hunk（仅工作区未暂存 diff）。
func (a *App) stageHunk() tea.Cmd {
	if !a.content.working {
		a.setToast(i18n.S("提交内容不能按 hunk 暂存", "cannot stage hunks of a commit"), true)
		return nil
	}
	f := a.content.entry
	if f.path == "" || f.untracked || strings.HasSuffix(f.path, "/") {
		a.setToast(i18n.S("该文件没有可处理的 hunk", "no hunk in this file"), false)
		return nil
	}
	if a.hunkIdx < 0 || a.hunkIdx >= len(a.contentHunks) {
		a.setToast(i18n.S("当前 diff 没有 hunk", "no hunk in this diff"), false)
		return nil
	}
	lines := splitDiffLines(a.contentRawDiff)
	patch := buildHunkPatch(lines, a.contentHunks, a.hunkIdx)
	if patch == "" {
		return nil
	}
	path := f.path
	if f.staged {
		stats.Record("hunk_unstage", 0, true)
		return a.runOp("apply --cached -R "+path, func(ctx context.Context) (string, error) {
			return a.svc.ApplyPatchReverse(ctx, patch)
		})
	}
	stats.Record("hunk_stage", 0, true)
	return a.runOp("apply --cached "+path, func(ctx context.Context) (string, error) {
		return a.svc.ApplyPatch(ctx, patch)
	})
}

// contentHunkActive 表示当前内容区是否支持 hunk 暂存。
func (a *App) contentHunkActive() bool {
	f := a.content.entry
	return a.content.working && f.path != "" && !f.untracked &&
		!strings.HasSuffix(f.path, "/") && len(a.contentHunks) > 0
}
