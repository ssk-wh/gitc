package ui

import (
	"testing"

	"github.com/ssk-wh/gitc/internal/i18n"
)

// 远程 SSH 规范不能被当成 Windows/Unix 本地路径改写。
func TestCleanProjectPathKeepsRemoteSpec(t *testing.T) {
	const spec = "git@host:/srv/repo"
	if got := cleanProjectPath(spec); got != spec {
		t.Fatalf("cleanProjectPath(%q) = %q", spec, got)
	}
}

func TestProjectNameRemote(t *testing.T) {
	if got := projectName("git@host:/srv/repo"); got != "git@host:repo" {
		t.Fatalf("projectName = %q", got)
	}
}

// 添加远程项目后应出现在项目列表中，并保留当前项目。
func TestAddRemoteProjectEntry(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	cur := a.currentProjectPath
	a.addRemoteProject("git@host:/srv/repo")
	idx := a.projectIndex("git@host:/srv/repo")
	if idx < 0 {
		t.Fatalf("远程项目未加入列表: %+v", a.projects)
	}
	if a.projects[idx].Name != "git@host:repo" {
		t.Fatalf("项目名 = %q", a.projects[idx].Name)
	}
	if a.projectIndex(cur) < 0 {
		t.Fatalf("当前项目丢失: %q", cur)
	}
}

// 远程项目不能写本地 .gitc-workspace，saveWorkspace 应直接跳过。
func TestSaveWorkspaceSkipsRemote(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.currentProjectPath = "git@host:/srv/repo"
	a.saveWorkspace() // 不 panic、不创建本地目录即通过
}

// 项目菜单必须提供远程项目入口。
func TestProjectMenuHasRemoteEntry(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.openProjectMenu(-1)
	if a.modal == nil || a.modal.kind != modalChoice {
		t.Fatal("项目菜单未打开")
	}
	found := false
	for _, c := range a.modal.choices {
		if c.label == "添加远程项目（SSH）…" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少远程项目入口: %+v", a.modal.choices)
	}
}
