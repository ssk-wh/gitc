package ui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/workspace"
)

// switchToWorktree 切换当前仓库上下文到某个 worktree，不改变项目列表。
func (a *App) switchToWorktree(projectPath, wtPath string) tea.Cmd {
	if wtPath == "" || wtPath == a.currentPath {
		return nil
	}
	if a.busy {
		return a.busyToast()
	}
	a.saveProjectCache()
	svc, err := a.openRepo(wtPath)
	if err != nil {
		a.setToast(i18n.S("打开 worktree 失败: ", "open worktree failed: ")+firstLine(err.Error()), true)
		return nil
	}
	if a.stream != nil {
		a.stream.cancel()
		a.stream = nil
	}
	if a.opCancel != nil {
		a.opCancel()
		a.opCancel = nil
	}
	if r, ok := svc.(*git.Repo); ok {
		r.SetCommandHook(a.LogCommand)
	}
	a.svc = svc
	root := serviceRoot(svc)
	if root == "" {
		root = cleanProjectPath(wtPath)
	}
	a.currentPath = root
	a.currentProjectPath = cleanProjectPath(projectPath)
	a.restoreProjectPending = false
	a.resetForProject()
	// 记录最近打开的项目/worktree（非仓库目录启动时按它恢复当前仓库）。
	a.saveConfig()
	fileCmd, restored, reloadLog := a.restoreProjectCache(root)
	a.projectSel = a.projectRowIndex(func(r projectRow) bool { return r.worktree != nil && r.worktree.Path == root })
	a.ensureProjectVisible()
	a.commitProjectSelection()
	a.commitBranchSelection()
	a.persistWorkspaceSelection()
	var base tea.Cmd
	if _, ok := a.worktrees[cleanProjectPath(projectPath)]; !ok {
		base = a.loadWorktreesCmd()
	}
	if restored {
		a.verifyAfterRestore = true
		cmds := []tea.Cmd{a.refreshCmd(false)}
		if fileCmd != nil {
			cmds = append(cmds, fileCmd)
		}
		if base != nil {
			cmds = append(cmds, base)
		}
		if reloadLog {
			cmds = append(cmds, a.reloadLogCmdPreserve())
		}
		return tea.Batch(cmds...)
	}
	cmds := []tea.Cmd{a.refreshCmd(true), a.reloadLogCmd()}
	if base != nil {
		cmds = append(cmds, base)
	}
	return tea.Batch(cmds...)
}

// projectRowIndex 返回满足条件的项目树行下标。
func (a *App) projectRowIndex(match func(projectRow) bool) int {
	for i, r := range a.projectRows() {
		if match(r) {
			return i
		}
	}
	return 0
}

// addRemoteProject 把验证通过的远程项目加入列表。
func (a *App) addRemoteProject(spec string) tea.Cmd {
	if a.projectIndex(spec) >= 0 {
		a.setToast(i18n.S("项目已在列表中", "project already added"), false)
		return nil
	}
	a.projects = append(a.projects, projectEntry{Name: projectName(spec), Path: spec})
	a.saveConfig()
	a.saveWorkspaceAll()
	a.rebuildSidebar()
	a.setToast(i18n.S("已添加远程项目 "+spec, "remote project added: "+spec), false)
	return a.loadProjectBranchesCmd()
}

// switchProject 打开并切换到指定项目，重置该仓库的界面状态。
func (a *App) switchProject(idx int) tea.Cmd {
	if idx < 0 || idx >= len(a.projects) {
		return nil
	}
	p := a.projects[idx]
	if p.Path == a.currentPath {
		return nil
	}
	if a.busy {
		return a.busyToast()
	}
	a.saveProjectCache()
	svc, err := a.openRepo(p.Path)
	if err != nil {
		a.setToast(i18n.S("打开项目失败: ", "open project failed: ")+firstLine(err.Error()), true)
		return nil
	}
	if a.stream != nil {
		a.stream.cancel()
		a.stream = nil
	}
	if a.opCancel != nil {
		a.opCancel()
		a.opCancel = nil
	}
	if r, ok := svc.(*git.Repo); ok {
		r.SetCommandHook(a.LogCommand)
	}
	a.svc = svc
	root := serviceRoot(svc)
	if root == "" {
		root = p.Path
	}
	paths := a.ProjectPaths()
	if !isRemoteProject(root) {
		if ws, err := workspace.Load(root); err == nil && len(ws.Projects) > 0 {
			paths = ws.Projects
		}
	}
	a.currentPath = root
	a.currentProjectPath = root
	a.restoreProjectPending = false
	a.resetForProject()
	a.SetProjects(paths, root)
	fileCmd, restored, reloadLog := a.restoreProjectCache(root)
	a.projectSel = a.projectRowIndex(func(r projectRow) bool { return r.worktree == nil && r.project.Path == root })
	a.ensureProjectVisible()
	a.saveConfig()
	a.commitProjectSelection()
	a.commitBranchSelection()
	a.persistWorkspaceSelection()
	sessCmd := a.ensureSessionCmd(remoteHostOf(root))
	// worktree 列表仅在尚未加载时补一次；分支列表与 worktree 不在每次切换时全量重扫，
	// 避免后台同时启动大量 git 子进程造成切换卡顿。
	var metaCmd tea.Cmd
	if _, ok := a.worktrees[cleanProjectPath(root)]; !ok {
		metaCmd = a.loadWorktreesCmd()
	}
	if restored {
		// 先用缓存渲染，由随后的一次完整刷新校验是否有外部变化。
		a.verifyAfterRestore = true
		cmds := []tea.Cmd{a.refreshCmd(false)}
		if fileCmd != nil {
			cmds = append(cmds, fileCmd)
		}
		if metaCmd != nil {
			cmds = append(cmds, metaCmd)
		}
		if reloadLog {
			cmds = append(cmds, a.reloadLogCmdPreserve())
		}
		if sessCmd != nil {
			cmds = append(cmds, sessCmd)
		}
		return tea.Batch(cmds...)
	}
	a.sideSelKey = "p:" + root
	a.rebuildSidebar()
	a.projectSel = a.projectRowIndex(func(r projectRow) bool { return r.worktree == nil && r.project.Path == root })
	a.ensureProjectVisible()
	a.commitProjectSelection()
	a.commitBranchSelection()
	a.persistWorkspaceSelection()
	cmds := []tea.Cmd{a.refreshCmd(true), a.reloadLogCmd()}
	if metaCmd != nil {
		cmds = append(cmds, metaCmd)
	}
	if sessCmd != nil {
		cmds = append(cmds, sessCmd)
	}
	return tea.Batch(cmds...)
}

