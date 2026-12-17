package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ssk-wh/gitc/internal/clipboard"
	"github.com/ssk-wh/gitc/internal/config"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/sanitize"
	"github.com/ssk-wh/gitc/internal/update"
	"github.com/ssk-wh/gitc/internal/workspace"
)

const (
	maxCommits      = 100000
	maxSearchResult = 3000
	opTimeout       = 5 * time.Minute
	readTimeout     = 30 * time.Second
)

// refreshMsg 携带一次完整的状态刷新结果。
type refreshMsg struct {
	gen     int
	quick   bool
	auto    bool
	status  git.Status
	refs    []git.Ref
	state   git.RepoState
	stashes []git.Stash
	err     error

	statusErr  error
	refsErr    error
	stateErr   error
	stashesErr error
}

// logBatchMsg 是一批提交（流式加载）。
type logBatchMsg struct {
	gen     int
	commits []git.Commit
	done    bool
	err     error
}

// opDoneMsg 是一次变更操作的结果。
type opDoneMsg struct {
	id   int
	name string
	out  string
	err  error
}

// compareMsg 是分支对比结果。
type compareMsg struct {
	gen     int
	key     string
	title   string
	summary git.CompareSummary
	err     error
}

// compareBranchCmd 在详情浮层展示所选分支相对当前分支的独有提交与差异统计。
// 这是只读操作，不占用 busy 状态。
func (a *App) compareBranchCmd(ref git.Ref) tea.Cmd {
	base := a.status.Branch
	if ref.Kind == git.RefLocal && ref.Name == base {
		a.setToast(i18n.S("已在当前分支，无需对比", "already on this branch"), false)
		return nil
	}
	baseName := base
	if base == "" {
		base = "HEAD"
	} else {
		base = "refs/heads/" + base
	}
	target := refIdentity(ref)
	title := fmt.Sprintf(i18n.S("对比 %s..%s", "compare %s..%s"), baseName, ref.Name)
	key := "compare:" + base + ".." + target
	gen := a.beginDetail(key)
	a.overlay = overlayDetail
	a.detail = detailModel{loading: true, kind: "compare", title: title}
	svc := a.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		sum, err := svc.CompareBranches(ctx, base, target, 0)
		return compareMsg{gen: gen, key: key, title: title, summary: sum, err: err}
	}
}

// detailMsg 是详情加载结果。
type detailMsg struct {
	gen    int
	key    string
	sha    string
	kind   string
	title  string
	detail git.CommitDetail
	diff   string
	err    error
}

// searchDoneMsg 是全历史搜索结果。
type searchDoneMsg struct {
	gen       int
	query     string
	commits   []git.Commit
	err       error
	truncated bool
}

type spinnerTickMsg struct{}

// logStream 是流式日志读取器。
type logStream struct {
	ch     chan git.Commit
	err    error
	cancel context.CancelFunc
}

func newLogStream(svc git.Service, max int, ref, scope string) *logStream {
	ctx, cancel := context.WithCancel(context.Background())
	s := &logStream{ch: make(chan git.Commit, 512), cancel: cancel}
	go func() {
		defer close(s.ch)
		consume := func(c git.Commit) bool {
			select {
			case s.ch <- c:
				return true
			case <-ctx.Done():
				return false
			}
		}
		switch {
		case scope != "":
			s.err = svc.StreamLogScope(ctx, scope, max, consume)
		case ref != "":
			s.err = svc.StreamLogRef(ctx, ref, max, consume)
		default:
			s.err = svc.StreamLog(ctx, max, consume)
		}
	}()
	return s
}

// promptGitCommand 打开任意 git 命令输入框（: 或 COMMITS 标题菜单）。
func (a *App) promptGitCommand() {
	a.prompt(i18n.S("git 命令（如 git pull）", "git command (e.g. git pull)"), "", "", func(a *App, v string) tea.Cmd {
		args := git.SplitArgs(v)
		if len(args) == 0 {
			return nil
		}
		return a.runOp("git "+v, func(ctx context.Context) (string, error) {
			return a.svc.RunGitArgs(ctx, args)
		})
	})
	if a.modal != nil && a.modal.kind == modalInput {
		a.modal.input.Prompt = "git "
		a.modal.input.PromptStyle = styleAccent
		a.modal.input.Placeholder = "pull"
	}
}

