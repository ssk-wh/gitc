package git

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseRemoteSpec(t *testing.T) {
	valid := map[string][2]string{
		"git@192.168.1.10:/srv/repo":   {"git@192.168.1.10", "/srv/repo"},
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
	label, ok = RemoteLabel(`git@host:C:\Users\u\code\repo`)
	if !ok || label != "git@host:repo" {
		t.Fatalf("Windows RemoteLabel = %q,%v", label, ok)
	}
}

func TestParseWindowsRemoteSpec(t *testing.T) {
	host, p, ok := ParseRemoteSpec(`git@host:C:\Users\u\code\repo`)
	if !ok || host != "git@host" || p != "C:/Users/u/code/repo" {
		t.Fatalf("解析 Windows 路径 = %q,%q,%v", host, p, ok)
	}
}

func TestWindowsRemoteCommand(t *testing.T) {
	sh := RemoteShell{Windows: true, Git: `C:\Program Files\Git\cmd\git.exe`, CodePage: 936}
	cmdline := windowsGit(sh, []string{"-C", "C:/repo", "--no-pager", "log", "--format=%H"})
	if !strings.Contains(cmdline, `"C:\Program Files\Git\cmd\git.exe"`) {
		t.Fatalf("缺少 git 路径: %s", cmdline)
	}
	// 双引号内的 %H 在 cmd 中不会命中环境变量，原样传递（已实测）。
	if !strings.Contains(cmdline, `"--format=%H"`) {
		t.Fatalf("格式串被破坏: %s", cmdline)
	}
	// 非 ASCII 参数必须改走 PowerShell EncodedCommand。
	cmdline = windowsGit(sh, []string{"-C", "C:/代码/仓库", "status"})
	if !strings.Contains(cmdline, "-EncodedCommand ") {
		t.Fatalf("中文路径应走 PowerShell: %s", cmdline)
	}
}

func TestParseCodePage(t *testing.T) {
	if got := parseCodePage("Active code page: 936\n"); got != 936 {
		t.Fatalf("parseCodePage = %d", got)
	}
	if got := parseCodePage("活动代码页: 65001"); got != 65001 {
		t.Fatalf("parseCodePage = %d", got)
	}
}

func TestWindowsNoiseFiltering(t *testing.T) {
	out := "Users\r\nclose - IO is still pending on closed socket. read:8, write:0, io:0x1\r\nProgram Files\r\nD:\r\nC:\r\n"
	dirs := parseWindowsDirList(out)
	want := []string{"Program Files", "Users"}
	if len(dirs) != len(want) {
		t.Fatalf("混入噪声: %v", dirs)
	}
	for i := range want {
		if dirs[i] != want[i] {
			t.Fatalf("列表 = %v, want %v", dirs, want)
		}
	}
	if got := cleanRemoteOutput("C:/Users/pcfan\nclose - IO is still pending on closed socket\n"); got != "C:/Users/pcfan" {
		t.Fatalf("cleanRemoteOutput = %q", got)
	}
}

func TestParseWindowsDrives(t *testing.T) {
	got := parseWindowsDrives("D: \r\nC:\r\nclose - IO is still pending on closed socket\r\nC:\r\n")
	if len(got) != 2 || got[0] != "C:" || got[1] != "D:" {
		t.Fatalf("parseWindowsDrives = %v", got)
	}
}

func TestPowerShellEncoding(t *testing.T) {
	enc := encodePowerShell("Write-Output 中文")
	if enc == "" {
		t.Fatal("编码为空")
	}
	if _, err := base64.StdEncoding.DecodeString(enc); err != nil {
		t.Fatalf("base64 无效: %v", err)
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

func TestRemoteSSHArgs(t *testing.T) {
	plain := strings.Join(remoteSSHArgs("git@host", false), " ")
	if !strings.Contains(plain, "BatchMode=yes") || !strings.Contains(plain, "StrictHostKeyChecking=accept-new") {
		t.Fatalf("免密参数不正确: %s", plain)
	}
	withPw := strings.Join(remoteSSHArgs("git@host", true), " ")
	if strings.Contains(withPw, "BatchMode=yes") {
		t.Fatalf("密码模式不能启用 BatchMode: %s", withPw)
	}
	if !strings.Contains(withPw, "NumberOfPasswordPrompts=1") {
		t.Fatalf("密码模式缺少提示次数限制: %s", withPw)
	}
}

func TestRemoteEnvAskpass(t *testing.T) {
	env := strings.Join(remoteEnv([]string{"A=1"}, "secret"), " ")
	for _, want := range []string{"GITC_SSH_ASKPASS=1", "GITC_SSH_PASSWORD=secret", "SSH_ASKPASS_REQUIRE=force", "SSH_ASKPASS="} {
		if !strings.Contains(env, want) {
			t.Fatalf("环境缺少 %q: %s", want, env)
		}
	}
	if got := remoteEnv([]string{"A=1"}, ""); len(got) != 1 {
		t.Fatalf("免密时不应注入 askpass: %v", got)
	}
}

func TestRemoteCmdArgs(t *testing.T) {
	r := &Repo{Root: "/srv/repo", remoteHost: "git@host", env: nil}
	r.SetRemoteShell(RemoteShell{}) // 直接标记为 POSIX，避免测试里发起网络探测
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
