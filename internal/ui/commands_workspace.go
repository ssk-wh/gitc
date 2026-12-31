package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/config"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/update"
	"github.com/ssk-wh/gitc/internal/workspace"
)

// updateCheckMsg 是启动时检查更新的结果。
type updateCheckMsg struct {
	tag    string
	newer  bool
	manual bool // 用户主动触发（命令面板）时为 true，失败需要反馈
	err    error
}

// checkUpdateCmd 在 Release 构建启动时检查是否有新版本（失败静默）。
func (a *App) checkUpdateCmd() tea.Cmd {
	return a.updateCheckCmd(false)
}

// updateCheckCmd 检查更新；manual 为 true 时表示用户主动触发。
func (a *App) updateCheckCmd(manual bool) tea.Cmd {
	if buildVersion == "" {
		return nil
	}
	cur := buildVersion
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		tag, newer, err := update.Check(ctx, cur, os.Getenv("GITC_REPO"), os.Getenv("GITC_MIRROR"))
		return updateCheckMsg{tag: tag, newer: newer, manual: manual, err: err}
	}
}

// commitProjectSelection 把当前项目区选中行记为“显式选择”供持久化。
func (a *App) commitProjectSelection() {
	rows := a.projectRows()
	if a.projectSel >= 0 && a.projectSel < len(rows) {
		a.savedProjectKey = projectRowKey(rows[a.projectSel])
	}
}

// commitBranchSelection 把当前分支区选中项记为“显式选择”供持久化。
// 切换项目重置侧栏时 sideSelKey 可能暂时为空，此时保留上次保存的分支选中项。
func (a *App) commitBranchSelection() {
	if a.sideSelKey != "" {
		a.savedBranchKey = a.sideSelKey
	}
}

// workspaceFile 生成当前工作区持久化内容（项目列表 + 项目区/分支区显式选中状态）。
// 鼠标悬停只改变实时选中，不会写入这里，避免划过列表覆盖上次真正选择。
func (a *App) workspaceFile() workspace.File {
	f := workspace.File{Version: 1, Projects: a.ProjectPaths()}
	key := a.savedProjectKey
	if key == "" {
		if i := a.currentProjectRowIndex(); i >= 0 {
			if rows := a.projectRows(); i < len(rows) {
				key = projectRowKey(rows[i])
			}
		}
	}
	if strings.HasPrefix(key, "w:") {
		wt := strings.TrimPrefix(key, "w:")
		f.LastProject = wt
		f.LastWorktree = wt
		found := false
		for _, r := range a.projectRows() {
			if r.worktree != nil && cleanProjectPath(r.worktree.Path) == cleanProjectPath(wt) {
				f.LastWorktreeProject = r.project.Path
				found = true
				break
			}
		}
		// worktree 尚未加载时保留启动时恢复出的所属项目，避免提前持久化把它清空。
		if !found && cleanProjectPath(wt) == a.restoreWorktreePath && a.restoreWorktreeProject != "" {
			f.LastWorktreeProject = a.restoreWorktreeProject
		}
	} else if strings.HasPrefix(key, "p:") {
		f.LastProject = strings.TrimPrefix(key, "p:")
	}
	f.LastBranch = a.savedBranchKey
	return f
}

// workspaceRoots 返回需要写入 .gitc-workspace 的本地根目录列表。
func (a *App) workspaceRoots(extra ...string) []string {
	seen := map[string]bool{}
	var roots []string
	all := append([]string(nil), extra...)
	for _, p := range a.projects {
		all = append(all, p.Path)
	}
	for _, root := range all {
		root = cleanProjectPath(root)
		if root == "" || seen[root] || isRemoteProject(root) {
			continue
		}
		seen[root] = true
		roots = append(roots, root)
	}
	return roots
}

// saveWorkspace 把当前项目列表与选中状态写入当前仓库的 .gitc-workspace。
// 远程项目无法写本地文件，跳过。
func (a *App) saveWorkspace() {
	root := cleanProjectPath(a.currentProjectPath)
	if root == "" {
		root = serviceRoot(a.svc)
	}
	if root == "" || isRemoteProject(root) {
		return
	}
	if err := workspace.Write(root, a.workspaceFile()); err != nil {
		a.setToast(i18n.S("写入 .gitc-workspace 失败: ", "write .gitc-workspace failed: ")+firstLine(err.Error()), true)
	}
}