// resetForProject 清理切换仓库后不应保留的状态。
func (a *App) resetForProject() {
	a.refreshGen++
	a.logGen++
	a.searchGen++
	a.detailGen++
	a.projectGen++
	a.detailKey = ""
	a.filesGen++
	a.contentGen++
	a.busy = false
	a.taskName = ""
	a.loadingLog = false
	a.logFailed = false
	a.truncated = false
	a.commits = nil
	a.refs = nil
	a.status = git.Status{}
	a.state = git.RepoState{}
	a.stashes = nil
	a.builder = graph.NewBuilder()
	a.layout = a.builder.Layout()
	a.commitColor = map[string]int{}
	a.branchColor = map[string]int{}
	a.files = nil
	a.fileTree = nil
	a.fileRows = nil
	a.fileSel, a.fileOff, a.filesOwner = 0, 0, ""
	a.changes = nil
	a.changesTree = nil
	a.changesRows = nil
	a.changeSel, a.changeOff = 0, 0
	a.content = detailModel{}
	a.detail = detailModel{}
	a.overlay = overlayNone
	a.modal = nil
	a.searchActive = false
	a.filter, a.searchQuery = "", ""
	a.searchResults = nil
	a.searching = false
	a.branchFilter, a.branchFilterScope, a.branchFilterLabel = "", "", ""
	a.clearCommitSelection()
	a.graphSel, a.graphOff, a.selHash = 0, 0, ""
	a.hoverRow, a.hoverProject, a.hoverSide, a.hoverFile, a.hoverChange = -1, -1, -1, -1, -1
	a.sideItems = nil
	a.sideSel, a.sideOff, a.sideSelKey = 0, 0, ""
	a.commands = nil
	a.logs = nil
	a.cmdOffset = 0
	a.infoOff = 0
	a.expanded = map[string]bool{}
	a.changesExpanded = map[string]bool{}
	a.collapsed = map[string]bool{}
	a.invalidateView()
}

// dirPickedMsg 是系统目录选择框的结果。
type dirPickedMsg struct {
	gen  int
	path string
	err  error
}

