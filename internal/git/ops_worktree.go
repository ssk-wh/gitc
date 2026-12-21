package git

import (
	"context"
	"errors"
	"strings"
)

// Worktree 是一个 git worktree。
type Worktree struct {
	Path     string
	Head     string
	Branch   string
	Bare     bool
	Detached bool
	Locked   bool
	Prunable bool
	Main     bool
}

// Worktrees 读取当前仓库的 worktree 列表（第一个为主 worktree）。
func (r *Repo) Worktrees(ctx context.Context) ([]Worktree, error) {
	out, err := r.run(ctx, true, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var list []Worktree
	var cur *Worktree
	flush := func() {
		if cur != nil && cur.Path != "" {
			list = append(list, *cur)
			cur = nil
		}
	}
	for _, line := range strings.Split(out, string(rune(10))) {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			flush()
			cur = &Worktree{Path: strings.TrimPrefix(line, "worktree ")}
			continue
		}
		if cur == nil {
			continue
		}
		switch {
		case strings.HasPrefix(line, "HEAD "):
			cur.Head = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "bare":
			cur.Bare = true
		case line == "detached":
			cur.Detached = true
		case strings.HasPrefix(line, "locked"):
			cur.Locked = true
		case strings.HasPrefix(line, "prunable"):
			cur.Prunable = true
		}
	}
	flush()
	if len(list) > 0 {
		list[0].Main = true
	}
	return list, nil
}

// AddWorktree 添加 worktree：分支不存在时新建，已存在时直接检出该分支。
func (r *Repo) AddWorktree(ctx context.Context, path, branch string) (string, error) {
	if _, err := r.run(ctx, true, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return r.run(ctx, false, "worktree", "add", path, branch)
	}
	return r.run(ctx, false, "worktree", "add", "-b", branch, path)
}

// RemoveWorktree 移除 worktree；force 会丢弃其中未提交改动。
func (r *Repo) RemoveWorktree(ctx context.Context, path string, force bool) (string, error) {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	return r.run(ctx, false, args...)
}

// PruneWorktrees 清理已失效的 worktree 记录（不会删除目录内容）。
func (r *Repo) PruneWorktrees(ctx context.Context) (string, error) {
	return r.run(ctx, false, "worktree", "prune")
}

// LockWorktree 锁定 worktree，防止被 prune/remove；reason 可留空。
func (r *Repo) LockWorktree(ctx context.Context, path, reason string) (string, error) {
	args := []string{"worktree", "lock"}
	if strings.TrimSpace(reason) != "" {
		args = append(args, "--reason", reason)
	}
	args = append(args, path)
	return r.run(ctx, false, args...)
}

// UnlockWorktree 解除 worktree 锁定。
func (r *Repo) UnlockWorktree(ctx context.Context, path string) (string, error) {
	return r.run(ctx, false, "worktree", "unlock", path)
}

// CommitMessage 读取提交的完整原始信息（%B）。
func (r *Repo) CommitMessage(ctx context.Context, sha string) (string, error) {
	out, err := r.run(ctx, true, "log", "-1", "--format=%B", sha)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, string(rune(10))), nil
}

// EditCommitMessage 改写某个本地提交的信息，并把其后的提交 rebase 到新提交上。
func (r *Repo) EditCommitMessage(ctx context.Context, sha, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", errors.New("提交信息不能为空")
	}
	branch := r.CurrentBranch(ctx)
	if branch == "" {
		return "", errors.New("分离 HEAD 状态下不能编辑提交信息")
	}
	if err := r.requireCleanWorktree(ctx); err != nil {
		return "", err
	}
	if _, err := r.run(ctx, true, "merge-base", "--is-ancestor", sha, "HEAD"); err != nil {
		return "", errors.New("该提交不在当前分支上")
	}
	parent, err := r.run(ctx, true, "rev-parse", sha+"^")
	if err != nil {
		return "", errors.New("不能编辑根提交")
	}
	if _, err := r.run(ctx, true, "rev-parse", sha+"^2"); err == nil {
		return "", errors.New("暂不支持编辑合并提交")
	}
	tree, err := r.run(ctx, true, "rev-parse", sha+"^{tree}")
	if err != nil {
		return "", err
	}
	oldHead, err := r.run(ctx, true, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	// 保留原提交作者信息
	author, _ := r.run(ctx, true, "log", "-1", "--format=%an%x00%ae%x00%ad", "--date=raw", sha)
	parts := strings.Split(strings.TrimRight(author, string(rune(10))), string(rune(0)))
	var authorEnv []string
	if len(parts) == 3 {
		authorEnv = []string{
			"GIT_AUTHOR_NAME=" + parts[0],
			"GIT_AUTHOR_EMAIL=" + parts[1],
			"GIT_AUTHOR_DATE=" + parts[2],
		}
	}
	newSha, err := r.runInputEnv(ctx, message+string(rune(10)), authorEnv, "commit-tree", strings.TrimSpace(tree), "-p", strings.TrimSpace(parent))
	if err != nil {
		return "", err
	}
	newSha = strings.TrimSpace(newSha)
	if _, err := r.run(ctx, false, "rebase", "--onto", newSha, sha, branch); err != nil {
		_, _ = r.run(context.Background(), false, "rebase", "--abort")
		_, _ = r.run(context.Background(), false, "reset", "--soft", strings.TrimSpace(oldHead))
		return "", err
	}
	short := func(v string) string {
		if len(v) > 7 {
			return v[:7]
		}
		return v
	}
	return "已更新提交信息: " + short(sha) + " -> " + short(newSha), nil
}

// Squash 把 head 到 parent（不含）之间的一段提交合并为一个；head 必须是当前 HEAD。
func (r *Repo) Squash(ctx context.Context, head, parent, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", errors.New("提交信息不能为空")
	}
	cur, err := r.run(ctx, true, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cur) != head {
		return "", errors.New("HEAD 已变化，请刷新后重试")
	}
	if out, err := r.run(ctx, true, "diff", "--cached", "--name-only"); err != nil {
		return "", err
	} else if strings.TrimSpace(out) != "" {
		return "", errors.New("存在已暂存改动，请先提交或取消暂存")
	}
	if _, err := r.run(ctx, true, "merge-base", "--is-ancestor", parent, head); err != nil {
		return "", errors.New("父提交不是 HEAD 的祖先")
	}
	if _, err := r.run(ctx, false, "reset", "--soft", parent); err != nil {
		return "", err
	}
	out, err := r.runInput(ctx, message+string(rune(10)), "commit", "-F", "-")
	if err != nil {
		_, _ = r.run(context.Background(), false, "reset", "--soft", head)
		return out, err
	}
	return out, nil
}