// saveWorkspaceAll 把当前项目组与选中状态写入所有项目根目录的 .gitc-workspace。
func (a *App) saveWorkspaceAll(extra ...string) {
	f := a.workspaceFile()
	for _, root := range a.workspaceRoots(extra...) {
		if err := workspace.Write(root, f); err != nil && root == a.currentProjectPath {
			a.setToast(i18n.S("写入 .gitc-workspace 失败: ", "write .gitc-workspace failed: ")+firstLine(err.Error()), true)
		}
	}
}

// persistWorkspaceSelection 在项目区/分支区选中项变化后静默持久化选中状态。
// 只写已存在的本地项目根目录，避免目录被移除或测试假路径时报错。
func (a *App) persistWorkspaceSelection() {
	if len(a.projects) == 0 {
		return
	}
	f := a.workspaceFile()
	for _, root := range a.workspaceRoots() {
		fi, err := os.Stat(root)
		if err != nil || !fi.IsDir() {
			continue
		}
		_ = workspace.Write(root, f)
	}
}

// toggleProjectExpanded 展开/折叠项目的 worktree 子行，并保持选中行有效。
func (a *App) toggleProjectExpanded(path string) {
	path = cleanProjectPath(path)
	if path == "" {
		return
	}
	a.restoreProjectPending = false
	oldKey := a.selectedProjectRowKey()
	a.projectCollapsed[path] = !a.projectCollapsed[path]
	i := a.findProjectRowByKey(oldKey)
	if i < 0 {
		// 选中的 worktree 行随折叠隐藏：回退到所属项目节点。
		i = a.findProjectRow(func(r projectRow) bool {
			return r.worktree == nil && cleanProjectPath(r.project.Path) == path
		})
	}
	if i < 0 {
		i = a.currentProjectRowIndex()
	}
	if i >= 0 {
		a.projectSel = i
	}
	a.ensureProjectVisible()
	a.commitProjectSelection()
	a.persistWorkspaceSelection()
}

// loadInitialProjects 启动时优先读取当前仓库的 .gitc-workspace，
// 并恢复上次选中的项目区行与分支区条目。
func (a *App) loadInitialProjects(c config.File) {
	root := serviceRoot(a.svc)
	paths := c.Projects
	var ws workspace.File
	hasWS := false
	if !isRemoteProject(root) {
		if f, err := workspace.Load(root); err == nil && len(f.Projects) > 0 {
			paths = f.Projects
			ws = f
			hasWS = true
		}
	}
	a.SetProjects(a.resolveWorkspacePaths(root, paths), root)
	if hasWS {
		a.restoreWorkspaceSelection(ws)
	}
	if a.savedProjectKey == "" {
		a.commitProjectSelection()
	}
}

// restoreWorkspaceSelection 应用 .gitc-workspace 中保存的选中状态。
func (a *App) restoreWorkspaceSelection(ws workspace.File) {
	if ws.LastBranch != "" {
		a.sideSelKey = ws.LastBranch
		a.savedBranchKey = ws.LastBranch
		a.restoreBranchPending = true
	}
	if ws.LastWorktree != "" {
		a.savedProjectKey = "w:" + cleanProjectPath(ws.LastWorktree)
	} else if ws.LastProject != "" {
		a.savedProjectKey = "p:" + cleanProjectPath(ws.LastProject)
	}
	if ws.LastProject == "" && ws.LastWorktree == "" {
		return
	}
	a.restoreProjectPath = cleanProjectPath(ws.LastProject)
	a.restoreWorktreePath = cleanProjectPath(ws.LastWorktree)
	a.restoreWorktreeProject = cleanProjectPath(ws.LastWorktreeProject)
	if a.restoreProjectPath == "" {
		a.restoreProjectPath = a.restoreWorktreePath
	}
	a.restoreProjectPending = true
	a.applyPendingProjectSelection(false)
}