// revealLocalFile 在文件管理器中打开文件或其所在目录；本地不存在时提示。
func (a *App) revealLocalFile(path string) tea.Cmd {
	if isRemoteProject(serviceRoot(a.svc)) {
		a.setToast(i18n.S("远程项目不支持在本地文件管理器中打开", "remote project has no local files to reveal"), true)
		return nil
	}
	root := a.svc.RootPath()
	if root == "" {
		a.setToast(i18n.S("本地找不到文件: ", "file not found locally: ")+path, true)
		return nil
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Stat(full)
	if err != nil {
		a.setToast(i18n.S("本地找不到文件: ", "file not found locally: ")+path, true)
		return nil
	}
	dir := full
	if !info.IsDir() {
		dir = filepath.Dir(full)
	}
	return a.openInFileManager(dir)
}

// pickProjectDirCmd 调用系统目录选择框。
func (a *App) pickProjectDirCmd() tea.Cmd {
	pick := a.pickDir
	gen := a.projectGen
	return func() tea.Msg {
		path, err := pick()
		return dirPickedMsg{gen: gen, path: path, err: err}
	}
}

// worktreesMsg 是 worktree 列表的加载结果。
type worktreesMsg struct {
	gen      int
	projects []string // 本次加载涉及的项目路径，用于解除按项目的加载状态
	list     map[string][]git.Worktree
}

// worktreeLoadTargets 返回启动时需要加载 worktree 的项目：
// 当前项目，以及启动恢复待定位的 worktree 所属项目（如有），不扫描其他项目。
func (a *App) worktreeLoadTargets() []string {
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	add := func(p string) {
		p = cleanProjectPath(p)
		if p == "" || isRemoteProject(p) || seen[p] || a.projectIndex(p) < 0 {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	cur := cleanProjectPath(a.currentProjectPath)
	if cur == "" {
		cur = cleanProjectPath(a.currentPath)
	}
	add(cur)
	if a.restoreProjectPending {
		if a.restoreWorktreeProject != "" {
			add(a.restoreWorktreeProject)
		} else {
			// 兼容旧工作区：main worktree / 项目根路径可直接匹配到项目；
			// 非主 worktree 需依赖 last_worktree_project。
			add(a.restoreWorktreePath)
			add(a.restoreProjectPath)
		}
	}
	return out
}

// loadWorktreesCmd 异步读取当前项目（及启动恢复目标项目）的 worktree。
func (a *App) loadWorktreesCmd() tea.Cmd {
	return a.loadWorktreesForCmd(a.worktreeLoadTargets()...)
}

// loadWorktreesForCmd 异步读取指定项目的 worktree。
// 按项目粒度去重：其他项目的加载不会阻塞当前切换目标；响应到达时只解除本次项目的加载态。
func (a *App) loadWorktreesForCmd(paths ...string) tea.Cmd {
	if a.loadingWorktrees == nil {
		a.loadingWorktrees = map[string]bool{}
	}
	pending := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, p := range paths {
		p = cleanProjectPath(p)
		if p == "" || isRemoteProject(p) || a.projectIndex(p) < 0 || seen[p] {
			continue
		}
		seen[p] = true
		if a.loadingWorktrees[p] {
			continue
		}
		pending = append(pending, p)
	}
	if len(pending) == 0 {
		return nil
	}
	for _, p := range pending {
		a.loadingWorktrees[p] = true
	}
	a.worktreesLoading = true
	gen := a.worktreesGen
	open := a.openRepo
	targets := append([]string(nil), pending...)
	return func() tea.Msg {
		out := map[string][]git.Worktree{}
		for _, p := range targets {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			svc, err := open(p)
			if err == nil {
				if wts, err := svc.Worktrees(ctx); err == nil {
					valid := make([]git.Worktree, 0, len(wts))
					stale := false
					for _, wt := range wts {
						if worktreeInvalid(wt) {
							stale = true
							continue
						}
						valid = append(valid, wt)
					}
					if stale {
						// 目录已删除但元数据残留：静默清理，避免继续列出失效 worktree
						_, _ = svc.PruneWorktrees(ctx)
					}
					out[p] = valid
				}
			}
			cancel()
		}
		return worktreesMsg{gen: gen, projects: targets, list: out}
	}
}

// projectBranchesMsg 是各项目当前分支的加载结果。
type projectBranchesMsg struct {
	gen      int
	branches map[string]string
}

// loadProjectBranchesCmd 异步读取所有项目的当前分支。
func (a *App) loadProjectBranchesCmd() tea.Cmd {
	if len(a.projects) <= 1 {
		return nil
	}
	a.projectBranchesGen++
	gen := a.projectBranchesGen
	open := a.openRepo
	projects := append([]projectEntry(nil), a.projects...)
	return func() tea.Msg {
		out := map[string]string{}
		for _, p := range projects {
			timeout := 2 * time.Second
			if isRemoteProject(p.Path) {
				timeout = 8 * time.Second // SSH 建链比本地慢
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			svc, err := open(p.Path)
			if err == nil {
				if b := svc.CurrentBranch(ctx); b != "" {
					out[p.Path] = b
				}
			}
			cancel()
		}
		return projectBranchesMsg{gen: gen, branches: out}
	}
}

// openProjectPicker 打开内置目录选择对话框（系统选择框不可用时兜底）。
// 本次会话内曾成功选择过项目目录时默认回到该路径；失效则回退用户主目录；不跨启动持久化。
func (a *App) openProjectPicker() {
	dir := a.projectPickerLastDir
	if dir != "" {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			a.projectPickerLastDir = ""
			dir = ""
		}
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			home = "."
		}
		dir = home
	}
	a.modal = &modal{kind: modalDirPicker, title: i18n.S("选择项目目录", "choose project directory"), hover: -1}
	a.loadProjectDir(dir)
}

// loadProjectDir 读取目录下的子目录。
func (a *App) loadProjectDir(dir string) {
	m := a.modal
	if m == nil || m.kind != modalDirPicker {
		return
	}
	dir = cleanProjectPath(dir)
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	m.dir = dir
	m.dirs = nil
	m.err = ""
	m.sel = 0
	m.hover = -1
	m.listOff = 0
	if err != nil {
		m.err = firstLine(err.Error())
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		m.dirs = append(m.dirs, e.Name())
	}
	sort.Strings(m.dirs)
}
