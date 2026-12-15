package ui

import (
	"strings"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// errorHint 把常见 Git 错误映射成可执行的中文提示（无匹配返回空串）。
func errorHint(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "non-fast-forward"), strings.Contains(lower, "fetch first"), strings.Contains(lower, "rejected"):
		return i18n.S(" — 建议先按 p 拉取", " — try pulling first (p)")
	case strings.Contains(lower, "no upstream"), strings.Contains(lower, "has no upstream branch"):
		return i18n.S(" — 按 P 推送并设置上游", " — press P to push and set upstream")
	case strings.Contains(lower, "index.lock"):
		return i18n.S(" — 有 git 进程占用，检查 .git/index.lock", " — .git/index.lock is held by another process")
	case strings.Contains(lower, "already checked out at"):
		return i18n.S(" — 该分支已在其他工作树检出，不能重复检出", " — branch is already checked out in another worktree")
	case strings.Contains(lower, "locked worktree"), strings.Contains(lower, "is locked"):
		return i18n.S(" — 该 worktree 已锁定，请先解锁", " — worktree is locked; unlock it first")
	case strings.Contains(lower, "conflict"), strings.Contains(lower, "resolve all conflicts"):
		return i18n.S(" — 按 M 处理冲突", " — press M to resolve conflicts")
	case strings.Contains(lower, "would be overwritten"), strings.Contains(lower, "local changes"):
		return i18n.S(" — 先暂存或 stash 当前改动", " — stage or stash local changes first")
	case strings.Contains(lower, "tell me who you are"), strings.Contains(lower, "user.email"):
		return i18n.S(" — 先配置 git config user.name / user.email", " — set git config user.name / user.email")
	case strings.Contains(lower, "unrelated histories"):
		return i18n.S(" — 分支历史无关，需 --allow-unrelated-histories", " — unrelated histories; use --allow-unrelated-histories")
	case strings.Contains(lower, "authentication failed"), strings.Contains(lower, "could not read username"), strings.Contains(lower, "permission denied (publickey)"):
		return i18n.S(" — 认证失败，检查凭据或 SSH key", " — authentication failed; check credentials or SSH key")
	case strings.Contains(lower, "dubious ownership"):
		return i18n.S(" — 仓库属主不一致，配置 safe.directory", " — dubious ownership; configure safe.directory")
	case strings.Contains(lower, "protected branch"), strings.Contains(lower, "pre-receive hook declined"):
		return i18n.S(" — 远端分支受保护，需走 PR 或申请权限", " — protected branch; use a PR or request permission")
	case strings.Contains(lower, "ssl certificate"), strings.Contains(lower, "certificate verify failed"):
		return i18n.S(" — SSL 证书校验失败，检查代理/证书设置", " — SSL certificate verification failed")
	case strings.Contains(lower, "detached head"):
		return i18n.S(" — 当前处于分离 HEAD 状态", " — HEAD is detached")
	case strings.Contains(lower, "is not a branch"), strings.Contains(lower, "cannot set up tracking information"):
		return i18n.S(" — remote.origin.fetch 可能未映射该分支，先执行 git config remote.origin.fetch '+refs/heads/*:refs/remotes/origin/*' 并 git fetch 后重试",
			" — remote fetch config may not cover this branch; set remote.origin.fetch to '+refs/heads/*:refs/remotes/origin/*', fetch, and retry")
	}
	return ""
}
