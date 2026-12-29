package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/clipboard"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
)

func spinnerTickCmd() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinnerTickMsg{} })
}

// runSearch 全历史搜索（标题 + 作者）。
func (a *App) runSearch(query string) tea.Cmd {
	a.searchGen++
	gen := a.searchGen
	svc := a.svc
	a.searching = true
	a.searchQuery = query
	a.searchResults = nil
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		seen := make(map[string]bool, 1024)
		var list []git.Commit
		add := func(c git.Commit) bool {
			if seen[c.Hash] {
				return true
			}
			seen[c.Hash] = true
			list = append(list, c)
			return len(list) < maxSearchResult
		}
		err := svc.SearchLog(ctx, query, maxSearchResult, add)
		if err != nil {
			return searchDoneMsg{gen: gen, query: query, err: err}
		}
		if len(list) < maxSearchResult {
			_ = svc.SearchAuthorLog(ctx, query, maxSearchResult, add)
		}
		// sha 前缀：回退到直接解析引用
		if len(list) == 0 && isHexPrefix(query) {
			if c, err := svc.LogOne(ctx, query); err == nil && c.Hash != "" {
				add(c)
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].When.After(list[j].When) })
		return searchDoneMsg{gen: gen, query: query, commits: list, truncated: len(list) >= maxSearchResult}
	}
}

// isHexPrefix 判断是否为 4-40 位十六进制。
func isHexPrefix(s string) bool {
	if len(s) < 4 || len(s) > 40 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// copyMsg 是复制操作结果。
type copyMsg struct {
	label string
	err   error
}

// copyLabel 生成提示里展示的短文本。
func copyLabel(text string) string {
	label := strings.ReplaceAll(text, "\n", " ")
	runes := []rune(label)
	if len(runes) > 24 {
		label = string(runes[:24]) + "…"
	}
	return label
}

// clipboardWrite 可在测试中替换，便于断言实际写入剪贴板的内容。
var clipboardWrite = clipboard.Copy

// copyText 复制文本到系统剪贴板。
func copyText(text string) tea.Cmd {
	label := copyLabel(text)
	return func() tea.Msg {
		return copyMsg{label: label, err: clipboardWrite(text)}
	}
}

// copyToClipboard 立即显示“已复制”提示，再异步写剪贴板。
// 剪贴板写入在部分平台较慢，若等命令返回才提示，界面会一直停留在上一条消息。
func (a *App) copyToClipboard(text string) tea.Cmd {
	a.setToast(i18n.S("已复制: ", "copied: ")+copyLabel(text), false)
	return copyText(text)
}

// commitMessageMsg 是读取到的完整提交信息。
type commitMessageMsg struct {
	gen     int
	svc     git.Service
	sha     string
	message string
	err     error
}

// loadCommitMessageCmd 读取提交原始信息，随后打开编辑框。
func (a *App) loadCommitMessageCmd(sha string) tea.Cmd {
	svc := a.svc
	gen := a.projectGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		msg, err := svc.CommitMessage(ctx, sha)
		return commitMessageMsg{gen: gen, svc: svc, sha: sha, message: msg, err: err}
	}
}

// editCommitMessagePrompt 打开提交信息编辑框并确认改写历史。
func (a *App) editCommitMessagePrompt(svc git.Service, sha, msg string) {
	a.promptText(i18n.S("编辑提交信息 "+shortSHA(sha)+"（改写历史）", "edit commit message "+shortSHA(sha)), "", msg, func(a *App, v string) tea.Cmd {
		v = strings.TrimSpace(v)
		if v == "" {
			a.setToast(i18n.S("提交信息不能为空", "commit message required"), true)
			return nil
		}
		a.confirm(i18n.S("改写提交信息", "rewrite commit message"),
			i18n.S("会重写该提交及其后续提交；已推送时需强推。", "Rewrites this commit and descendants; a pushed branch needs force-push."),
			"git rebase --onto <new> "+shortSHA(sha), true, func(a *App) tea.Cmd {
				return a.runOp("edit message "+shortSHA(sha), func(ctx context.Context) (string, error) {
					return svc.EditCommitMessage(ctx, sha, v)
				})
			})
		return nil
	})
}