// applyPendingProjectSelection 尝试恢复上次选中的项目区行。
// final 为 true 表示 worktree 列表已加载，可以判定目标 worktree 已不存在并回退。
func (a *App) applyPendingProjectSelection(final bool) bool {
	if !a.restoreProjectPending {
		return false
	}
	targetProject := a.restoreProjectPath
	targetWT := a.restoreWorktreePath
	if a.restoreWorktreeProject != "" {
		targetProject = a.restoreWorktreeProject
	}
	if targetWT != "" {
		if i := a.findProjectRow(func(r projectRow) bool {
			return r.worktree != nil && cleanProjectPath(r.worktree.Path) == targetWT
		}); i >= 0 {
			a.projectSel = i
			a.restoreProjectPending = false
			a.ensureProjectVisible()
			return true
		}
		// worktree 列表尚未加载：先定位到所属项目节点，待加载后再尝试 worktree 行。
		if !final {
			if i := a.findProjectRow(func(r projectRow) bool {
				return r.worktree == nil && cleanProjectPath(r.project.Path) == targetProject
			}); i >= 0 {
				a.projectSel = i
				a.ensureProjectVisible()
			}
			return false
		}
		a.restoreProjectPending = false
		// worktree 已失效/移除：平滑回退到所属项目节点。
		if i := a.findProjectRow(func(r projectRow) bool {
			return r.worktree == nil && cleanProjectPath(r.project.Path) == targetProject
		}); i >= 0 {
			a.projectSel = i
			a.ensureProjectVisible()
			return true
		}
	} else if targetProject != "" {
		if i := a.findProjectRow(func(r projectRow) bool {
			return r.worktree == nil && cleanProjectPath(r.project.Path) == targetProject
		}); i >= 0 {
			a.projectSel = i
			a.restoreProjectPending = false
			a.ensureProjectVisible()
			return true
		}
		// 兼容 last_project 直接保存 worktree 路径的情况。
		if i := a.findProjectRow(func(r projectRow) bool {
			return r.worktree != nil && cleanProjectPath(r.worktree.Path) == targetProject
		}); i >= 0 {
			a.projectSel = i
			a.restoreProjectPending = false
			a.ensureProjectVisible()
			return true
		}
		a.restoreProjectPending = false
	}
	// 目标项目已被移除或无效：回退到当前仓库所在项目行。
	if i := a.currentProjectRowIndex(); i >= 0 {
		a.projectSel = i
	}
	a.ensureProjectVisible()
	return true
}

// finishStartupRestore 完成启动恢复：应用待恢复的项目/worktree 选中行。
// 若本次是从非仓库目录回退启动，且上次选中的是其他 worktree，则把当前仓库
// 上下文切到该 worktree（只切当前仓库，不把 worktree 当作新项目加入列表）。
func (a *App) finishStartupRestore() tea.Cmd {
	if !a.restoreProjectPending {
		return nil
	}
	a.applyPendingProjectSelection(true)
	if !a.startupFallback {
		return nil
	}
	a.startupFallback = false
	rows := a.projectRows()
	if a.projectSel < 0 || a.projectSel >= len(rows) {
		return nil
	}
	r := rows[a.projectSel]
	if r.worktree == nil {
		return nil
	}
	wt := cleanProjectPath(r.worktree.Path)
	if wt == "" || wt == cleanProjectPath(a.currentPath) {
		return nil
	}
	return a.switchToWorktree(r.project.Path, wt)
}

// resolveWorkspacePaths 把 workspace 中的相对路径按仓库根目录解析。
func (a *App) resolveWorkspacePaths(root string, paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		// 远程规范不是本地路径，不能按仓库根目录拼接。
		if !isRemoteProject(p) && !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		out = append(out, p)
	}
	return out
}

const maxCachedCommits = 20000

