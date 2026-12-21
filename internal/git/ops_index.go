package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func literalPathspec(path string) string {
	return ":(literal)" + path
}

func literalPathspecs(paths []string) []string {
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = literalPathspec(path)
	}
	return out
}

// Stage 暂存指定路径。
func (r *Repo) Stage(ctx context.Context, paths ...string) (string, error) {
	args := []string{"add", "--"}
	args = append(args, literalPathspecs(paths)...)
	return r.run(ctx, false, args...)
}

// StageAll 暂存全部变更（含删除与未跟踪）。
func (r *Repo) StageAll(ctx context.Context) (string, error) {
	// 排除 gitc 自己的 workspace 文件，避免污染用户仓库的提交。
	return r.run(ctx, false, "add", "-A", "--", ".", ":(exclude).gitc-workspace")
}

// Unstage 取消暂存指定路径。
func (r *Repo) Unstage(ctx context.Context, paths ...string) (string, error) {
	args := []string{"reset", "-q", "HEAD", "--"}
	args = append(args, literalPathspecs(paths)...)
	out, err := r.run(ctx, false, args...)
	if err == nil {
		return out, nil
	}
	// 尚无提交时 HEAD 不存在，改用 rm --cached。
	args = []string{"rm", "--cached", "-r", "-q", "--"}
	args = append(args, literalPathspecs(paths)...)
	return r.run(ctx, false, args...)
}

// UnstageAll 取消全部暂存。
func (r *Repo) UnstageAll(ctx context.Context) (string, error) {
	out, err := r.run(ctx, false, "reset", "-q", "HEAD")
	if err == nil {
		return out, nil
	}
	return r.run(ctx, false, "rm", "--cached", "-r", "-q", ".")
}

// Discard 丢弃工作区改动；untracked 为 true 时删除未跟踪文件。
func (r *Repo) Discard(ctx context.Context, untracked bool, paths ...string) (string, error) {
	if untracked {
		args := []string{"clean", "-f", "-d", "--"}
		args = append(args, literalPathspecs(paths)...)
		return r.run(ctx, false, args...)
	}
	args := []string{"checkout", "--"}
	args = append(args, literalPathspecs(paths)...)
	return r.run(ctx, false, args...)
}

// DiscardAll 清除指定路径的暂存、工作区与未跟踪改动。
func (r *Repo) DiscardAll(ctx context.Context, paths ...string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("丢弃路径不能为空")
	}
	for _, path := range paths {
		if path == "" {
			return "", errors.New("丢弃路径不能为空")
		}
	}
	specs := literalPathspecs(paths)
	var out string
	var err error
	if _, headErr := r.run(ctx, true, "rev-parse", "--verify", "HEAD"); headErr != nil {
		// 尚无首个提交时 restore 没有 HEAD 可用，先取消暂存再清理。
		out, err = r.run(ctx, false, append([]string{"rm", "--cached", "-r", "-q", "--ignore-unmatch", "--"}, specs...)...)
		if err != nil {
			return out, err
		}
	} else {
		restoreSpecs, err := r.restorePathspecs(ctx, specs)
		if err != nil {
			return "", err
		}
		if len(restoreSpecs) > 0 {
			out, err = r.run(ctx, false, append([]string{"restore", "--source=HEAD", "--staged", "--worktree", "--"}, restoreSpecs...)...)
			if err != nil {
				return out, err
			}
		}
	}
	cleanOut, err := r.run(ctx, false, append([]string{"clean", "-f", "-d", "--"}, specs...)...)
	return out + cleanOut, err
}

// restorePathspecs 返回同时存在于 HEAD 或 index 的路径，避免仅未跟踪路径导致
// git restore 报 pathspec 不匹配而中断后续 clean。
func (r *Repo) restorePathspecs(ctx context.Context, specs []string) ([]string, error) {
	seen := map[string]bool{}
	add := func(out string) {
		for _, path := range strings.Split(out, string(rune(0))) {
			if path != "" {
				seen[path] = true
			}
		}
	}
	if out, err := r.run(ctx, true, append([]string{"ls-tree", "-r", "--name-only", "-z", "HEAD", "--"}, specs...)...); err == nil {
		add(out)
	}
	out, err := r.run(ctx, true, append([]string{"ls-files", "-z", "--"}, specs...)...)
	if err != nil {
		return nil, err
	}
	add(out)
	restore := make([]string, 0, len(seen))
	for path := range seen {
		restore = append(restore, literalPathspec(path))
	}
	sort.Strings(restore)
	return restore, nil
}

