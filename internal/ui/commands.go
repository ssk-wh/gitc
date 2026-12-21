package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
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