// squashPlan 校验多选区间并返回合并所需的提交与父提交。
func (a *App) squashPlan() (hashes []string, head, parent, msg string, err error) {
	if a.filter != "" || a.searchResults != nil {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("搜索/过滤状态下不能合并提交", "cannot squash while filtering"))
	}
	if a.status.Detached {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("分离 HEAD 状态下不能合并提交", "cannot squash on detached HEAD"))
	}
	if len(a.status.Staged) > 0 {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("存在已暂存改动，请先提交或取消暂存", "unstage changes before squashing"))
	}
	lo, hi, ok := a.commitSelectionRows()
	if !ok {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("请先用 Shift+↑↓ 或 Ctrl 点击选择至少两个连续提交", "select at least two consecutive commits with Shift+arrows or Ctrl-click first"))
	}
	if lo != a.dirtyOffset() {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("只能合并从最新提交（HEAD）开始的一段", "squash must start from HEAD"))
	}
	commits := a.visibleCommits()
	i0, i1 := lo-a.dirtyOffset(), hi-a.dirtyOffset()
	if i0 < 0 || i1 >= len(commits) {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("所选提交已失效，请重新选择", "selection is stale"))
	}
	selected := commits[i0 : i1+1]
	head = selected[0].Hash
	if a.status.OID != "" && head != a.status.OID {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("只能合并当前 HEAD 开始的提交", "squash must start from HEAD"))
	}
	for k := 0; k < len(selected)-1; k++ {
		if len(selected[k].Parents) != 1 || selected[k].Parents[0] != selected[k+1].Hash {
			return nil, "", "", "", fmt.Errorf("%s", i18n.S("所选提交不是一条线性历史（含合并提交）", "selection is not a linear chain"))
		}
	}
	oldest := selected[len(selected)-1]
	if len(oldest.Parents) == 0 {
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("不能合并到根提交", "cannot squash the root commit"))
	}
	parent = oldest.Parents[0]
	for _, c := range selected {
		hashes = append(hashes, c.Hash)
	}
	var lines []string
	for i := len(selected) - 1; i >= 0; i-- {
		lines = append(lines, selected[i].Subject)
	}
	msg = strings.Join(lines, string(rune(10)))
	return hashes, head, parent, msg, nil
}

// squashMessagesMsg 是选中提交的完整信息集合。
type squashMessagesMsg struct {
	gen    int
	svc    git.Service
	hashes []string
	head   string
	parent string
	msg    string
	err    error
}

// loadSquashMessagesCmd 异步读取所有选中提交的完整提交信息（标题 + 正文）。
func (a *App) loadSquashMessagesCmd(hashes []string, head, parent string) tea.Cmd {
	svc := a.svc
	gen := a.projectGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		parts := make([]string, 0, len(hashes))
		for i := len(hashes) - 1; i >= 0; i-- {
			msg, err := svc.CommitMessage(ctx, hashes[i])
			if err != nil {
				return squashMessagesMsg{gen: gen, svc: svc, err: err}
			}
			if msg = strings.TrimSpace(msg); msg != "" {
				parts = append(parts, msg)
			}
		}
		return squashMessagesMsg{gen: gen, svc: svc, hashes: hashes, head: head, parent: parent, msg: strings.Join(parts, string(rune(10))+string(rune(10)))}
	}
}

// squashPrompt 合并多选提交：先读取完整提交信息，再打开编辑框。
func (a *App) squashPrompt() tea.Cmd {
	hashes, head, parent, _, err := a.squashPlan()
	if err != nil {
		a.setToast(err.Error(), true)
		return nil
	}
	return a.loadSquashMessagesCmd(hashes, head, parent)
}

// openSquashPrompt 用完整提交信息集合打开合并编辑框。
func (a *App) openSquashPrompt(svc git.Service, hashes []string, head, parent, msg string) {
	n := len(hashes)
	a.promptText(fmt.Sprintf(i18n.S("合并 %d 个提交（改写历史，可编辑提交信息）", "squash %d commits"), n), "", msg, func(a *App, v string) tea.Cmd {
		v = strings.TrimSpace(v)
		if v == "" {
			a.setToast(i18n.S("提交信息不能为空", "commit message required"), true)
			return nil
		}
		a.confirm(fmt.Sprintf(i18n.S("确认合并 %d 个提交", "confirm squash of %d commits"), n),
			fmt.Sprintf(i18n.S("合并只在本地改写历史，不会推送；合并前 HEAD 为 %s，可用 U 撤销或手动 reset 回去。已推送过的分支如需同步，需你手动强推。", "Squash rewrites history locally only and never pushes. Pre-squash HEAD is %s; press U to undo or reset manually. An already pushed branch needs a manual force-push to sync."), shortSHA(head)),
			"git reset --soft "+shortSHA(parent)+" && git commit", true, func(a *App) tea.Cmd {
				return a.runOp(fmt.Sprintf("squash %d commits", n), func(ctx context.Context) (string, error) {
					return svc.Squash(ctx, head, parent, v)
				})
			})
		a.modal.undoable = true
		return nil
	})
}