// Commit 提交暂存内容，message 通过 stdin 传递；amend 为 true 时修订最近提交。
// amend 且 message 为空时保留原提交信息（--no-edit）。
func (r *Repo) Commit(ctx context.Context, message string, amend bool) (string, error) {
	args := []string{"commit"}
	if amend {
		args = append(args, "--amend")
		if strings.TrimSpace(message) == "" {
			args = append(args, "--no-edit")
			return r.run(ctx, false, args...)
		}
	}
	args = append(args, "-F", "-")
	return r.runInput(ctx, message, args...)
}

// Ignore 把一个未跟踪路径加入仓库根目录的 .gitignore。
func (r *Repo) Ignore(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	rel := filepath.ToSlash(path)
	trailing := ""
	if strings.HasSuffix(rel, "/") {
		rel = strings.TrimSuffix(rel, "/")
		trailing = "/"
	}
	if rel == "" {
		return "", errors.New("路径不能为空")
	}
	escape := func(s string) string {
		var b strings.Builder
		for _, ch := range s {
			switch ch {
			case '\\', '*', '?', '[', ']', ' ', '#', '!':
				b.WriteByte('\\')
			}
			b.WriteRune(ch)
		}
		return b.String()
	}
	pattern := "/" + escape(rel) + trailing
	if r.remoteHost != "" {
		r.ensureRemote(ctx)
		r.remoteMu.Lock()
		sh := r.remoteShell
		r.remoteMu.Unlock()
		var out string
		var err error
		if sh.Windows {
			// PowerShell 脚本：不存在则创建，已包含则跳过，否则追加（UTF-8 无 BOM）。
			script := psPrefix +
				"$f=Join-Path " + psQuote(toWindowsPath(r.Root)) + " '.gitignore';" +
				"if (-not (Test-Path -LiteralPath $f)) { [IO.File]::WriteAllText($f, '', (New-Object Text.UTF8Encoding($false))) };" +
				"$p=" + psQuote(pattern) + ";" +
				"$cur=@([IO.File]::ReadAllLines($f));" +
				"if ($cur -contains $p) { 'GITC_PRESENT' } else { [IO.File]::AppendAllText($f, ($p + [Environment]::NewLine), (New-Object Text.UTF8Encoding($false))); 'GITC_ADDED' }"
			out, err = RemotePowerShell(ctx, r.remoteHost, r.remoteAuth.Password, script)
		} else {
			// 远程仓库的 .gitignore 在远端，用一次 ssh 完成"存在即跳过、否则追加"。
			script := "cd " + shellQuote(r.Root) + " && touch .gitignore && " +
				"if grep -qxF " + shellQuote(pattern) + " .gitignore 2>/dev/null; then echo GITC_PRESENT; " +
				"else printf '%s\\n' " + shellQuote(pattern) + " >> .gitignore && echo GITC_ADDED; fi"
			out, err = RemoteExec(ctx, r.remoteHost, r.remoteAuth.Password, script)
		}
		if err != nil {
			return out, err
		}
		if strings.Contains(out, "GITC_PRESENT") {
			return "已在 .gitignore 中: " + pattern, nil
		}
		return "已加入 .gitignore: " + pattern, nil
	}
	file := filepath.Join(r.Root, ".gitignore")
	info, err := os.Lstat(file)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err == nil && !info.Mode().IsRegular() {
		return "", errors.New(".gitignore 必须是普通文件，不能是符号链接或目录")
	}
	data, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	for _, line := range strings.Split(string(data), string(rune(10))) {
		if strings.TrimSuffix(line, "\r") == pattern {
			return "已在 .gitignore 中: " + pattern, nil
		}
	}
	content := string(data)
	if content != "" && !strings.HasSuffix(content, string(rune(10))) {
		content += string(rune(10))
	}
	content += pattern + string(rune(10))
	tmp, err := os.CreateTemp(r.Root, ".gitignore-*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	mode := os.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, file); err != nil {
		return "", err
	}
	return "已添加到 .gitignore: " + pattern, nil
}
