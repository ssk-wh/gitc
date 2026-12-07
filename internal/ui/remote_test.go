package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ssk-wh/gitc/internal/git"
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

// 连接结果：需要密码时弹密码框；密码成功后记住密码并打开目录浏览。
func TestRemoteConnectFlow(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.handleRemoteConnect(remoteConnectMsg{host: "u@h", needPassword: true, err: errString("Permission denied (publickey)")})
	if a.modal == nil || a.modal.kind != modalInput || a.modal.input.EchoMode != textinput.EchoPassword {
		t.Fatalf("应弹出密码框: %+v", a.modal)
	}
	a.handleRemoteConnect(remoteConnectMsg{host: "u@h", password: "pw", home: "/home/u"})
	if a.remotePass["u@h"] != "pw" {
		t.Fatalf("密码未保存: %v", a.remotePass)
	}
	if a.modal == nil || a.modal.kind != modalRemoteDir || a.modal.dir != "/home/u" {
		t.Fatalf("应打开目录浏览: %+v", a.modal)
	}
}

// ssh 连接失败时，提示里应优先展示真实原因而不是 exit status。
func TestRemoteErrorText(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	err := &git.RemoteError{Host: "u@h", Output: "ssh: connect to host h port 22: Connection timed out\n", Err: errString("exit status 255")}
	a.handleRemoteConnect(remoteConnectMsg{host: "u@h", err: err})
	if !strings.Contains(a.toast, "Connection timed out") || strings.Contains(a.toast, "exit status") {
		t.Fatalf("提示文案不对: %q", a.toast)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// 远程项目不能写本地 .gitc-workspace，saveWorkspace 应直接跳过。
func TestSaveWorkspaceSkipsRemote(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.currentProjectPath = "git@host:/srv/repo"
	a.saveWorkspace() // 不 panic、不创建本地目录即通过
}

// 目录浏览弹窗应渲染路径与子目录，并支持键盘移动。
func TestRemoteDirBrowserRenderAndKeys(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.remoteGen++
	a.modal = &modal{
		kind:      modalRemoteDir,
		title:     "选择远程目录 git@host",
		host:      "git@host",
		dir:       "/home/u",
		dirs:      []string{"code", "docs"},
		hover:     -1,
		remoteGen: a.remoteGen,
	}
	a.invalidateView()
	out := a.View()
	for _, want := range []string{"选择远程目录", "/home/u", "code/", "docs/", "选择当前目录"} {
		if !strings.Contains(out, want) {
			t.Fatalf("界面缺少 %q:\n%s", want, out)
		}
	}
	a.handleRemoteDirKey(tea.KeyMsg{Type: tea.KeyDown})
	a.handleRemoteDirKey(tea.KeyMsg{Type: tea.KeyDown})
	if a.modal.sel != 2 {
		t.Fatalf("下移后 sel = %d", a.modal.sel)
	}
	a.handleRemoteDirKey(tea.KeyMsg{Type: tea.KeyUp})
	if a.modal.sel != 1 {
		t.Fatalf("上移后 sel = %d", a.modal.sel)
	}
	a.handleRemoteDirKey(tea.KeyMsg{Type: tea.KeyEsc})
	if a.modal != nil {
		t.Fatal("Esc 应关闭目录浏览")
	}
}

// 点击子目录行应进入该目录（鼠标选择）。
func TestRemoteDirMouseClick(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.remoteGen++
	a.modal = &modal{
		kind: modalRemoteDir, host: "h", dir: "/x", dirs: []string{"a", "b"},
		hover: -1, remoteGen: a.remoteGen,
	}
	a.invalidateView()
	lines := a.modalBoxLines()
	y0 := (a.height - len(lines)) / 2
	cmd := a.modalClick(tea.MouseMsg{X: a.width / 2, Y: y0 + 8, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if cmd == nil {
		t.Fatalf("点击子目录行没有触发动作（共 %d 行）", len(lines))
	}
	if a.modal.dir != "/x/a" || !a.modal.remoteLoad {
		t.Fatalf("未进入子目录: dir=%q loading=%v", a.modal.dir, a.modal.remoteLoad)
	}
}

// Windows 远端顶部显示可点击的盘符标签，Tab 可循环切换。
func TestRemoteWindowsDriveTabs(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	newModal := func() {
		a.remoteGen++
		a.modal = &modal{
			kind: modalRemoteDir, host: "h", dir: "C:/Users", dirs: []string{"pcfan"},
			isWindows: true, drives: []string{"C:", "D:"}, hover: -1, hoverDrive: -1,
			remoteGen: a.remoteGen,
		}
	}
	newModal()
	a.invalidateView()
	out := a.View()
	for _, want := range []string{"C:", "D:", "Tab 切换盘符"} {
		if !strings.Contains(out, want) {
			t.Fatalf("界面缺少 %q:\n%s", want, out)
		}
	}

	lines := a.modalBoxLines()
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	start, ok := displayColumn(ansi.Strip(lines[5]), "D:")
	if !ok {
		t.Fatalf("盘符标签行未找到 D: %q", ansi.Strip(lines[5]))
	}
	cmd := a.modalClick(tea.MouseMsg{
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
		X: x0 + start + 1, Y: y0 + 5,
	})
	if cmd == nil || a.modal.dir != "D:/" {
		t.Fatalf("点击 D: 未切换: dir=%q", a.modal.dir)
	}

	newModal()
	a.handleRemoteDirKey(tea.KeyMsg{Type: tea.KeyTab})
	if a.modal.dir != "D:/" {
		t.Fatalf("Tab 未切换盘符: %q", a.modal.dir)
	}
	a.modal.remoteLoad = false // 模拟目录加载完成
	a.handleRemoteDirKey(tea.KeyMsg{Type: tea.KeyTab})
	if a.modal.dir != "C:/" {
		t.Fatalf("Tab 循环失败: %q", a.modal.dir)
	}
}

// 点击底部“[ 选择当前目录 ]”按钮必须发起仓库校验（曾经因为先清空弹窗而无反应）。
func TestRemotePickButtonClick(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.remoteGen++
	a.modal = &modal{
		kind: modalRemoteDir, host: "h", dir: "D:/test", isWindows: true,
		drives: []string{"C:", "D:"}, hover: -1, hoverDrive: -1, remoteGen: a.remoteGen,
	}
	a.invalidateView()
	lines := a.modalBoxLines()
	boxW := 0
	for _, l := range lines {
		if w := strWidth(l); w > boxW {
			boxW = w
		}
	}
	x0 := (a.width - boxW) / 2
	y0 := (a.height - len(lines)) / 2
	// 按钮行在最后，找到 OK 文案所在行与列。
	okLabel := a.modalOKLabel()
	for i, l := range lines {
		if start, ok := displayColumn(ansi.Strip(l), okLabel); ok {
			cmd := a.modalButtonClick(tea.MouseMsg{
				Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
				X: x0 + start + 1, Y: y0 + i,
			})
			if cmd == nil {
				t.Fatalf("点击选择按钮没有发起校验（行 %d）", i)
			}
			if a.modal == nil {
				t.Fatal("校验期间目录列表被关闭")
			}
			return
		}
	}
	t.Fatalf("未找到按钮 %q", okLabel)
}

// 目录列表消息只接受当前代际，避免旧请求覆盖新目录。
func TestRemoteDirMsgStaleIgnored(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.remoteGen = 2
	a.modal = &modal{kind: modalRemoteDir, host: "h", dir: "/a", remoteGen: 2}
	a.handleRemoteDirMsg(remoteDirMsg{gen: 1, dir: "/old", dirs: []string{"x"}})
	if a.modal.dir != "/a" || len(a.modal.dirs) != 0 {
		t.Fatalf("旧代际消息不应生效: dir=%q dirs=%v", a.modal.dir, a.modal.dirs)
	}
	a.handleRemoteDirMsg(remoteDirMsg{gen: 2, dir: "/b", dirs: []string{"x", "y"}})
	if a.modal.dir != "/b" || len(a.modal.dirs) != 2 || a.modal.remoteLoad {
		t.Fatalf("新代际未生效: %+v", a.modal)
	}
}

// 密码输入框必须不回显内容。
func TestRemotePasswordPromptMasks(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.remotePasswordPrompt("git@host", "", "")
	if a.modal == nil || a.modal.kind != modalInput {
		t.Fatal("应打开密码输入框")
	}
	if a.modal.input.EchoMode != textinput.EchoPassword {
		t.Fatalf("密码未掩码: %v", a.modal.input.EchoMode)
	}
}

// Windows 远端路径的上级与子路径拼接。
func TestRemoteWindowsPaths(t *testing.T) {
	cases := map[string]string{
		"C:/":                  "C:/",
		"C:/Users":             "C:/",
		"C:/Users/u/code/repo": "C:/Users/u/code",
		"/home":                "/",
		"/home/u":              "/home",
	}
	for in, want := range cases {
		if got := remoteParent(in); got != want {
			t.Errorf("remoteParent(%q) = %q, want %q", in, got, want)
		}
	}
	if got := remoteChild("C:/", "D:"); got != "D:/" {
		t.Errorf("盘符跳转 = %q", got)
	}
	if got := remoteChild("C:/Users", "pcfan"); got != "C:/Users/pcfan" {
		t.Errorf("Windows 子路径 = %q", got)
	}
	if got := remoteChild("/home", "u"); got != "/home/u" {
		t.Errorf("POSIX 子路径 = %q", got)
	}
}

// 后台命令执行中，底部显示旋转指示；悬停时通知区显示命令。
func TestBackgroundTaskIndicator(t *testing.T) {
	i18n.Set("zh")
	a, _ := newFakeApp(t)
	a.bgStart("connect:u@h", "ssh u@h")
	a.invalidateView()
	out := a.View()
	if !strings.Contains(out, "执行中") {
		t.Fatalf("底部缺少执行中指示:\n%s", out)
	}
	if a.bgX1 <= a.bgX0 {
		t.Fatalf("指示区域未记录: %d..%d", a.bgX0, a.bgX1)
	}
	_, _ = a.Update(tea.MouseMsg{
		Action: tea.MouseActionMotion, Button: tea.MouseButtonNone,
		X: (a.bgX0 + a.bgX1) / 2, Y: a.height - 1,
	})
	if !a.bgHover {
		t.Fatal("悬停未命中执行中指示")
	}
	a.invalidateView()
	out = a.View()
	if !strings.Contains(out, "ssh u@h") {
		t.Fatalf("悬停时应显示命令:\n%s", out)
	}
	a.bgDone("connect:u@h")
	a.bgHover = false
	a.invalidateView()
	if strings.Contains(a.View(), "执行中") {
		t.Fatal("任务结束后仍显示执行中")
	}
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
