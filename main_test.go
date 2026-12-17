package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/workspace"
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

// 启动目录判定：
//   - Git 仓库根 → 打开该仓库；
//   - 非 Git 目录（含父级仓库的子目录，不向上发现）→ 回退到上次项目（本地/远程）；
//   - 首次使用且非 Git → 返回非仓库错误进入初始化引导；
//   - 严格模式（--check）或目录不存在 → 不回退。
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
	// 子目录不是仓库根：严格模式应失败。
	if _, err := openStartupRepo(sub, true, repo); err == nil {
		t.Fatal("子目录不应被当作仓库")
	}
	// 非 Git 目录（包括父级仓库的子目录）→ 打开上次项目，不能向上打开父仓库本身。
	for _, dir := range []string{plain, sub} {
		last, err := openStartupRepo(dir, false, repo)
		if err != nil {
			t.Fatalf("%s 应回退到上次项目: %v", dir, err)
		}
		if !sameFilePath(last.RootPath(), repo) {
			t.Fatalf("%s 回退到了 %q", dir, last.RootPath())
		}
	}
	// 首次使用且非 Git 目录 → 非仓库错误（进入初始化引导）。
	if _, err := openStartupRepo(plain, false, ""); !git.IsNotRepoError(err) {
		t.Fatalf("首次非仓库应返回非仓库错误: %v", err)
	}
	if _, err := openStartupRepo(sub, false, ""); !git.IsNotRepoError(err) || !errors.Is(err, git.ErrNotRepoRoot) {
		t.Fatalf("首次子目录应返回子目录非仓库错误: %v", err)
	}
	// 严格模式（--check）不回落。
	if _, err := openStartupRepo(plain, true, repo); err == nil {
		t.Fatal("严格模式非仓库不应回退")
	}
	// 上次项目不存在时保持非仓库错误。
	if _, err := openStartupRepo(plain, false, filepath.Join(plain, "nope")); !git.IsNotRepoError(err) {
		t.Fatalf("应返回非仓库错误: %v", err)
	}
	// 不存在的启动目录不回退。
	if _, err := openStartupRepo(filepath.Join(plain, "missing"), false, repo); err == nil {
		t.Fatal("不存在的目录不应回退")
	}
	// 上次项目是远程仓库时需要密码，不能静默恢复，仍按非仓库处理。
	if _, err := openStartupRepo(plain, false, "pcfan@10.0.0.8:/srv/repo"); !git.IsNotRepoError(err) {
		t.Fatalf("远程上次项目应返回非仓库错误: %v", err)
	}
}

// 非仓库目录回退时，若上次项目的 .gitc-workspace 记录了上次选中的
// worktree（例如另一个项目的 main worktree），应优先打开该 worktree。
func TestOpenStartupRepoFallbackUsesWorkspaceWorktree(t *testing.T) {
	repoA := initRepoDir(t)
	repoB := initRepoDir(t)
	plain := t.TempDir()
	if err := workspace.Write(repoA, workspace.File{
		Version:      1,
		Projects:     []string{repoA, repoB},
		LastProject:  repoB,
		LastWorktree: repoB,
	}); err != nil {
		t.Fatal(err)
	}
	r, err := openStartupRepo(plain, false, repoA)
	if err != nil {
		t.Fatalf("应回退到 workspace 记录的上次 worktree: %v", err)
	}
	if !sameFilePath(r.RootPath(), repoB) {
		t.Fatalf("打开的是 %q，期望 %q", r.RootPath(), repoB)
	}

	// 记录的 worktree 已失效时回退到 last 项目本身。
	if err := workspace.Write(repoA, workspace.File{
		Version:      1,
		Projects:     []string{repoA, repoB},
		LastProject:  filepath.Join(plain, "gone"),
		LastWorktree: filepath.Join(plain, "gone"),
	}); err != nil {
		t.Fatal(err)
	}
	r, err = openStartupRepo(plain, false, repoA)
	if err != nil {
		t.Fatalf("失效 worktree 应回退到 last 项目: %v", err)
	}
	if !sameFilePath(r.RootPath(), repoA) {
		t.Fatalf("打开的是 %q，期望 %q", r.RootPath(), repoA)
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
