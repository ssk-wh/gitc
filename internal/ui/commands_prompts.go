package ui

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
)

// sameProjectDir 判断两个路径是否指向同一目录，兼容符号链接与 Windows 大小写。
func sameProjectDir(a, b string) bool {
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	if aerr == nil && berr == nil {
		return os.SameFile(ai, bi)
	}
	return cleanProjectPath(a) == cleanProjectPath(b)
}

// chooseProjectDir 校验并添加目录对应的仓库。
func (a *App) chooseProjectDir(dir string) tea.Cmd {
	p := cleanProjectPath(dir)
	if p == "" {
		return nil
	}
	svc, err := a.openRepo(p)
	if err != nil {
		if a.modal != nil && a.modal.kind == modalDirPicker {
			a.modal.err = i18n.S("不是有效的 git 仓库", "not a git repository")
		} else {
			a.setToast(i18n.S("不是有效的 git 仓库: ", "not a git repository: ")+firstLine(err.Error()), true)
		}
		return nil
	}
	root := serviceRoot(svc)
	if root != "" && !sameProjectDir(p, root) {
		msg := i18n.S("所选目录不是 Git 仓库根目录（仓库根目录：", "selected directory is not a Git repository root (root: ") + root + ")"
		if a.modal != nil && a.modal.kind == modalDirPicker {
			a.modal.err = msg
		} else {
			a.setToast(msg, true)
		}
		return nil
	}
	if root != "" {
		p = root
	}
	if a.projectIndex(p) >= 0 {
		if a.modal != nil && a.modal.kind == modalDirPicker {
			a.modal.err = i18n.S("项目已在列表中", "project already added")
		} else {
			a.setToast(i18n.S("项目已在列表中", "project already added"), false)
		}
		return nil
	}
	a.projectPickerLastDir = p
	a.projects = append(a.projects, projectEntry{Name: projectName(p), Path: p})
	a.saveConfig()
	a.saveWorkspaceAll()
	a.rebuildSidebar()
	a.modal = nil
	a.setToast(i18n.S("已添加项目 "+p, "project added: "+p), false)
	return tea.Batch(a.loadProjectBranchesCmd(), a.loadWorktreesCmd())
}

// removeProject 从列表移除项目；移除当前项目时自动切换到剩余第一个。
func (a *App) removeProject(p projectEntry) tea.Cmd {
	if len(a.projects) <= 1 {
		a.setToast(i18n.S("至少保留一个项目", "keep at least one project"), true)
		return nil
	}
	wasCurrent := p.Path == a.currentProjectPath
	selKey := a.selectedProjectRowKey()
	out := make([]projectEntry, 0, len(a.projects))
	for _, e := range a.projects {
		if e.Path != p.Path {
			out = append(out, e)
		}
	}
	a.projects = out
	if i := a.findProjectRowByKey(selKey); i >= 0 {
		a.projectSel = i
	} else if i := a.currentProjectRowIndex(); i >= 0 {
		a.projectSel = i
	} else {
		a.clampProjectSelection(a.projectRows())
	}
	a.ensureProjectVisible()
	a.commitProjectSelection()
	a.saveConfig()
	a.saveWorkspaceAll(p.Path)
	a.rebuildSidebar()
	a.setToast(i18n.S("已移除项目 "+p.Name, "project removed: "+p.Name), false)
	if wasCurrent {
		return a.switchProject(0)
	}
	return nil
}

// —— 弹窗辅助 ——

func (a *App) confirm(title, body, command string, danger bool, action func(*App) tea.Cmd) {
	a.modalHover = 0
	a.modal = &modal{
		kind:      modalConfirm,
		title:     title,
		body:      body,
		command:   command,
		danger:    danger,
		onConfirm: action,
	}
}

func (a *App) prompt(title, placeholder, initial string, onSubmit func(*App, string) tea.Cmd) {
	a.modalHover = 0
	ti := newTextInput(placeholder)
	ti.SetValue(initial)
	ti.CursorEnd()
	a.modal = &modal{
		kind:     modalInput,
		title:    title,
		input:    ti,
		onSubmit: onSubmit,
	}
}

func (a *App) promptLive(title, placeholder string, onChange func(*App, string) tea.Cmd, onSubmit func(*App, string) tea.Cmd) {
	a.modalHover = 0
	ti := newTextInput(placeholder)
	a.modal = &modal{
		kind:     modalInput,
		title:    title,
		input:    ti,
		onChange: onChange,
		onSubmit: onSubmit,
	}
}

