package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	root := t.TempDir()
	paths := []string{"/repo/a", "/repo/b"}
	if err := Save(root, paths); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, Name)); err != nil {
		t.Fatalf("workspace 文件未创建: %v", err)
	}
	f, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if f.Version != 1 || len(f.Projects) != 2 || f.Projects[1] != "/repo/b" {
		t.Fatalf("workspace = %+v", f)
	}
}

// TestWriteSelectionRoundTrip 选中状态与项目列表一起持久化。
func TestWriteSelectionRoundTrip(t *testing.T) {
	root := t.TempDir()
	want := File{
		Version:      1,
		Projects:     []string{"/repo/a", "/repo/b"},
		LastProject:  "/repo/b",
		LastWorktree: "/repo/b-wt",
		LastBranch:   "b:feature/x",
	}
	if err := Write(root, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastProject != want.LastProject || got.LastWorktree != want.LastWorktree || got.LastBranch != want.LastBranch {
		t.Fatalf("选中状态未往返: %+v", got)
	}
}

func TestLoadMissing(t *testing.T) {
	f, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Projects) != 0 {
		t.Fatalf("缺失时应为空: %+v", f)
	}
}

// TestSaveExcludesWorkspace 保存 workspace 时写入 .git/info/exclude，且不重复追加。
func TestSaveExcludesWorkspace(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, []string{"/a"}); err != nil {
		t.Fatal(err)
	}
	exclude := filepath.Join(dir, ".git", "info", "exclude")
	data, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "/"+Name) {
		t.Fatalf("exclude 未写入: %q", data)
	}
	if err := Save(dir, []string{"/a"}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(exclude)
	if strings.Count(string(data), "/"+Name) != 1 {
		t.Fatalf("exclude 重复追加: %q", data)
	}
}

// TestSaveExcludesWorkspaceLinkedWorktree 链接 worktree 的 .git 是文件，
// exclude 应写入公共 git 目录（commondir），避免 worktree 内出现未跟踪文件。
func TestSaveExcludesWorkspaceLinkedWorktree(t *testing.T) {
	base := t.TempDir()
	main := filepath.Join(base, "main")
	wt := filepath.Join(base, "wt")
	common := filepath.Join(main, ".git")
	wtGitDir := filepath.Join(common, "worktrees", "wt")
	for _, d := range []string{filepath.Join(common, "info"), wtGitDir, wt} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+wtGitDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtGitDir, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(wt, []string{"/a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, Name)); err != nil {
		t.Fatalf("worktree 内未写入 workspace 文件: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(common, "info", "exclude"))
	if err != nil {
		t.Fatalf("公共 exclude 未写入: %v", err)
	}
	if !strings.Contains(string(data), "/"+Name) {
		t.Fatalf("公共 exclude 缺少 workspace 条目: %q", data)
	}
}
