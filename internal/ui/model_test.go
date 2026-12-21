package ui

import (
	"path/filepath"
	"testing"

	"github.com/ssk-wh/gitc/internal/git"
)

func TestBuildFileTreeDefault(t *testing.T) {
	files := []fileEntry{
		{path: "src/b.go"},
		{path: "src/a.go"},
		{path: "README.md"},
		{path: "docs/"},
	}
	roots, rows := buildFileTreeDefault(files, map[string]bool{}, true)
	if len(roots) != 3 {
		t.Fatalf("roots = %d, want 3 (docs dir placeholder, src dir, README)", len(roots))
	}
	// 目录优先、名称排序：src 为目录排最前；"docs/" 占位条目按文件排序在 README.md 之后。
	if !roots[0].dir || roots[0].name != "src" || roots[1].dir || roots[1].name != "README.md" || roots[2].name != "docs/" {
		t.Fatalf("roots order unexpected: %+v %+v %+v", roots[0], roots[1], roots[2])
	}
	if len(rows) != 5 { // src dir + 2 files + README.md + docs/ placeholder = 5
		t.Fatalf("rows = %d, want 5", len(rows))
	}
	// 折叠 src 后只剩 roots 行。
	_, collapsed := buildFileTreeDefault(files, map[string]bool{"src": false}, false)
	if len(collapsed) != 3 {
		t.Fatalf("collapsed rows = %d, want 3", len(collapsed))
	}
}

func TestSectionTitleAndRefOrder(t *testing.T) {
	if got := sectionTitle("branches", 2); got != "LOCAL (2)" {
		t.Fatalf("sectionTitle branches = %q", got)
	}
	if got := sectionTitle("remote", 0); got != "REMOTE" {
		t.Fatalf("sectionTitle remote = %q", got)
	}
	if refOrder(git.RefLocal) != 0 || refOrder(git.RefRemote) != 1 || refOrder(git.RefTag) != 2 || refOrder(git.RefStash) != 3 {
		t.Fatal("refOrder ordering changed")
	}
	if refOrder("unknown") != 4 {
		t.Fatal("unknown ref order should be 4")
	}
}

func TestCleanProjectPath(t *testing.T) {
	if got := cleanProjectPath(""); got != "" {
		t.Fatalf("cleanProjectPath empty = %q", got)
	}
	if got := cleanProjectPath("   "); got != "" {
		t.Fatalf("cleanProjectPath blank = %q", got)
	}
	dir := t.TempDir()
	want := filepath.Clean(dir)
	if got := cleanProjectPath("  " + dir + "  "); got != want {
		t.Fatalf("cleanProjectPath dir = %q, want %q", got, want)
	}
	// 远程规格不应被本地化为绝对路径。
	remote := "ssh://user@example.com/repo"
	if got := cleanProjectPath(remote); got != remote {
		t.Fatalf("cleanProjectPath remote = %q, want %q", got, remote)
	}
}