func (a *App) promptText(title, placeholder, initial string, onSubmit func(*App, string) tea.Cmd) {
	a.modalHover = 0
	ta := newTextArea(placeholder)
	ta.SetValue(initial)
	ta.CursorEnd()
	a.modal = &modal{
		kind:     modalText,
		title:    title,
		text:     ta,
		onSubmit: onSubmit,
	}
}

func (a *App) choose(title string, choices []choice) {
	if len(choices) == 0 {
		return // 没有可用操作时不弹空菜单
	}
	a.modal = &modal{kind: modalChoice, title: title, choices: choices, hover: -1}
}

// —— 详情加载 ——

func (a *App) beginDetail(key string) int {
	a.detailGen++
	a.detailKey = key
	return a.detailGen
}

func (a *App) closeDetail() {
	a.overlay = overlayNone
	a.rightPressed = false
	a.detail.sel = textSelection{}
	a.detailGen++
	a.detailKey = ""
}

func (a *App) openCommitDetail(sha string) tea.Cmd {
	key := "commit:" + sha
	gen := a.beginDetail(key)
	a.overlay = overlayDetail
	a.detail = detailModel{loading: true, sha: sha, kind: "commit", title: sha}
	svc := a.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		d, err := svc.CommitDetail(ctx, sha)
		if err != nil {
			return detailMsg{gen: gen, key: key, sha: sha, kind: "commit", err: err}
		}
		diff, derr := svc.CommitDiff(ctx, sha, "")
		if derr != nil {
			diff = i18n.S("（无法读取 diff）", "(failed to load diff)")
		}
		return detailMsg{gen: gen, key: key, sha: sha, kind: "commit", title: d.Subject, detail: d, diff: diff}
	}
}

// workingFileTitle 生成工作区文件的展示标题。
func workingFileTitle(f fileEntry) string {
	title := f.status + " " + f.path
	if f.staged {
		title += i18n.S("  (已暂存)", "  (staged)")
	}
	return title
}

// openWorkingFileDiff 打开某个工作区改动文件的单独 diff 浮层。
func (a *App) openWorkingFileDiff(f fileEntry) tea.Cmd {
	return a.openFileDiff(workingFileTitle(f), f.path, f.staged, f.untracked)
}

func (a *App) openFileDiff(title, path string, staged, untracked bool) tea.Cmd {
	key := fmt.Sprintf("file:%t:%t:%s", staged, untracked, path)
	gen := a.beginDetail(key)
	a.overlay = overlayDetail
	a.detail = detailModel{loading: true, kind: "file", title: title}
	svc := a.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		diff, err := svc.WorkingDiff(ctx, path, staged, untracked)
		return detailMsg{gen: gen, key: key, sha: "", kind: "file", title: title, diff: diff, err: err}
	}
}

// openCommitFileDiff 打开某个提交内单个文件的 diff 浮层。
func (a *App) openCommitFileDiff(sha, title, path string) tea.Cmd {
	key := "commit-file:" + sha + ":" + path
	gen := a.beginDetail(key)
	a.overlay = overlayDetail
	a.detail = detailModel{loading: true, kind: "file", title: title, sha: sha}
	svc := a.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		diff, err := svc.CommitDiff(ctx, sha, path)
		return detailMsg{gen: gen, key: key, sha: sha, kind: "file", title: title, diff: diff, err: err}
	}
}

func (a *App) openStashDiff(st git.Stash) tea.Cmd {
	key := "stash:" + st.Hash
	gen := a.beginDetail(key)
	a.overlay = overlayDetail
	a.detail = detailModel{loading: true, kind: "stash", title: st.Subject}
	svc := a.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		diff, err := svc.StashDiff(ctx, st.Hash)
		return detailMsg{gen: gen, key: key, sha: "", kind: "stash", title: st.Subject, diff: diff, err: err}
	}
}

// opName 生成日志中的操作名。
func opName(format string, args ...any) string { return fmt.Sprintf(format, args...) }

// renderPathList 用于确认框展示路径。
func renderPathList(paths []string, limit int) string {
	if len(paths) <= limit {
		return strings.Join(paths, "\n")
	}
	return strings.Join(paths[:limit], "\n") + fmt.Sprintf("\n… (+%d)", len(paths)-limit)
}