// openBranchFilterMenu 打开分支筛选下拉（COMMITS 标题/键 v）。
func (a *App) openBranchFilterMenu() {
	tip := map[string]time.Time{}
	for _, c := range a.commits {
		tip[c.Hash] = c.When
	}
	refs := make([]git.Ref, 0, len(a.refs))
	for _, r := range a.refs {
		if r.Kind == git.RefTag {
			continue
		}
		refs = append(refs, r)
	}
	sort.SliceStable(refs, func(i, j int) bool {
		ti, tj := tip[refs[i].Target], tip[refs[j].Target]
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return refs[i].Name < refs[j].Name
	})
	choices := []choice{
		{label: i18n.S("搜索提交…（/）", "search commits… (/)"), desc: i18n.S("按 hash 或提交信息过滤", "filter by hash or message"), action: func(a *App) tea.Cmd {
			a.openSearchInline()
			return nil
		}},
		{label: i18n.S("运行 git 命令…（:）", "run git command… (:)"), desc: i18n.S("透传任意 git 参数", "pass through any git arguments"), action: func(a *App) tea.Cmd {
			a.promptGitCommand()
			return nil
		}},
		{label: i18n.S("全部引用（all）", "all refs"), desc: i18n.S("显示所有分支/远端的提交", "commits from every ref"), action: func(a *App) tea.Cmd {
			return a.setBranchFilter("", "", i18n.S("全部引用", "all"))
		}},
		{label: i18n.S("仅本地分支（local）", "local branches only"), desc: i18n.S("显示 refs/heads 可达的提交", "commits reachable from refs/heads"), action: func(a *App) tea.Cmd {
			return a.setBranchFilter("", "local", i18n.S("本地分支", "local"))
		}},
		{label: i18n.S("仅远端分支（remote）", "remote branches only"), desc: i18n.S("显示 refs/remotes 可达的提交", "commits reachable from refs/remotes"), action: func(a *App) tea.Cmd {
			return a.setBranchFilter("", "remote", i18n.S("远端分支", "remote"))
		}},
	}
	for _, ref := range refs {
		r := ref
		prefix := ""
		if r.Kind == git.RefRemote {
			prefix = i18n.S("远端 ", "remote ")
		}
		label := prefix + r.Name
		if r.Head {
			label += i18n.S("（当前）", " (current)")
		}
		choices = append(choices, choice{label: label, desc: r.Name, action: func(a *App) tea.Cmd {
			return a.setBranchFilter(refIdentity(r), "", r.Name)
		}})
	}
	a.choose(i18n.S("显示某个分支的提交", "show commits of a branch"), choices)
}

// setBranchFilter 设置分支筛选并重新加载提交。
// scope 为 "local"/"remote" 时按分组筛选；rev 非空时筛选单个分支。
func (a *App) setBranchFilter(rev, scope, label string) tea.Cmd {
	a.branchFilter = rev
	a.branchFilterScope = scope
	a.branchFilterLabel = label
	a.selHash = ""
	a.graphSel, a.graphOff = 0, 0
	a.setToast(fmt.Sprintf(i18n.S("提交视图：%s", "commits: %s"), label), false)
	return a.reloadLogCmd()
}

// readBatchCmd 读取首批提交（200 条，尽快出首帧）。
func readBatchCmd(s *logStream, gen int) tea.Cmd { return readBatchN(s, gen, 200) }

// readBatchN 读取下一批提交。
func readBatchN(s *logStream, gen, size int) tea.Cmd {
	return func() tea.Msg {
		if s == nil {
			return logBatchMsg{gen: gen, done: true}
		}
		batch := make([]git.Commit, 0, size)
		for len(batch) < size {
			c, ok := <-s.ch
			if !ok {
				return logBatchMsg{gen: gen, commits: batch, done: true, err: s.err}
			}
			batch = append(batch, c)
		}
		return logBatchMsg{gen: gen, commits: batch}
	}
}

// refreshCmd 刷新状态（quick=true 时暂不扫描未跟踪文件）。
func (a *App) refreshCmd(quick bool) tea.Cmd {
	return a.refreshCmdWith(quick, false)
}

// autoRefreshCmd 是定时轮询触发的刷新。
func (a *App) autoRefreshCmd() tea.Cmd {
	// 定时检查需要包含未跟踪文件，才能发现外部新增文件；无变化时不会重绘。
	return a.refreshCmdWith(false, true)
}

// autoRefreshTickMsg 触发一次外部变更检查。
type autoRefreshTickMsg struct{}

func autoRefreshTickCmd() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return autoRefreshTickMsg{} })
}

