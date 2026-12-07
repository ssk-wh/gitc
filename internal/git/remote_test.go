package git

import (
	"context"
	"strings"
	"testing"
)

func TestParseRemoteSpec(t *testing.T) {
	valid := map[string][2]string{
		"git@192.168.1.10:/srv/repo": {"git@192.168.1.10", "/srv/repo"},
		"ssh://git@host/home/git/repo": {"git@host", "/home/git/repo"},
		"root@host:/opt/app":           {"root@host", "/opt/app"},
	}
	for spec, want := range valid {
		host, path, ok := ParseRemoteSpec(spec)
		if !ok || host != want[0] || path != want[1] {
			t.Errorf("ParseRemoteSpec(%q) = %q,%q,%v; want %q,%q", spec, host, path, ok, want[0], want[1])
		}
	}
	invalid := []string{"/local/path", `D:\proj`, "host:/path", "ssh://host", "git@host:", ""}
	for _, spec := range invalid {
		if _, _, ok := ParseRemoteSpec(spec); ok {
			t.Errorf("ParseRemoteSpec(%q) 应无效", spec)
		}
	}
}

func TestRemoteLabel(t *testing.T) {
	label, ok := RemoteLabel("git@host:/srv/repo")
	if !ok || label != "git@host:repo" {
		t.Fatalf("RemoteLabel = %q,%v", label, ok)
	}
}

func TestOpenLocationRemote(t *testing.T) {
	r, err := OpenLocation("git@host:/srv/repo")
	if err != nil {
		t.Fatal(err)
	}
	if r.RemoteSpec() != "git@host:/srv/repo" {
		t.Fatalf("RemoteSpec = %q", r.RemoteSpec())
	}
}

func TestRemoteCmdArgs(t *testing.T) {
	r := &Repo{Root: "/srv/repo", remoteHost: "git@host"}
	c := r.cmd(context.Background(), true, "status")
	if len(c.Args) == 0 || !strings.HasSuffix(c.Args[0], "ssh") && !strings.HasSuffix(c.Args[0], "ssh.exe") {
		t.Fatalf("应使用 ssh 执行: %v", c.Args)
	}
	joined := strings.Join(c.Args, " ")
	if !strings.Contains(joined, "git@host") {
		t.Fatalf("缺少远端主机: %v", c.Args)
	}
	remote := c.Args[len(c.Args)-1]
	for _, want := range []string{"'git' '-C' '/srv/repo'", "--no-pager", "--no-optional-locks", "'status'"} {
		if !strings.Contains(remote, want) {
			t.Errorf("远端命令缺少 %q: %s", want, remote)
		}
	}
}