// filesMsg 是所选提交的文件列表加载结果。
type filesMsg struct {
	gen    int
	owner  string
	files  []fileEntry
	detail git.CommitDetail
	err    error
}

// contentMsg 是内容区 diff 加载结果。
type contentMsg struct {
	gen     int
	path    string
	title   string
	sha     string
	diff    string
	working bool
	err     error
}

// loadFilesForSelection 根据当前选中行加载文件列表。
// 选中「未提交变更」伪行时展示工作区文件。
func (a *App) loadFilesForSelection() tea.Cmd {
	if a.onDirtyRow() {
		return a.loadWorkingFiles()
	}
	c := a.selectedCommit()
	if c == nil {
		a.files = nil
		a.filesOwner = ""
		a.content = detailModel{loading: false, lines: []string{i18n.S("（没有选中的提交）", "(no commit selected)")}}
		return nil
	}
	owner := "c:" + c.Hash
	if a.filesOwner == owner {
		return nil
	}
	return a.loadCommitFiles(c)
}

// loadWorkingFiles 展示工作区文件。
func (a *App) loadWorkingFiles() tea.Cmd {
	a.filesGen++
	sameOwner := a.filesOwner == "work"
	a.filesOwner = "work"
	a.setFiles(a.workingFileEntries())
	if !sameOwner {
		a.content = detailModel{title: i18n.S("工作区改动", "working tree")}
	}
	if len(a.files) == 0 {
		a.content.lines = []string{i18n.S("（工作区没有改动）", "(no local changes)")}
		return nil
	}
	if f := a.selectedFile(); f != nil {
		return a.loadFileContent(*f, true)
	}
	a.content.lines = []string{i18n.S("选择文件查看修改内容", "select a file to view its diff")}
	return nil
}

// loadCommitFiles 异步加载提交文件列表。
func (a *App) loadCommitFiles(c *git.Commit) tea.Cmd {
	a.filesGen++
	gen := a.filesGen
	owner := "c:" + c.Hash
	if a.filesOwner != owner {
		a.files = nil
		a.fileTree, a.fileRows = nil, nil
		a.fileSel, a.fileOff = 0, 0
	}
	a.filesOwner = owner
	a.commitBody = ""
	a.content = detailModel{loading: true, sha: c.Hash, title: c.Short + " " + sanitize.Line(c.Subject),
		lines: []string{
			"commit " + c.Hash,
			"Author: " + sanitize.Line(c.Author),
			"Date:   " + c.When.Format("2006-01-02 15:04:05"),
			"",
			sanitize.Line(c.Subject),
			"",
			i18n.S("选择左侧文件查看修改内容", "select a file to view its diff"),
		}}
	svc := a.svc
	sha := c.Hash
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		d, err := svc.CommitDetail(ctx, sha)
		files := make([]fileEntry, 0, len(d.Files))
		for _, f := range d.Files {
			files = append(files, fileEntry{path: f.Path, origPath: f.OldPath, status: f.Status})
		}
		return filesMsg{gen: gen, owner: owner, files: files, detail: d, err: err}
	}
}

// loadFileContent 异步加载选中文件的内容/diff。
func (a *App) loadFileContent(f fileEntry, working bool) tea.Cmd {
	a.contentGen++
	gen := a.contentGen
	svc := a.svc
	title := workingFileTitle(f)
	if working && strings.HasSuffix(f.path, "/") {
		a.content = detailModel{title: title, entry: f, working: true, lines: []string{
			i18n.S("未跟踪目录：空格暂存整个目录，d 丢弃", "untracked directory: Space to stage, d to discard"),
		}}
		return nil
	}
	owner := "work"
	if !working {
		owner = strings.TrimPrefix(a.filesOwner, "c:")
	}
	offset := 0
	if a.content.entry.path == f.path && a.content.working == working && a.content.sha == owner {
		offset = a.content.offset
	}
	a.content = detailModel{loading: true, title: title, sha: owner, entry: f, working: working, offset: offset}
	if working {
		path, staged, untracked := f.path, f.staged, f.untracked
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
			defer cancel()
			diff, err := svc.WorkingDiff(ctx, path, staged, untracked)
			return contentMsg{gen: gen, path: path, title: title, sha: owner, working: true, diff: diff, err: err}
		}
	}
	path := f.path
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		diff, err := svc.CommitDiff(ctx, owner, path)
		return contentMsg{gen: gen, path: path, title: title, sha: owner, diff: diff, err: err}
	}
}