// saveProjectCache 保存当前项目的界面快照。
func (a *App) saveProjectCache() {
	if a.currentPath == "" {
		return
	}
	commits := a.commits
	if len(commits) > maxCachedCommits {
		commits = commits[:maxCachedCommits]
	}
	copyMap := func(m map[string]int) map[string]int {
		out := make(map[string]int, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	hasFiles := a.filesOwner != "" || len(a.files) > 0 || len(a.content.lines) > 0
	a.projectCache[a.currentPath] = &projectCache{
		commits:        append([]git.Commit(nil), commits...),
		refs:           append([]git.Ref(nil), a.refs...),
		status:         a.status,
		state:          a.state,
		stashes:        append([]git.Stash(nil), a.stashes...),
		builder:        a.builder,
		layout:         a.layout,
		commitColor:    copyMap(a.commitColor),
		branchColor:    copyMap(a.branchColor),
		graphSel:       a.graphSel,
		graphOff:       a.graphOff,
		sideItems:      append(make([]sideItem, 0, len(a.sideItems)), a.sideItems...),
		sideSel:        a.sideSel,
		sideOff:        a.sideOff,
		sideSelKey:     a.sideSelKey,
		branchFilter:   a.branchFilter,
		filterScope:    a.branchFilterScope,
		filterLabel:    a.branchFilterLabel,
		truncated:      a.truncated,
		logComplete:    !a.loadingLog && !a.logFailed && !a.truncated && len(a.commits) <= maxCachedCommits,
		hasFiles:       hasFiles,
		files:          append(make([]fileEntry, 0, len(a.files)), a.files...),
		filesOwner:     a.filesOwner,
		fileSel:        a.fileSel,
		fileOff:        a.fileOff,
		fileExpanded:   cloneBoolMap(a.expanded),
		content:        cloneDetailModel(a.content),
		contentRawDiff: a.contentRawDiff,
		contentHunks:   append([]hunkRange(nil), a.contentHunks...),
		hunkIdx:        a.hunkIdx,
		commitBody:     a.commitBody,
		commitAuthor:   a.commitAuthor,
		commands:       append([]commandEntry(nil), a.commands...),
		logs:           append([]string(nil), a.logs...),
		cmdOffset:      a.cmdOffset,
	}
}

// cloneBoolMap 复制展开状态映射，避免项目缓存共享可变 map。
func cloneBoolMap(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// cloneDetailModel 复制内容区状态，避免缓存与当前视图共享 lines 切片。
func cloneDetailModel(d detailModel) detailModel {
	d.lines = append([]string(nil), d.lines...)
	return d
}

// restoreProjectCache 用缓存立即渲染项目，返回需要异步加载的文件命令。
func (a *App) restoreProjectCache(root string) (tea.Cmd, bool, bool) {
	c, ok := a.projectCache[root]
	if ok {
		// 命令历史按项目保存：切回该项目时恢复，而不是从空开始。
		a.commands = append([]commandEntry(nil), c.commands...)
		a.logs = append([]string(nil), c.logs...)
		a.cmdOffset = c.cmdOffset
		a.clampCmdOffset()
	}
	if !ok || (len(c.commits) == 0 && len(c.refs) == 0) {
		return nil, false, false
	}
	a.commits = append([]git.Commit(nil), c.commits...)
	a.refs = append([]git.Ref(nil), c.refs...)
	a.status = c.status
	a.state = c.state
	a.stashes = append([]git.Stash(nil), c.stashes...)
	if a.currentPath != "" && c.status.Branch != "" {
		a.projectBranch[a.currentPath] = c.status.Branch
	}
	a.commitColor = c.commitColor
	a.branchColor = c.branchColor
	a.branchFilter, a.branchFilterScope, a.branchFilterLabel = c.branchFilter, c.filterScope, c.filterLabel
	a.graphSel, a.graphOff = c.graphSel, c.graphOff
	a.logFailed = !c.logComplete
	a.truncated = c.truncated
	if c.builder != nil {
		a.builder = c.builder
	} else {
		a.builder = graph.NewBuilder()
		for _, commit := range a.commits {
			a.builder.Add(graph.Commit{Hash: commit.Hash, Parents: commit.Parents})
		}
		a.builder.SetColorOf(a.commitColor)
	}
	if c.layout != nil {
		a.layout = c.layout
	} else {
		a.layout = a.builder.Layout()
	}
	a.sideSelKey = c.sideSelKey
	if c.sideItems != nil {
		a.sideItems = append(make([]sideItem, 0, len(c.sideItems)), c.sideItems...)
		a.sideSel, a.sideOff = c.sideSel, c.sideOff
		if a.sideSel >= len(a.sideItems) {
			a.sideSel = len(a.sideItems) - 1
		}
		if a.sideSel < 0 {
			a.sideSel = 0
		}
		if a.sideSel < len(a.sideItems) {
			a.sideSelKey = a.sideItems[a.sideSel].key
		}
		a.ensureSideVisible()
	} else {
		a.rebuildSidebar()
	}
	a.clampSelection()
	a.rebuildChanges()
	a.invalidateView()
	var cmd tea.Cmd
	if c.hasFiles {
		a.files = append(make([]fileEntry, 0, len(c.files)), c.files...)
		a.expanded = cloneBoolMap(c.fileExpanded)
		a.fileTree, a.fileRows = buildFileTree(a.files, a.expanded)
		a.fileSel, a.fileOff = c.fileSel, c.fileOff
		a.filesOwner = c.filesOwner
		a.ensureFileVisible()
		a.content = cloneDetailModel(c.content)
		a.contentRawDiff = c.contentRawDiff
		a.contentHunks = append([]hunkRange(nil), c.contentHunks...)
		a.hunkIdx = c.hunkIdx
		a.commitBody, a.commitAuthor = c.commitBody, c.commitAuthor
		if a.content.loading {
			if a.onDirtyRow() {
				cmd = a.loadWorkingFiles()
			} else if f := a.selectedFile(); f != nil {
				// filesOwner 已命中缓存，直接重载选中文件内容，避免停在 loading。
				cmd = a.loadFileContent(*f, false)
			} else {
				a.filesOwner = ""
				cmd = a.loadFilesForSelection()
			}
		}
	} else if a.onDirtyRow() {
		cmd = a.loadWorkingFiles()
	} else {
		cmd = a.loadFilesForSelection()
	}
	return cmd, true, !c.logComplete
}
