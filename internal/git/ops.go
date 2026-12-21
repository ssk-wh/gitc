package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// runProgress 执行命令并把 stderr 的进度行实时回调（fetch/push/pull 用）。
func (r *Repo) runProgress(ctx context.Context, args []string, progress func(string)) (string, error) {
	c := r.cmd(ctx, false, args...)
	var outBuf bytes.Buffer
	c.Stdout = &outBuf
	stderr, err := c.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := c.Start(); err != nil {
		return "", &GitError{Args: args, Err: err}
	}
	var errBuf strings.Builder
	sc := bufio.NewScanner(stderr)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	// git 进度用 CR 刷新同一行，这里同时按 CR 与 LF 分段。
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		for i, b := range data {
			if b == '\n' || b == '\r' {
				return i + 1, data[:i], nil
			}
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for sc.Scan() {
		line := sc.Text()
		errBuf.WriteString(line)
		errBuf.WriteByte('\n')
		if progress != nil {
			progress(line)
		}
	}
	_ = sc.Err()
	runErr := c.Wait()
	out := outBuf.String()
	if runErr != nil {
		return out + errBuf.String(), &GitError{Args: args, Output: out + errBuf.String(), Err: runErr}
	}
	return out, nil
}

// Checkout 检出引用（分支、标签或提交）。
func (r *Repo) Checkout(ctx context.Context, ref string) (string, error) {
	return r.run(ctx, false, "checkout", ref)
}

// CheckoutRemoteBranch 以远端分支为跟踪目标创建并检出本地分支。
func (r *Repo) CheckoutRemoteBranch(ctx context.Context, remoteRef string) (string, error) {
	remote, branch, err := r.resolveRemoteBranch(ctx, remoteRef)
	if err != nil {
		return "", err
	}
	if _, err := r.run(ctx, true, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return r.run(ctx, false, "checkout", branch)
	}
	fullRef := "refs/remotes/" + remote + "/" + branch
	out, err := r.run(ctx, false, "checkout", "-b", branch, "--no-track", fullRef)
	if err != nil {
		return out, err
	}
	if _, err := r.run(ctx, false, "config", "branch."+branch+".remote", remote); err != nil {
		return out, err
	}
	if _, err := r.run(ctx, false, "config", "branch."+branch+".merge", "refs/heads/"+branch); err != nil {
		return out, err
	}
	return out, nil
}

// CreateBranch 基于 startPoint 创建分支；checkout 为 true 时同时切换。
func (r *Repo) CreateBranch(ctx context.Context, name, startPoint string, checkout bool) (string, error) {
	if checkout {
		args := []string{"checkout", "-b", name}
		if startPoint != "" {
			args = append(args, startPoint)
		}
		return r.run(ctx, false, args...)
	}
	args := []string{"branch", name}
	if startPoint != "" {
		args = append(args, startPoint)
	}
	return r.run(ctx, false, args...)
}

// branchUpstream 返回分支的上游短名（如 origin/main）；没有上游时返回空串。
func (r *Repo) branchUpstream(ctx context.Context, branch string) string {
	out, err := r.run(ctx, true, "rev-parse", "--abbrev-ref", branch+"@{upstream}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (r *Repo) resolveRemoteBranch(ctx context.Context, ref string) (remote, branch string, err error) {
	ref = strings.TrimPrefix(ref, "refs/remotes/")
	out, err := r.run(ctx, true, "remote")
	if err != nil {
		return "", "", err
	}
	remotes := strings.Fields(out)
	if remote, branch, ok := matchRemoteBranch(remotes, ref); ok {
		return remote, branch, nil
	}
	return "", "", fmt.Errorf("无法识别远端分支 %q，请检查 git remote 配置", ref)
}

// matchRemoteBranch 在 remote 名中优先匹配最长前缀，兼容多级 remote 名。
func matchRemoteBranch(remotes []string, ref string) (remote, branch string, ok bool) {
	sort.Slice(remotes, func(i, j int) bool { return len(remotes[i]) > len(remotes[j]) })
	for _, name := range remotes {
		prefix := name + "/"
		if strings.HasPrefix(ref, prefix) && len(ref) > len(prefix) {
			return name, strings.TrimPrefix(ref, prefix), true
		}
	}
	return "", "", false
}

// RenameBranch 重命名分支，并处理同名上游：
//   - 远端已存在 <remote>/<新名> 时改为跟踪它；
//   - 否则清除旧的同名上游，避免重命名后仍跟踪 <remote>/<旧名>；
//   - 上游本来就跟其他分支同名（跨分支跟踪）时保持不变。
func (r *Repo) RenameBranch(ctx context.Context, oldName, newName string) (string, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return "", errors.New("分支名不能为空")
	}
	old := strings.TrimSpace(oldName)
	if old == "" {
		// 未指定旧名时按当前分支处理，便于同样修正上游。
		old = strings.TrimSpace(r.CurrentBranch(ctx))
	}
	var oldUpstream string
	if old != "" {
		oldUpstream = r.branchUpstream(ctx, old)
	}
	var out string
	var err error
	if old == "" {
		out, err = r.run(ctx, false, "branch", "-m", newName)
	} else {
		out, err = r.run(ctx, false, "branch", "-m", old, newName)
	}
	if err != nil || old == "" || oldUpstream == "" {
		return out, err
	}
	remote, upstreamBranch, err := r.resolveRemoteBranch(ctx, oldUpstream)
	if err != nil || upstreamBranch != old {
		// 上游跟踪的是别的分支名，保持原样。
		return out, nil
	}
	newUpstream := remote + "/" + newName
	if _, err := r.run(ctx, true, "rev-parse", "--verify", "--quiet", "refs/remotes/"+newUpstream); err == nil {
		note, serr := r.run(ctx, false, "branch", "--set-upstream-to="+newUpstream, newName)
		out += note
		if serr == nil {
			out += "上游已更新为 " + newUpstream + string(rune(10))
		}
		return out, nil
	}
	// 远端还没有新名字，先清掉指向旧名的上游，推送时会重新设置。
	note, uerr := r.run(ctx, false, "branch", "--unset-upstream", newName)
	out += note
	if uerr == nil {
		out += "旧上游 " + oldUpstream + " 已清除（推送时会重新设置）" + string(rune(10))
	}
	return out, nil
}

// UnsetUpstream 取消分支的上游跟踪；branch 为空时作用于当前分支。
func (r *Repo) UnsetUpstream(ctx context.Context, branch string) (string, error) {
	if strings.TrimSpace(branch) == "" {
		return r.run(ctx, false, "branch", "--unset-upstream")
	}
	return r.run(ctx, false, "branch", "--unset-upstream", branch)
}

// DeleteBranch 删除本地分支；force 对应 -D。
func (r *Repo) DeleteBranch(ctx context.Context, name string, force bool) (string, error) {
	flag := "-d"
	if force {
		flag = "-D"
	}
	return r.run(ctx, false, "branch", flag, name)
}

// DeleteRemoteBranch 删除远端分支。
func (r *Repo) DeleteRemoteBranch(ctx context.Context, remoteRef string) (string, error) {
	remote, branch, err := r.resolveRemoteBranch(ctx, remoteRef)
	if err != nil {
		return "", err
	}
	return r.run(ctx, false, "push", remote, "--delete", branch)
}

// Merge 合并 ref 到当前分支（不打开编辑器）。
func (r *Repo) Merge(ctx context.Context, ref string) (string, error) {
	return r.run(ctx, false, "merge", "--no-edit", ref)
}

// Rebase 把当前分支 rebase 到 ref。
func (r *Repo) Rebase(ctx context.Context, ref string) (string, error) {
	return r.run(ctx, false, "rebase", ref)
}

// CherryPick 摘取提交。
func (r *Repo) CherryPick(ctx context.Context, sha string) (string, error) {
	return r.run(ctx, false, "cherry-pick", sha)
}

// Revert 还原提交（不打开编辑器）。
func (r *Repo) Revert(ctx context.Context, sha string) (string, error) {
	return r.run(ctx, false, "revert", "--no-edit", sha)
}

// ResetMode 是 reset 模式。
type ResetMode string

const (
	ResetSoft  ResetMode = "--soft"
	ResetMixed ResetMode = "--mixed"
	ResetHard  ResetMode = "--hard"
)

// Reset 把当前分支重置到 sha。
func (r *Repo) Reset(ctx context.Context, sha string, mode ResetMode) (string, error) {
	return r.run(ctx, false, "reset", string(mode), sha)
}

// CreateTag 创建标签；message 非空时创建附注标签。
func (r *Repo) CreateTag(ctx context.Context, name, sha, message string) (string, error) {
	if message != "" {
		return r.run(ctx, false, "tag", "-a", name, "-m", message, sha)
	}
	return r.run(ctx, false, "tag", name, sha)
}

// DeleteTag 删除标签。
func (r *Repo) DeleteTag(ctx context.Context, name string) (string, error) {
	return r.run(ctx, false, "tag", "-d", name)
}

// PushTag 推送标签到远端。
func (r *Repo) PushTag(ctx context.Context, remote, name string, progress func(string)) (string, error) {
	return r.runProgress(ctx, []string{"push", "--progress", remote, "refs/tags/" + name}, progress)
}
