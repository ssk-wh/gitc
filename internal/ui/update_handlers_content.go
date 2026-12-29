package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
	"github.com/ssk-wh/gitc/internal/update"
)

// onCommandMsg 处理 commandMsg 消息。
func (a *App) onCommandMsg(m commandMsg) (tea.Model, tea.Cmd) {
	line := sanitize.Secrets(sanitize.Line(m.line))
	opID := m.opID
	if opID == 0 && a.busy {
		opID = a.opID
	}
	status := 0
	if opID != 0 {
		status = a.opStatus[opID]
	}
	a.commands = append(a.commands, commandEntry{at: m.at, line: line, opID: opID, status: status})
	if len(a.commands) > 300 {
		a.commands = a.commands[len(a.commands)-300:]
	}
	a.clampCmdOffset()
	return a, nil
}

// onCopyMsg 处理 copyMsg 消息。
func (a *App) onCopyMsg(m copyMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		a.setToast(i18n.S("复制失败: ", "copy failed: ")+firstLine(m.err.Error()), true)
	} else {
		a.setToast(i18n.S("已复制: ", "copied: ")+m.label, false)
	}
	return a, nil
}

// onProgressMsg 处理 progressMsg 消息。
func (a *App) onProgressMsg(m progressMsg) (tea.Model, tea.Cmd) {
	if m.id != a.opID || !a.busy {
		return a, nil
	}
	line := strings.TrimSpace(m.line)
	if line != "" {
		a.setToast(line, false)
		a.opProgress = append(a.opProgress, sanitize.Secrets(sanitize.Line(line)))
		if len(a.opProgress) > 500 {
			a.opProgress = a.opProgress[len(a.opProgress)-500:]
		}
	}
	return a, nil
}

// onSquashMessagesMsg 处理 squashMessagesMsg 消息。
func (a *App) onSquashMessagesMsg(m squashMessagesMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.projectGen {
		return a, nil
	}
	if m.err != nil {
		a.setToast(firstLine(m.err.Error()), true)
		return a, nil
	}
	if a.status.OID != m.head {
		a.setToast(i18n.S("提交已变化，请刷新后重试", "commits changed; refresh and retry"), true)
		return a, nil
	}
	a.openSquashPrompt(m.svc, m.hashes, m.head, m.parent, m.msg)
	return a, nil
}

// onDashboardMsg 处理 dashboardMsg 消息。
func (a *App) onDashboardMsg(m dashboardMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		a.setToast(firstLine(m.err.Error()), true)
		return a, nil
	}
	if len(m.rows) == 0 {
		a.setToast(i18n.S("没有项目", "no projects"), false)
		return a, nil
	}
	choices := make([]choice, 0, len(m.rows))
	for _, r := range m.rows {
		desc := sanitize.Line(r.branch)
		if r.err != "" {
			desc = i18n.S("无法读取", "failed to read")
		} else {
			if r.ahead > 0 {
				desc += fmt.Sprintf("  ↑%d", r.ahead)
			}
			if r.behind > 0 {
				desc += fmt.Sprintf("  ↓%d", r.behind)
			}
			if r.dirty > 0 {
				desc += fmt.Sprintf("  ~%d", r.dirty)
			}
		}
		path := r.path
		choices = append(choices, choice{
			label: sanitize.Line(r.name),
			desc:  desc,
			action: func(a *App) tea.Cmd {
				if idx := a.projectIndex(path); idx >= 0 {
					return a.switchProject(idx)
				}
				return nil
			},
		})
	}
	a.choose(i18n.S("多仓库概览（选择切换）", "repositories (select to switch)"), choices)
	return a, nil
}

// onReflogMsg 处理 reflogMsg 消息。
func (a *App) onReflogMsg(m reflogMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		a.setToast(firstLine(m.err.Error()), true)
		return a, nil
	}
	if len(m.lines) == 0 {
		a.setToast(i18n.S("没有 reflog 记录", "no reflog entries"), false)
		return a, nil
	}
	choices := make([]choice, 0, len(m.lines))
	for _, line := range m.lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		h := fields[0]
		choices = append(choices, choice{
			submenu: true,
			label:   truncate(line, 60),
			action: func(a *App) tea.Cmd {
				a.confirm(i18n.S("回到 "+shortSHA(h), "reset to "+shortSHA(h)),
					i18n.S("将 reset --hard 到该记录；未提交改动会先备份到 stash", "reset --hard to this entry; uncommitted changes are backed up first"),
					"git reset --hard "+shortSHA(h), true, func(a *App) tea.Cmd {
						return a.backupAndReset(h, "", "reset --hard "+shortSHA(h))
					})
				return nil
			},
		})
	}
	a.choose(i18n.S("最近的 reflog（选择要回到的记录）", "recent reflog (choose an entry)"), choices)
	return a, nil
}

