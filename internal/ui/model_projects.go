package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/platform"
	"github.com/ssk-wh/gitc/internal/stats"
)

// isRemoteProject 判断项目标识是否为远程 SSH 规范。
func isRemoteProject(p string) bool { return git.IsRemoteSpec(p) }

// SetProjects 设置项目列表；当前仓库始终包含在列表中。
func (a *App) SetProjects(paths []string, current string) {
	cur := cleanProjectPath(current)
	seen := map[string]bool{}
	var out []projectEntry
	for _, p := range paths {
		p = cleanProjectPath(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, projectEntry{Name: projectName(p), Path: p})
	}
	if cur != "" && !seen[cur] {
		out = append(out, projectEntry{Name: projectName(cur), Path: cur})
		seen[cur] = true
	}
	oldCur := a.currentPath
	listChanged := len(out) != len(a.projects)
	if !listChanged {
		for i := range out {
			if out[i].Path != a.projects[i].Path {
				listChanged = true
				break
			}
		}
	}
	if listChanged {
		// 只有项目列表真正变化才作废后台分支/worktree 加载结果。
		a.worktreesGen++
		a.projectBranchesGen++
	}
	a.projects = out
	a.currentPath = cur
	a.projectSel = a.currentProjectRowIndex()
	if a.projectSel < 0 {
		a.projectSel = 0
	}
	if listChanged || oldCur != cur {
		a.rebuildSidebar()
	}
}

// projectRowKey 返回项目区行的稳定标识：项目节点 "p:<path>"，worktree 行 "w:<path>"。
func projectRowKey(r projectRow) string {
	if r.worktree != nil {
		return "w:" + cleanProjectPath(r.worktree.Path)
	}
	return "p:" + cleanProjectPath(r.project.Path)
}

// selectedProjectRowKey 返回当前选中项目区行的稳定标识。
func (a *App) selectedProjectRowKey() string {
	rows := a.projectRows()
	if a.projectSel < 0 || a.projectSel >= len(rows) {
		return ""
	}
	return projectRowKey(rows[a.projectSel])
}

// findProjectRow 返回满足条件的项目区行下标；找不到返回 -1。
func (a *App) findProjectRow(match func(projectRow) bool) int {
	for i, r := range a.projectRows() {
		if match(r) {
			return i
		}
	}
	return -1
}

// findProjectRowByKey 按稳定标识查找项目区行；找不到返回 -1。
func (a *App) findProjectRowByKey(key string) int {
	if key == "" {
		return -1
	}
	return a.findProjectRow(func(r projectRow) bool { return projectRowKey(r) == key })
}

// currentProjectRowIndex 返回当前仓库上下文对应的项目区行下标；找不到返回 -1。
func (a *App) currentProjectRowIndex() int {
	return a.findProjectRow(func(r projectRow) bool {
		if r.worktree != nil {
			return a.currentPath != "" && cleanProjectPath(r.worktree.Path) == a.currentPath
		}
		return r.project.Path == a.currentProjectPath && a.currentPath == r.project.Path
	})
}

// projectIndex 返回路径对应的项目下标。
func (a *App) projectIndex(path string) int {
	for i, p := range a.projects {
		if p.Path == path {
			return i
		}
	}
	return -1
}

// ProjectPaths 返回项目路径列表（用于持久化）。
func (a *App) ProjectPaths() []string {
	out := make([]string, 0, len(a.projects))
	for _, p := range a.projects {
		out = append(out, p.Path)
	}
	return out
}

