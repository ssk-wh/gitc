package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

// runInputEnv 执行命令并附加环境变量（用于保留作者信息）。
func (r *Repo) runInputEnv(ctx context.Context, input string, extraEnv []string, args ...string) (string, error) {
	c := r.cmd(ctx, false, args...)
	c.Env = append(append([]string{}, c.Env...), extraEnv...)
	c.Stdin = strings.NewReader(input)
	var outBuf, errBuf bytes.Buffer
	c.Stdout = &outBuf
	c.Stderr = &errBuf
	if err := c.Run(); err != nil {
		return outBuf.String(), &GitError{Args: args, Output: errBuf.String() + outBuf.String(), Err: err}
	}
	return outBuf.String(), nil
}

func (r *Repo) requireCleanWorktree(ctx context.Context) error {
	for _, args := range [][]string{{"diff", "--name-only"}, {"diff", "--cached", "--name-only"}} {
		out, err := r.run(ctx, true, args...)
		if err != nil {
			return err
		}
		if strings.TrimSpace(out) != "" {
			return errors.New("工作区或暂存区有改动，请先提交或暂存后再改写历史")
		}
	}
	return nil
}

// Stash 保存工作区改动；includeUntracked 对应 -u。
func (r *Repo) Stash(ctx context.Context, message string, includeUntracked bool) (string, error) {
	args := []string{"stash", "push"}
	if includeUntracked {
		args = append(args, "-u")
	}
	if message != "" {
		args = append(args, "-m", message)
	}
	return r.run(ctx, false, args...)
}

func (r *Repo) stashSelector(ctx context.Context, hash string) (string, error) {
	stashes, err := r.Stashes(ctx)
	if err != nil {
		return "", err
	}
	for _, st := range stashes {
		if st.Hash == hash {
			return st.Selector, nil
		}
	}
	return "", errors.New("stash 已变化或不存在，请刷新后重试")
}

// StashApply 应用 stash 但保留记录。
func (r *Repo) StashApply(ctx context.Context, hash string) (string, error) {
	return r.run(ctx, false, "stash", "apply", hash)
}

// StashPop 应用并删除 stash 记录。
func (r *Repo) StashPop(ctx context.Context, hash string) (string, error) {
	out, err := r.run(ctx, false, "stash", "apply", hash)
	if err != nil {
		return out, err
	}
	selector, err := r.stashSelector(ctx, hash)
	if err != nil {
		return out, fmt.Errorf("stash 已应用，但记录已变化，未删除: %w", err)
	}
	if _, err := r.run(ctx, false, "stash", "drop", selector); err != nil {
		return out, fmt.Errorf("stash 已应用，但删除失败: %w", err)
	}
	return out, nil
}

// StashDrop 删除 stash 记录。
func (r *Repo) StashDrop(ctx context.Context, hash string) (string, error) {
	selector, err := r.stashSelector(ctx, hash)
	if err != nil {
		return "", err
	}
	return r.run(ctx, false, "stash", "drop", selector)
}

// StashDiff 查看 stash 内容。
func (r *Repo) StashDiff(ctx context.Context, hash string) (string, error) {
	return r.run(ctx, true, "stash", "show", "-p", "--no-color", hash)
}

// Fetch 抓取全部远端；prune 对应 --prune。
func (r *Repo) Fetch(ctx context.Context, prune bool, progress func(string)) (string, error) {
	args := []string{"fetch", "--all", "--progress"}
	if prune {
		args = append(args, "--prune")
	}
	return r.runProgress(ctx, args, progress)
}

// Pull 拉取当前分支；rebase 为 true 时使用 --rebase。
func (r *Repo) Pull(ctx context.Context, rebase bool, progress func(string)) (string, error) {
	args := []string{"pull", "--progress"}
	// 显式指定合并方式，避免新版本 git 在分支分叉且未配置 pull.rebase 时直接报错。
	if rebase {
		args = append(args, "--rebase")
	} else {
		args = append(args, "--no-rebase")
	}
	return r.runProgress(ctx, args, progress)
}

// PushOptions 控制 push 行为。
type PushOptions struct {
	SetUpstream bool
	Force       bool // 仅使用 --force-with-lease
}

// Push 推送当前分支。
func (r *Repo) Push(ctx context.Context, opts PushOptions, branch string, progress func(string)) (string, error) {
	args := []string{"push", "--progress"}
	if opts.Force {
		args = append(args, "--force-with-lease")
	}
	if opts.SetUpstream {
		args = append(args, "-u", "origin")
		if branch == "" {
			args = append(args, "HEAD")
		} else {
			args = append(args, branch)
		}
	} else if branch != "" {
		// 显式指定远端与分支名：即使当前分支的上游名与本地分支名不一致
		// （push.default=simple 会拒绝裸 push），也推送当前分支到 origin 同名分支。
		args = append(args, "origin", branch)
	}
	return r.runProgress(ctx, args, progress)
}

// SetUpstream 设置当前分支上游。
func (r *Repo) SetUpstream(ctx context.Context, branch, upstream string) (string, error) {
	return r.run(ctx, false, "branch", "--set-upstream-to="+upstream, branch)
}

// ContinueOperation 继续 merge/rebase/cherry-pick/revert。
func (r *Repo) ContinueOperation(ctx context.Context, kind string) (string, error) {
	switch kind {
	case StateMerge:
		return r.run(ctx, false, "commit", "--no-edit")
	case StateRebase:
		return r.run(ctx, false, "-c", "core.editor=true", "rebase", "--continue")
	case StateCherryPick:
		return r.run(ctx, false, "-c", "core.editor=true", "cherry-pick", "--continue")
	case StateRevert:
		return r.run(ctx, false, "-c", "core.editor=true", "revert", "--continue")
	}
	return "", fmt.Errorf("未知的中断操作: %s", kind)
}

// AbortOperation 终止 merge/rebase/cherry-pick/revert。
func (r *Repo) AbortOperation(ctx context.Context, kind string) (string, error) {
	switch kind {
	case StateMerge:
		return r.run(ctx, false, "merge", "--abort")
	case StateRebase:
		return r.run(ctx, false, "rebase", "--abort")
	case StateCherryPick:
		return r.run(ctx, false, "cherry-pick", "--abort")
	case StateRevert:
		return r.run(ctx, false, "revert", "--abort")
	}
	return "", fmt.Errorf("未知的中断操作: %s", kind)
}

// RunGitArgs 透传任意 git 参数（供 `:` 命令使用）。
func (r *Repo) RunGitArgs(ctx context.Context, args []string) (string, error) {
	// 透传命令需要保留 stderr（如 push/fetch 的 --progress 输出）。
	c := r.cmd(ctx, false, args...)
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	err := c.Run()
	if err != nil {
		return out.String(), &GitError{Args: args, Output: out.String(), Err: err}
	}
	return out.String(), nil
}

// SplitArgs 按 shell 风格拆分参数（支持单/双引号与反斜杠转义）。
func SplitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inSingle, inDouble, escaped := false, false, false
	has := false
	for _, c := range s {
		switch {
		case escaped:
			cur.WriteRune(c)
			escaped = false
			has = true
		case c == '\\' && !inSingle:
			escaped = true
		case c == '\'' && !inDouble:
			inSingle = !inSingle
			has = true
		case c == '"' && !inSingle:
			inDouble = !inDouble
			has = true
		case (c == ' ' || c == '\t') && !inSingle && !inDouble:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(c)
			has = true
		}
	}
	if escaped {
		cur.WriteRune('\\')
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}