func (a *App) refreshCmdWith(quick, auto bool) tea.Cmd {
	a.refreshGen++
	gen := a.refreshGen
	svc := a.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		m := refreshMsg{gen: gen, quick: quick, auto: auto}
		// 并行读取状态与引用；State 走文件系统检测，Stashes 仅在完整刷新时读取。
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			m.status, m.statusErr = svc.Status(ctx, !quick)
		}()
		go func() {
			defer wg.Done()
			m.refs, m.refsErr = svc.Refs(ctx)
		}()
		if !quick {
			wg.Add(1)
			go func() {
				defer wg.Done()
				m.stashes, m.stashesErr = svc.Stashes(ctx)
			}()
		}
		wg.Wait()
		m.state, m.stateErr = svc.State(ctx)
		m.err = m.statusErr
		if m.err == nil {
			m.err = m.refsErr
		}
		if m.err == nil {
			m.err = m.stateErr
		}
		if m.err == nil {
			m.err = m.stashesErr
		}
		return m
	}
}

// reloadLogCmd 重新流式加载提交历史。
// reloadLogCmdPreserve 后台重载但保留当前画面，收到首批数据后再替换。
func (a *App) reloadLogCmdPreserve() tea.Cmd {
	a.clearCommitSelection()
	a.logGen++
	a.logPreserve = true
	gen := a.logGen
	a.rememberSelection()
	if a.stream != nil {
		a.stream.cancel()
	}
	a.stream = newLogStream(a.svc, maxCommits, a.branchFilter, a.branchFilterScope)
	a.loadingLog = true
	a.logFailed = false
	a.truncated = false
	return readBatchCmd(a.stream, gen)
}

func (a *App) reloadLogCmd() tea.Cmd {
	a.clearCommitSelection()
	a.logPreserve = false
	a.logGen++
	gen := a.logGen
	a.rememberSelection()
	if a.stream != nil {
		a.stream.cancel()
	}
	a.stream = newLogStream(a.svc, maxCommits, a.branchFilter, a.branchFilterScope)
	a.commits = nil
	a.commitColor = map[string]int{}
	a.builder = graph.NewBuilder()
	a.layout = a.builder.Layout()
	a.loadingLog = true
	a.logFailed = false
	a.truncated = false
	a.invalidateView()
	return readBatchCmd(a.stream, gen)
}

// runOp 执行一次变更操作；结束后刷新状态与日志。
func (a *App) runOp(name string, fn func(ctx context.Context) (string, error)) tea.Cmd {
	if a.busy {
		return a.busyToast()
	}
	if !a.undoSuppress && isUndoableOp(name) && a.status.OID != "" {
		a.undoStack = append(a.undoStack, undoEntry{Head: a.status.OID, Branch: a.status.Branch, Name: name, At: time.Now()})
		a.saveUndo()
		if len(a.undoStack) > 20 {
			a.undoStack = a.undoStack[len(a.undoStack)-20:]
		}
	}
	a.busy = true
	a.opID++
	id := a.opID
	a.activeOp.Store(int64(id))
	a.opProgress = nil
	a.taskName = name
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	a.opCancel = cancel
	return tea.Batch(func() tea.Msg {
		if err := ctx.Err(); err != nil {
			cancel()
			return opDoneMsg{id: id, name: name, err: err}
		}
		out, err := fn(ctx)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		cancel()
		return opDoneMsg{id: id, name: name, out: out, err: err}
	}, spinnerTickCmd())
}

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

