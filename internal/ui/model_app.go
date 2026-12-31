package ui

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/config"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
)

// App 是根模型。
type App struct {
	svc    git.Service
	width  int
	height int

	commits []git.Commit
	builder *graph.Builder
	layout  *graph.Layout

	refs       []git.Ref
	stashes    []git.Stash
	status     git.Status
	state      git.RepoState
	refreshErr string // 上次自动刷新失败的信息，用于避免每 3 秒重复提示

	pane     Pane
	graphSel int
	graphOff int
	hoverRow int // 提交列表鼠标悬停行；-1 表示无
	// 各列表悬停位置只做视觉高亮，不改变选中项，避免鼠标划过覆盖选中/上次选择。
	hoverProject int // 项目区悬停行下标；-1 表示无
	hoverSide    int // 分支区悬停条目下标；-1 表示无
	hoverFile    int // 文件列悬停行下标；-1 表示无
	hoverChange  int // 改动区悬停行下标；-1 表示无

	sideSel    int
	sideOff    int
	sideItems  []sideItem
	sideSelKey string

	// 文件区与内容区
	files          []fileEntry
	fileTree       []*fileNode
	fileRows       []fileRow
	expanded       map[string]bool
	fileSel        int
	fileOff        int
	filesOwner     string // "work" 或 "c:<sha>"
	commitBody     string
	commitAuthor   string
	commitColor    map[string]int
	branchColor    map[string]int
	content        detailModel
	contentRawDiff string      // 内容区原始 diff（保留 tab，用于 hunk 暂存）
	contentHunks   []hunkRange // 内容区 diff 的 hunk 边界
	hunkIdx        int         // 当前选中的 hunk

	filesGen   int
	contentGen int

	filter        string
	searchQuery   string
	searchResults []git.Commit
	searching     bool
	searchActive  bool
	searchInput   textinput.Model

	// 过滤/搜索结果的缓存
	viewCache  []git.Commit
	graphCache *graph.Layout

	overlay   overlayKind
	detail    detailModel
	logs      []string
	commands  []commandEntry
	cmdOffset int
	hoverDiv  int
	hoverX    int
	hoverY    int

	modalAnchorX int
	modalAnchorY int

	modalChoiceStart int
	modal            *modal
	modalPress       *modal
	modalHover       int // 确认弹窗按钮 hover：0 无，1 确认，2 取消

	busy       bool
	opID       int
	activeOp   atomic.Int64
	opStatus   map[int]int
	opProgress []string
	tipIndex   int
	tipDone    bool
	tipGen     int
	taskName   string
	spinner    int
	ticking    bool
	loadingLog bool
	logFailed  bool
	truncated  bool

	refreshGen int
	logGen     int
	searchGen  int
	detailGen  int
	projectGen int
	// projectPickerLastDir 是本次会话最近一次成功选择添加项目的目录，仅用于再次打开目录选择器的默认起始位置，不持久化。
	projectPickerLastDir string
	detailKey            string
	stream               *logStream

	toast           string
	toastErr        bool
	toastTip        bool
	toastGen        int
	toastTTL        time.Duration
	toastPersistent bool
	undoStack       []undoEntry
	undoSuppress    bool
	selHash         string
	quit            bool

	msgs     chan tea.Msg
	opCancel context.CancelFunc

	lastClick    time.Time
	lastClickKey string
	rightPressed bool

	leftW              int // 左栏宽度（0 表示默认）
	leftTopH           int // 左侧分支区高度（0 表示默认比例）
	leftMidH           int // 左侧改动区高度（0 表示默认比例）
	infoOff            int
	cmdH               int // 命令历史高度（0 表示默认）
	changes            []fileEntry
	changesTree        []*fileNode
	changesRows        []fileRow
	changesExpanded    map[string]bool
	changeSel          int
	changeOff          int
	commitAnchor       int // Ctrl 多选锚点（-1 表示未多选）
	latestVersion      string
	updateAvailable    bool
	updateBadgeX       int
	updateBadgeW       int
	updateHintOn       bool
	projects           []projectEntry
	projectSel         int
	projectOff         int
	projectBranch      map[string]string
	projectCache       map[string]*projectCache
	worktreesGen       int
	worktreesLoading   bool
	loadingWorktrees   map[string]bool // 项目路径 -> 该项目的 worktree 正在加载
	projectBranchesGen int
	autoTicks          int
	verifyAfterRestore bool
	worktrees          map[string][]git.Worktree
	projectCollapsed   map[string]bool
	currentProjectPath string
	logPreserve        bool
	currentPath        string
	projectH           int
	openRepo           func(string) (git.Service, error)
	repoMu             sync.Mutex                    // 保护 repoCache（异步命令会并发打开仓库）
	repoCache          map[string]git.Service        // 本地仓库服务缓存：切回已打开项目时免重复 git.Open
	remotePass         map[string]string             // 主机 -> SSH 密码（仅内存）
	remoteShells       map[string]git.RemoteShell    // 主机 -> 已探测的远端 shell
	remoteMu           sync.RWMutex                  // 保护 remotePass/remoteShells（异步命令会并发读取）
	sessMu             sync.Mutex                    // 保护 sessions
	sessions           map[string]*git.RemoteSession // 主机 -> 常驻 PowerShell 会话（目录浏览加速）
	remoteGen          int                           // 远程目录浏览的请求代际
	bgTasks            map[string]string             // 进行中的后台任务（key -> 展示命令）
	bgHover            bool                          // 鼠标是否停在底部“执行中”指示上
	bgX0, bgX1         int                           // 底部“执行中”指示的列范围
	pickDir            func() (string, error)
	openDir            func(string) error // 用系统文件管理器打开目录
	drawerLeftW        int                // 抽屉文件列宽度（0 表示默认比例）
	rightTopH          int                // 提交区高度（0 表示默认比例）
	dragMode           int                // 0 无 / 1 左分隔线 / 2 横向分隔线 / 3 抽屉纵向分隔线
	collapsed          map[string]bool

	// 启动时从 .gitc-workspace 恢复项目区选中行的待定状态（worktree 列表异步加载）。
	restoreProjectPending  bool
	restoreProjectPath     string
	restoreWorktreePath    string
	restoreWorktreeProject string // 待恢复 worktree 所属项目根目录（可选）
	// 启动恢复分支选中项后，首次重建侧栏时将选中项滚入可视区。
	restoreBranchPending bool
	// 显式提交的持久化选中项；鼠标悬停只移动实时选中，不污染这两项。
	savedProjectKey string
	savedBranchKey  string
	// startupFallback 表示本次启动是当前目录非仓库时回退打开上次项目；
	// 此时若上次选中了其他 worktree，启动后切换到该 worktree 作为当前仓库。
	startupFallback bool

	// 移除 worktree 操作完成后，如当前正打开被移除的 worktree 则需要切回项目主路径。
	pendingRemoveWorktreePath    string
	pendingRemoveWorktreeProject string

	branchFilter      string
	branchFilterScope string // "local"/"remote" 表示按本地/远端分组筛选
	branchFilterLabel string

	cfg         config.File
	persist     bool
	themeName   string
	themeColors map[string]string
	themeBad    []string
}

// cleanProjectPath 返回规范化的绝对路径；远程 SSH 规范原样返回。
func cleanProjectPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if git.IsRemoteSpec(p) {
		return p
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	return filepath.Clean(abs)
}

// bgStart 记录一个后台任务；返回的 cmd 用于启动底部旋转指示。
func (a *App) bgStart(key, label string) tea.Cmd {
	if a.bgTasks == nil {
		a.bgTasks = map[string]string{}
	}
	a.bgTasks[key] = label
	if !a.ticking {
		a.ticking = true
		return spinnerTickCmd()
	}
	return nil
}

// bgDone 结束一个后台任务。
func (a *App) bgDone(key string) {
	delete(a.bgTasks, key)
}
