package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ssk-wh/gitc/internal/git"
)

func initRepoDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", "-C", dir, "init", "-q")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir
}

// 非仓库目录启动时回退到上次项目；显式 -C 或上次项目不可用则报错。
func TestOpenStartupRepoFallback(t *testing.T) {
	repo := initRepoDir(t)
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()

	if _, err := openStartupRepo(repo, false, ""); err != nil {
		t.Fatalf("仓库根目录应能打开: %v", err)
	}
	// 子目录不是仓库根：显式 -C 时应失败。
	if _, err := openStartupRepo(sub, true, repo); err == nil {
		t.Fatal("子目录不应被当作仓库")
	}
	// 父级仓库的子目录：即使上次项目是该父仓库，也应提示非仓库而不是打开它。
	if _, err := openStartupRepo(sub, false, repo); !git.IsNotRepoError(err) || !errors.Is(err, git.ErrNotRepoRoot) {
		t.Fatalf("子目录应提示为非仓库（不回落）: %v", err)
	}
	// 非仓库目录 + 上次项目 → 回退。
	last, err := openStartupRepo(plain, false, repo)
	if err != nil {
		t.Fatalf("应回退到上次项目: %v", err)
	}
	if !sameFilePath(last.RootPath(), repo) {
		t.Fatalf("回退到了 %q", last.RootPath())
	}
	// 显式 -C 不回落。
	if _, err := openStartupRepo(plain, true, repo); err == nil {
		t.Fatal("显式 -C 非仓库不应回退")
	}
	// 上次项目不存在时保持非仓库错误。
	if _, err := openStartupRepo(plain, false, filepath.Join(plain, "nope")); !git.IsNotRepoError(err) {
		t.Fatalf("应返回非仓库错误: %v", err)
	}
}

// 子目录属于父级仓库时，git.Open 必须拒绝（不向上发现）。
func TestOpenRejectsParentRepo(t *testing.T) {
	repo := initRepoDir(t)
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Open(sub); !git.IsNotRepoError(err) {
		t.Fatalf("子目录应视为非仓库: %v", err)
	}
	if _, err := git.Open(repo); err != nil {
		t.Fatalf("仓库根目录应可打开: %v", err)
	}
}

// sameFilePath 兼容 macOS 的 /var -> /private/var 符号链接。
func sameFilePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ai, err1 := os.Stat(a)
	bi, err2 := os.Stat(b)
	if err1 == nil && err2 == nil {
		return os.SameFile(ai, bi)
	}
	return false
}