// copyText 复制文本到系统剪贴板。
func copyText(text string) tea.Cmd {
	label := copyLabel(text)
	return func() tea.Msg {
		return copyMsg{label: label, err: clipboard.Copy(text)}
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
		return nil, "", "", "", fmt.Errorf("%s", i18n.S("请先用 Ctrl 选择至少两个连续提交", "select at least two consecutive commits first"))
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
	a.projectCache[a.currentPath] = &projectCache{
		commits:      append([]git.Commit(nil), commits...),
		refs:         append([]git.Ref(nil), a.refs...),
		status:       a.status,
		state:        a.state,
		stashes:      append([]git.Stash(nil), a.stashes...),
		layout:       a.layout,
		commitColor:  copyMap(a.commitColor),
		branchColor:  copyMap(a.branchColor),
		graphSel:     a.graphSel,
		graphOff:     a.graphOff,
		sideSelKey:   a.sideSelKey,
		branchFilter: a.branchFilter,
		filterScope:  a.branchFilterScope,
		filterLabel:  a.branchFilterLabel,
		truncated:    a.truncated,
		logComplete:  !a.loadingLog && !a.logFailed && !a.truncated && len(a.commits) <= maxCachedCommits,
		commands:     append([]commandEntry(nil), a.commands...),
		logs:         append([]string(nil), a.logs...),
		cmdOffset:    a.cmdOffset,
	}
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
	a.commitColor = c.commitColor
	a.branchColor = c.branchColor
	a.branchFilter, a.branchFilterScope, a.branchFilterLabel = c.branchFilter, c.filterScope, c.filterLabel
	a.graphSel, a.graphOff = c.graphSel, c.graphOff
	a.logFailed = !c.logComplete
	a.truncated = c.truncated
	a.builder = graph.NewBuilder()
	for _, commit := range a.commits {
		a.builder.Add(graph.Commit{Hash: commit.Hash, Parents: commit.Parents})
	}
	a.builder.SetColorOf(a.commitColor)
	if c.layout != nil {
		a.layout = c.layout
	} else {
		a.layout = a.builder.Layout()
	}
	a.sideSelKey = c.sideSelKey
	a.rebuildSidebar()
	a.clampSelection()
	a.rebuildChanges()
	a.invalidateView()
	var cmd tea.Cmd
	if a.onDirtyRow() {
		cmd = a.loadWorkingFiles()
	} else {
		cmd = a.loadFilesForSelection()
	}
	return cmd, true, !c.logComplete
}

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
	base := a.loadWorktreesCmd()
	if restored {
		a.verifyAfterRestore = true
		cmds := []tea.Cmd{a.refreshCmd(true), fileCmd, base}
		if reloadLog {
			cmds = append(cmds, a.reloadLogCmdPreserve())
		}
		return tea.Batch(cmds...)
	}
	return tea.Batch(a.refreshCmd(true), a.reloadLogCmd(), base)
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
	return tea.Batch(a.loadProjectBranchesCmd(), a.loadWorktreesCmd())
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
	if restored {
		// 先用缓存渲染，由随后的一次刷新校验是否有外部变化。
		a.verifyAfterRestore = true
		cmds := []tea.Cmd{a.refreshCmd(true), fileCmd, a.loadProjectBranchesCmd(), a.loadWorktreesCmd()}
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
	cmds := []tea.Cmd{a.refreshCmd(true), a.reloadLogCmd(), a.loadProjectBranchesCmd(), a.loadWorktreesCmd()}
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

// worktreesMsg 是各项目 worktree 列表的加载结果。
type worktreesMsg struct {
	gen  int
	list map[string][]git.Worktree
}

// loadWorktreesCmd 异步读取所有项目的 worktree。
func (a *App) loadWorktreesCmd() tea.Cmd {
	if a.worktreesLoading {
		return nil
	}
	a.worktreesLoading = true
	a.worktreesGen++
	gen := a.worktreesGen
	open := a.openRepo
	projects := append([]projectEntry(nil), a.projects...)
	return func() tea.Msg {
		out := map[string][]git.Worktree{}
		for _, p := range projects {
			if isRemoteProject(p.Path) {
				continue // 远程项目的 worktree 路径在远端，界面按本地路径处理会出错
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			svc, err := open(p.Path)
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
					out[p.Path] = valid
				}
			}
			cancel()
		}
		return worktreesMsg{gen: gen, list: out}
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
func (a *App) openProjectPicker() {
	dir, err := os.UserHomeDir()
	if err != nil || dir == "" {
		dir = "."
	}
	a.modal = &modal{kind: modalDirPicker, title: i18n.S("选择项目目录", "choose project directory")}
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
	a.modal = &modal{kind: modalChoice, title: title, choices: choices}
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
			i18n.S("未跟踪目录：空格暂存整个目录，d 丢弃", "untracked directory: space to stage, d to discard"),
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

func (a *App) retryFileView() tea.Cmd {
	switch a.content.retry {
	case "content":
		f := a.content.entry
		if f.path == "" {
			if selected := a.selectedFile(); selected != nil {
				f = *selected
			}
		}
		if f.path != "" {
			return a.loadFileContent(f, a.content.working)
		}
	case "files":
		sha := strings.TrimPrefix(a.filesOwner, "c:")
		for i := range a.commits {
			if a.commits[i].Hash == sha {
				return a.loadCommitFiles(&a.commits[i])
			}
		}
	}
	return nil
}

// commandMsg 是一条已执行命令记录。
type commandMsg struct {
	at   time.Time
	line string
	opID int
}

// LogCommand 供 git 层回调：记录命令到右下角命令历史（线程安全）。
func (a *App) LogCommand(line string) {
	line = sanitize.Secrets(sanitize.Line(line))
	select {
	case a.msgs <- commandMsg{at: time.Now(), line: line, opID: int(a.activeOp.Load())}:
	default:
	}
}
