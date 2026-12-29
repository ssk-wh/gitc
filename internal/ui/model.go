package ui

import (
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
)

// Pane 是当前焦点。
type Pane int

const (
	PaneBranches Pane = iota // 左上：分支/引用
	PaneChanges              // 左下：工作区改动
	PaneCommits              // 右上：提交图
	PaneFiles                // 右下抽屉：所选提交的文件
	PaneContent              // 右下抽屉：diff/内容
	PaneLog                  // 右下角：命令历史
	PaneInfo                 // 左下角：提交信息
	PaneProjects             // 左上角：项目切换
)

// overlayKind 是全屏覆盖层。
type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayDetail
	overlayHelp
	overlayLog
)

// modalKind 是模态框类型。
type modalKind int

const (
	modalNone modalKind = iota
	modalConfirm
	modalInput
	modalText
	modalWorktree
	modalTag
	modalChoice
	modalDirPicker
	modalCommand
	modalRemoteDir
)

// choice 是选择菜单项。
type choice struct {
	label  string
	desc   string
	action func(*App) tea.Cmd
	// submenu 表示执行后还有下一级（确认框、输入框或子菜单），渲染时追加“…”。
	submenu bool
}

// modal 是当前模态框。
type modal struct {
	kind    modalKind
	title   string
	body    string
	command string
	danger  bool
	// undoable 表示该确认操作执行后可用 U 撤销；danger 时提示语随之改为“可用 U 撤销”。
	undoable bool

	input     textinput.Model
	input2    textinput.Model
	text      textarea.Model
	onChange  func(*App, string) tea.Cmd
	onSubmit  func(*App, string) tea.Cmd
	onSubmit2 func(*App, string, string) tea.Cmd
	onCancel  func(*App) tea.Cmd
	onConfirm func(*App) tea.Cmd

	choices []choice
	sel     int
	hover   int // 选择菜单/命令面板鼠标悬停行（-1 表示无），不改变选中

	// 目录选择框状态
	dir     string
	dirs    []string
	listOff int
	err     string

	// 远程目录浏览状态
	host       string
	password   string
	remoteGen  int
	remoteLoad bool
	isWindows  bool     // Windows 远端：顶部预留盘符标签行
	drives     []string // Windows 盘符标签（C: D: ...）
	hoverDrive int      // 悬停的盘符下标（-1 表示无）
}

// sideKind 是侧栏条目类型。
type sideKind int

const (
	sideBranch sideKind = iota
	sideRemote
	sideTag
	sideStash
	sideFile
	sideProject
)

// sideItem 是侧栏中的一个可选条目。
type sideItem struct {
	kind      sideKind
	label     string
	key       string
	section   string
	ref       git.Ref
	stash     git.Stash
	file      git.FileChange
	untracked bool
	staged    bool
	project   projectEntry
}

// textPoint 是详情文本选区中的位置（文档行号 + 显示列，列指向字符所在单元格）。
type textPoint struct {
	line int
	col  int
}

// textSelection 是详情页文本选区状态（鼠标拖动或键盘选择模式）。
type textSelection struct {
	active   bool
	dragging bool
	moved    bool
	keyboard bool
	anchor   textPoint
	cursor   textPoint
}

// hasSelection 判断是否存在可复制/高亮的选区。
func (s textSelection) hasSelection() bool {
	return s.active && (s.keyboard || s.moved)
}

// detailModel 是全屏详情视图。
type detailModel struct {
	title   string
	sha     string
	kind    string // commit / file / stash
	loading bool
	lines   []string
	offset  int
	err     string
	sel     textSelection
	entry   fileEntry
	working bool
	retry   string
}

// fileEntry 是文件区的一行（提交文件或工作区文件）。
type fileEntry struct {
	path      string
	origPath  string
	status    string
	staged    bool
	untracked bool
	unmerged  bool
}

// commandEntry 是已执行命令记录。
type commandEntry struct {
	at     time.Time
	line   string
	opID   int
	status int // 0 未知，1 成功，2 失败
}

// fileNode 是文件树节点（目录或文件）。
type fileNode struct {
	name     string
	path     string
	dir      bool
	children []*fileNode
	entries  []fileEntry
}

// fileRow 是树形视图中的一行。
type fileRow struct {
	node  *fileNode
	depth int
}

// projectEntry 是一个可切换的项目仓库。
type projectEntry struct {
	Name string
	Path string
}

// projectCache 是切换项目时保留的快照，用于先渲染缓存再后台刷新。
type projectCache struct {
	commits      []git.Commit
	refs         []git.Ref
	status       git.Status
	state        git.RepoState
	stashes      []git.Stash
	builder      *graph.Builder
	layout       *graph.Layout
	commitColor  map[string]int
	branchColor  map[string]int
	graphSel     int
	graphOff     int
	sideItems    []sideItem
	sideSel      int
	sideOff      int
	sideSelKey   string
	branchFilter string
	filterScope  string
	filterLabel  string
	truncated    bool
	logComplete  bool
	// 文件列与内容区快照：切回项目时直接恢复，避免文件区/内容区重新异步加载闪烁。
	hasFiles       bool
	files          []fileEntry
	filesOwner     string
	fileSel        int
	fileOff        int
	fileExpanded   map[string]bool
	content        detailModel
	contentRawDiff string
	contentHunks   []hunkRange
	hunkIdx        int
	commitBody     string
	commitAuthor   string
	// 每个项目自己的命令历史（切换项目时保留，切回来恢复）。
	commands  []commandEntry
	logs      []string
	cmdOffset int
}

// projectRow 是项目区树形视图中的一行。
type projectRow struct {
	project  projectEntry
	worktree *git.Worktree // nil 表示项目节点
}

// projectRows 返回项目区的扁平树行（存在多个 worktree 且未折叠时展开子行）。
func (a *App) projectRows() []projectRow {
	var rows []projectRow
	for _, p := range a.projects {
		rows = append(rows, projectRow{project: p})
		wts := a.worktrees[p.Path]
		if len(wts) <= 1 || a.projectCollapsed[p.Path] {
			continue
		}
		for i := range wts {
			wt := wts[i]
			rows = append(rows, projectRow{project: p, worktree: &wt})
		}
	}
	return rows
}