// onUpdateCheckMsg 处理 updateCheckMsg 消息。
func (a *App) onUpdateCheckMsg(m updateCheckMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		// 启动时的自动检查保持静默；用户主动检查失败时给出镜像提示与风险警告。
		if m.manual {
			a.setToast(update.MirrorHint(), true)
			a.toastTTL = 6 * time.Second
		}
		return a, nil
	}
	if m.newer && m.tag != "" {
		a.latestVersion = m.tag
		a.updateAvailable = true
		a.setPersistentToast(updateHintText(m.tag))
	} else if m.manual {
		a.setToast(i18n.S("已是最新版本", "already up to date"), false)
	}
	return a, nil
}

// onCommitMessageMsg 处理 commitMessageMsg 消息。
func (a *App) onCommitMessageMsg(m commitMessageMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.projectGen {
		return a, nil
	}
	if m.err != nil {
		a.setToast(firstLine(m.err.Error()), true)
		return a, nil
	}
	a.clearCommitSelection()
	a.editCommitMessagePrompt(m.svc, m.sha, m.message)
	return a, nil
}

// onCompareMsg 处理 compareMsg 消息。
func (a *App) onCompareMsg(m compareMsg) (tea.Model, tea.Cmd) {
	if a.overlay != overlayDetail || a.detail.kind != "compare" || m.gen != a.detailGen || m.key != a.detailKey {
		return a, nil
	}
	a.detail.loading = false
	a.detail.sel = textSelection{}
	if m.err != nil {
		a.detail.err = firstLine(m.err.Error())
		a.detail.lines = nil
		return a, nil
	}
	a.detail.title = m.title
	a.detail.lines = buildCompareLines(m.summary)
	a.detail.offset = 0
	return a, nil
}

// onDetailMsg 处理 detailMsg 消息。
func (a *App) onDetailMsg(m detailMsg) (tea.Model, tea.Cmd) {
	if a.overlay != overlayDetail || m.gen != a.detailGen || m.key != a.detailKey {
		return a, nil
	}
	a.detail.loading = false
	a.detail.sel = textSelection{}
	if m.err != nil {
		a.detail.err = m.err.Error()
		a.detail.lines = nil
		return a, nil
	}
	if m.kind == "commit" {
		a.detail.title = m.title
		a.detail.lines = buildCommitDetailLines(m.detail, m.diff)
	} else {
		a.detail.title = m.title
		a.detail.lines = buildPlainDiffLines(m.diff)
	}
	a.detail.offset = 0
	return a, nil
}

// onFilesMsg 处理 filesMsg 消息。
func (a *App) onFilesMsg(m filesMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.filesGen {
		return a, nil
	}
	if m.err != nil {
		a.content = detailModel{title: i18n.S("文件列表", "files"), err: firstLine(m.err.Error()), retry: "files"}
		a.setToast(firstLine(m.err.Error()), true)
		return a, nil
	}
	a.setFiles(m.files)
	a.commitBody = m.detail.Body
	a.commitAuthor = m.detail.Author
	if f := a.selectedFile(); f != nil {
		return a, a.loadFileContent(*f, a.filesOwner == "work")
	}
	if len(a.files) == 0 {
		a.content = detailModel{loading: false, title: i18n.S("文件列表", "files"),
			lines: []string{i18n.S("（该提交没有文件变更）", "(no file changes in this commit)")}}
	}
	return a, nil
}

// onContentMsg 处理 contentMsg 消息。
func (a *App) onContentMsg(m contentMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.contentGen {
		return a, nil
	}
	a.content.loading = false
	a.content.title = m.title
	a.content.sha = m.sha
	a.content.working = m.working
	if m.err != nil {
		a.content.err = firstLine(m.err.Error())
		a.content.lines = nil
		a.content.retry = "content"
		a.contentRawDiff = ""
		a.contentHunks = nil
		a.hunkIdx = 0
	} else {
		a.content.err = ""
		a.content.lines = buildPlainDiffLines(m.diff)
		a.content.retry = ""
		a.contentRawDiff = m.diff
		a.contentHunks = parseHunks(splitDiffLines(m.diff))
		a.hunkIdx = 0
	}
	a.clampContentScroll()
	return a, nil
}

// onSearchDoneMsg 处理 searchDoneMsg 消息。
func (a *App) onSearchDoneMsg(m searchDoneMsg) (tea.Model, tea.Cmd) {
	if m.gen != a.searchGen || m.query != a.searchQuery {
		return a, nil
	}
	a.searching = false
	if m.err != nil {
		a.setToast(firstLine(m.err.Error()), true)
		return a, nil
	}
	a.searchResults = m.commits
	a.filter = ""
	a.selHash = ""
	a.graphSel = 0
	a.graphOff = 0
	a.invalidateView()
	a.clampSelection()
	filesCmd := a.loadFilesForSelection()
	if m.truncated {
		a.setToast(fmt.Sprintf(i18n.S("搜索结果过多，仅显示前 %d 条", "too many results, showing first %d"), maxSearchResult), false)
	} else {
		a.setToast(fmt.Sprintf(i18n.S("全历史搜索：%d 条结果", "full-history search: %d results"), len(m.commits)), false)
	}
	return a, filesCmd
}