// New 创建应用。
func New(svc git.Service) *App {
	a := &App{
		svc:              svc,
		builder:          graph.NewBuilder(),
		msgs:             make(chan tea.Msg, 256),
		opStatus:         map[int]int{},
		pane:             PaneCommits,
		collapsed:        map[string]bool{},
		themeName:        "default",
		expanded:         map[string]bool{},
		commitColor:      map[string]int{},
		branchColor:      map[string]int{},
		commitAnchor:     -1,
		hoverRow:         -1,
		hoverProject:     -1,
		hoverSide:        -1,
		hoverFile:        -1,
		hoverChange:      -1,
		projectBranch:    map[string]string{},
		projectCache:     map[string]*projectCache{},
		repoCache:        map[string]git.Service{},
		worktrees:        map[string][]git.Worktree{},
		loadingWorktrees: map[string]bool{},
		projectCollapsed: map[string]bool{},
		remotePass:       map[string]string{},
		remoteShells:     map[string]git.RemoteShell{},
		sessions:         map[string]*git.RemoteSession{},
		bgTasks:          map[string]string{},
		pickDir:          platform.PickDirectory,
		openDir:          platform.OpenDirectory,
		changesExpanded:  map[string]bool{},
	}
	// openRepo 需要读取 a.remotePass，放到结构体创建之后赋值。
	a.openRepo = func(path string) (git.Service, error) {
		if !git.IsRemoteSpec(path) {
			return a.openLocalRepo(path)
		}
		r, err := git.OpenRemote(path)
		if err != nil {
			return nil, err
		}
		if host, _, ok := git.ParseRemoteSpec(path); ok {
			if pw := a.remotePassword(host); pw != "" {
				r.SetRemoteAuth(git.RemoteAuth{Password: pw})
			}
			if sh, ok := a.remoteShellKnown(host); ok {
				r.SetRemoteShell(sh)
			}
			if sess := a.sessionFor(host); sess != nil {
				r.SetRemoteSession(sess)
			}
		}
		return r, nil
	}
	a.layout = a.builder.Layout()
	if cur := serviceRoot(svc); cur != "" {
		a.projects = []projectEntry{{Name: projectName(cur), Path: cur}}
		a.currentPath = cur
		a.currentProjectPath = cur
	}
	a.toast = i18n.S("按 ? 查看帮助 · Ctrl+P 命令面板", "press ? for help · Ctrl+P command palette")
	a.toastTTL = 3 * time.Second
	a.loadUndo()
	return a
}

// Msgs 返回用于接收异步进度消息的通道。
func (a *App) Msgs() <-chan tea.Msg { return a.msgs }

// Init 启动首屏加载。
func (a *App) Init() tea.Cmd {
	stats.Record("start", 0, true)
	cmds := []tea.Cmd{a.refreshCmd(true), a.reloadLogCmd(), a.checkUpdateCmd(), a.loadProjectBranchesCmd(), a.loadWorktreesCmd(), autoRefreshTickCmd()}
	if !a.tipDone {
		cmds = append(cmds, tipShowCmd(a.tipGen, randomTipDelay(tipInitialMin, tipInitialMax)))
	}
	if a.toast != "" {
		cmds = append(cmds, toastExpireCmd(a.toastGen, a.toastTTL))
	}
	// 启动时加载历史已在进行，确保旋转图标动起来。
	if (a.busy || a.loadingLog || a.searching || len(a.bgTasks) > 0) && !a.ticking {
		a.ticking = true
		cmds = append(cmds, spinnerTickCmd())
	}
	return tea.Batch(cmds...)
}

// openLocalRepo 打开本地仓库并按路径缓存服务；重复切换项目时避免每次同步执行
// git version / rev-parse 造成卡顿。
func (a *App) openLocalRepo(path string) (git.Service, error) {
	key := cleanProjectPath(path)
	if key == "" {
		key = path
	}
	a.repoMu.Lock()
	if a.repoCache != nil {
		if svc, ok := a.repoCache[key]; ok {
			a.repoMu.Unlock()
			return svc, nil
		}
	}
	a.repoMu.Unlock()
	svc, err := git.Open(path)
	if err != nil {
		return nil, err
	}
	a.repoMu.Lock()
	if a.repoCache == nil {
		a.repoCache = map[string]git.Service{}
	}
	if existing, ok := a.repoCache[key]; ok {
		a.repoMu.Unlock()
		return existing, nil
	}
	a.repoCache[key] = svc
	a.repoMu.Unlock()
	return svc, nil
}
