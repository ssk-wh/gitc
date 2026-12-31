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
		Version:             1,
		Projects:            []string{"/repo/a", "/repo/b"},
		LastProject:         "/repo/b-wt",
		LastWorktree:        "/repo/b-wt",
		LastWorktreeProject: "/repo/b",
		LastBranch:          "b:feature/x",
	}
	if err := Write(root, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastProject != want.LastProject || got.LastWorktree != want.LastWorktree || got.LastWorktreeProject != want.LastWorktreeProject || got.LastBranch != want.LastBranch {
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
