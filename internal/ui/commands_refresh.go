package ui

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/graph"
	"github.com/ssk-wh/gitc/internal/i18n"
)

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
