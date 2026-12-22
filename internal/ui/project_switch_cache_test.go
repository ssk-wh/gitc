package ui

import (
	"os/exec"
	"testing"

	"github.com/ssk-wh/gitc/internal/git"
)

// TestOpenLocalRepoCachesService 同一本地仓库重复打开应复用缓存服务，不再同步执行 git 探测。
func TestOpenLocalRepoCachesService(t *testing.T) {
	isolateConfig(t)
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	a := New(&fakeSvc{root: dir})
	svc1, err := a.openRepo(dir)
	if err != nil {
		t.Fatalf("首次打开失败: %v", err)
	}
	svc2, err := a.openRepo(dir)
	if err != nil {
		t.Fatalf("再次打开失败: %v", err)
	}
	if svc1 != svc2 {
		t.Fatalf("重复打开未命中缓存: %p != %p", svc1, svc2)
	}
}

// TestProjectCacheRestoresFilesAndContent 切回项目时恢复文件列、展开状态与内容区，
// 不重新触发文件/内容加载命令。
func TestProjectCacheRestoresFilesAndContent(t *testing.T) {
	a, _ := newFakeApp(t)
	root := a.currentPath
	a.filesOwner = "work"
	a.expanded = map[string]bool{"dir": false}
	a.setFiles([]fileEntry{
		{path: "dir/a.txt", status: "M"},
		{path: "b.txt", status: "A"},
	})
	a.fileSel = 1
	a.content = detailModel{title: "b.txt", working: true, entry: fileEntry{path: "b.txt"}, lines: []string{"+a", "+b"}}
	a.contentRawDiff = "diff --git a/b.txt b/b.txt"
	a.contentHunks = []hunkRange{{start: 1, end: 2}}
	a.hunkIdx = 1
	a.saveProjectCache()
	a.resetForProject()
	cmd, restored, reloadLog := a.restoreProjectCache(root)
	if !restored {
		t.Fatal("应命中项目缓存")
	}
	if reloadLog {
		t.Fatal("完整缓存不应重载日志")
	}
	if cmd != nil {
		t.Fatal("文件与内容已缓存时不应重新触发加载命令")
	}
	if len(a.files) != 2 || a.filesOwner != "work" || a.fileSel != 1 {
		t.Fatalf("文件列未恢复: files=%d owner=%q sel=%d", len(a.files), a.filesOwner, a.fileSel)
	}
	if a.expanded["dir"] {
		t.Fatalf("目录展开状态未恢复: %+v", a.expanded)
	}
	if a.content.title != "b.txt" || len(a.content.lines) != 2 || a.contentRawDiff == "" || a.hunkIdx != 1 {
		t.Fatalf("内容区未恢复: %+v raw=%q hunk=%d", a.content, a.contentRawDiff, a.hunkIdx)
	}
	if len(a.fileRows) == 0 {
		t.Fatal("文件树行未重建")
	}
}

// TestRefreshUnchangedSkipsLayoutRebuild 缓存恢复后的校验刷新若无变化，不应重建图布局。
func TestRefreshUnchangedSkipsLayoutRebuild(t *testing.T) {
	a, _ := newFakeApp(t)
	before := a.layout
	a.Update(refreshMsg{
		gen:     a.refreshGen,
		status:  a.status,
		refs:    a.refs,
		state:   a.state,
		stashes: a.stashes,
	})
	if a.layout != before {
		t.Fatal("数据未变化时不应重建图布局")
	}
	// 引用变化时应触发重建。
	changed := append([]git.Ref(nil), a.refs...)
	changed[0].Target = "dddddddddddd4444"
	a.Update(refreshMsg{
		gen:     a.refreshGen,
		status:  a.status,
		refs:    changed,
		state:   a.state,
		stashes: a.stashes,
	})
	if a.layout == before {
		t.Fatal("引用变化后应重建图布局")
	}
}

// TestSwitchProjectDoesNotLoadAllProjectMeta 切换项目不应每次重扫所有项目的分支/worktree。
func TestSwitchProjectDoesNotLoadAllProjectMeta(t *testing.T) {
	a, _ := newFakeApp(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	a.SetProjects([]string{dirA, dirB}, dirA)
	a.currentPath = cleanProjectPath(dirA)
	a.currentProjectPath = cleanProjectPath(dirA)
	a.svc = &fakeSvc{root: dirA, status: git.Status{Branch: "main"}}
	a.worktrees[cleanProjectPath(dirA)] = nil
	a.worktrees[cleanProjectPath(dirB)] = nil
	a.openRepo = func(p string) (git.Service, error) {
		return &fakeSvc{root: p, status: git.Status{Branch: "dev"}}, nil
	}
	// 预先加载过所有项目元数据；切换时不应再次触发全量加载命令。
	a.projectBranchesGen = 7
	a.worktreesGen = 11
	cmd := a.switchProject(a.projectIndex(cleanProjectPath(dirB)))
	if cmd == nil {
		t.Fatal("切换项目未返回命令")
	}
	if a.projectBranchesGen != 7 || a.worktreesGen != 11 {
		t.Fatalf("切换项目不应重置项目元数据加载代际: branches=%d worktrees=%d", a.projectBranchesGen, a.worktreesGen)
	}
	// 切回已访问项目也不应触发新的全量加载。
	_ = a.switchProject(a.projectIndex(cleanProjectPath(dirA)))
	if a.projectBranchesGen != 7 || a.worktreesGen != 11 {
		t.Fatalf("切回项目不应重置项目元数据加载代际: branches=%d worktrees=%d", a.projectBranchesGen, a.worktreesGen)
	}
}

// TestProjectCacheReloadsLoadingContent 缓存保存时内容仍在加载，恢复后应继续加载选中文件内容。
func TestProjectCacheReloadsLoadingContent(t *testing.T) {
	a, _ := newFakeApp(t)
	root := a.currentPath
	a.filesOwner = "c:aaaaaaaaaaaa1111"
	a.setFiles([]fileEntry{{path: "a.txt", status: "M"}})
	a.content = detailModel{loading: true, title: "a.txt"}
	a.saveProjectCache()
	a.resetForProject()
	cmd, restored, _ := a.restoreProjectCache(root)
	if !restored || cmd == nil {
		t.Fatalf("加载中的内容缓存应触发重新加载: restored=%v cmd=%v", restored, cmd)
	}
}
