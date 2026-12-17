package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ssk-wh/gitc/internal/config"
	"github.com/ssk-wh/gitc/internal/git"
	"github.com/ssk-wh/gitc/internal/i18n"
	"github.com/ssk-wh/gitc/internal/stats"
	"github.com/ssk-wh/gitc/internal/ui"
	"github.com/ssk-wh/gitc/internal/update"
	"github.com/ssk-wh/gitc/internal/workspace"
)

// version 由 release 构建通过 -ldflags "-X main.version=vX.Y.Z" 注入；
// 本地构建为空，界面不显示版本号。
var version = ""

func displayVersion() string {
	if version == "" {
		return "dev"
	}
	return version
}

func main() {
	// 作为 ssh 的 SSH_ASKPASS 助手被调用时，直接输出内存中的密码。
	// OpenSSH 会把提示语作为第一个参数传入，因此只认环境变量标记。
	if os.Getenv("GITC_SSH_ASKPASS") == "1" {
		fmt.Print(os.Getenv("GITC_SSH_PASSWORD"))
		return
	}

	dir := flag.String("C", ".", "仓库目录")
	lang := flag.String("lang", "", "界面语言（zh/en）")
	theme := flag.String("theme", "", "主题：default/light/high-contrast")
	showVersion := flag.Bool("version", false, "显示版本")
	doUpdate := flag.Bool("update", false, "检测并安装最新版本")
	check := flag.Bool("check", false, "输出仓库摘要后退出（headless）")
	showStats := flag.Bool("stats", false, "显示本地使用统计（不上传）")
	exportStats := flag.Bool("export-stats", false, "导出本地统计 JSON（脱敏）")
	flag.Usage = usage
	flag.Parse()
	userCfg := config.Load()

	if *showVersion {
		fmt.Println("gitc", displayVersion())
		return
	}
	i18n.Set(i18n.Detect())
	if *doUpdate {
		err := update.Run(context.Background(), update.Options{
			Repo:    os.Getenv("GITC_REPO"),
			Mirror:  os.Getenv("GITC_MIRROR"),
			Current: version,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "gitc:", err)
			fmt.Fprintln(os.Stderr, update.MirrorHint())
			os.Exit(1)
		}
		return
	}
	cfgLang := userCfg.Lang
	if *lang != "" {
		i18n.Set(*lang)
		if userCfg.Lang != *lang {
			userCfg.Lang = *lang
			_ = config.Save(userCfg)
		}
	} else if cfgLang != "" {
		i18n.Set(cfgLang)
	}

	if *showStats || *exportStats {
		sum := stats.Summarize(stats.Load())
		if *exportStats {
			b, err := json.MarshalIndent(sum, "", "  ")
			if err != nil {
				fmt.Fprintln(os.Stderr, "gitc:", err)
				os.Exit(1)
			}
			fmt.Println(string(b))
			return
		}
		printStats(sum)
		return
	}

	// -C 支持本地路径和 ssh 规范（user@host:/path）。
	// 未显式指定 -C 且当前目录不是仓库时，回退到上次使用的项目。
	repo, err := openStartupRepo(*dir, *check, userCfg.LastProject)
	if err != nil {
		// 只有真正的“不是 git 仓库”才进入初始化引导；
		// 版本过低、缺少 git、权限问题等直接展示原因，避免误导。
		if *check || git.IsRemoteSpec(*dir) || !git.IsNotRepoError(err) {
			fmt.Fprintln(os.Stderr, "gitc:", err)
			os.Exit(2)
		}
		reason := ""
		if errors.Is(err, git.ErrNotRepoRoot) {
			reason = i18n.S(
				"该目录位于某个 Git 仓库的子目录中，gitc 只支持从仓库根目录启动",
				"this directory is inside a Git repository; gitc must start from the repository root")
		}
		runOnboarding(*dir, reason)
		return
	}
	// 记录最近使用的项目，供下次在非仓库目录启动时恢复。
	if spec := repo.RemoteSpec(); spec != "" {
		userCfg.LastProject = spec
	} else {
		userCfg.LastProject = repo.RootPath()
	}
	_ = config.Save(userCfg)
	if *check {
		runCheck(repo)
		return
	}
	if fi, err := os.Stdout.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		fmt.Fprintln(os.Stderr, i18n.S(
			"gitc 需要在交互式终端中运行；无终端环境可用 gitc --check",
			"gitc needs an interactive terminal; use gitc --check in non-TTY environments"))
		os.Exit(2)
	}

	ui.SetVersion(version)
	app := ui.New(repo)
	repo.SetCommandHook(app.LogCommand)
	if *theme != "" {
		userCfg.Theme = *theme
	}
	app.SetConfig(userCfg)
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseAllMotion())
	go func() {
		for m := range app.Msgs() {
			p.Send(m)
		}
	}()
	defer func() {
		if r := recover(); r != nil {
			p.Kill()
			fmt.Fprintf(os.Stderr, "gitc 崩溃: %v\n", r)
			os.Exit(1)
		}
	}()
	_, runErr := p.Run()
	app.CloseSessions()
	if runErr != nil {
		fmt.Fprintln(os.Stderr, "gitc:", runErr)
		os.Exit(1)
	}
}

// openStartupRepo 决定启动时打开哪个项目：
//   - 当前目录是 Git 仓库根 → 打开该仓库；
//   - 当前目录不是 Git 仓库（含父级仓库的子目录，不向上发现）→ 打开上次使用的本地项目
//     （连同该项目保存的项目列表）；
//   - 首次使用且不在 Git 仓库内（没有可用的上次项目）→ 返回非仓库错误，进入初始化引导。
//
// strict 为 true（--check 等非交互场景）时不回退，直接返回非仓库错误。
func openStartupRepo(dir string, strict bool, last string) (*git.Repo, error) {
	repo, err := git.OpenLocation(dir)
	if err == nil {
		return repo, nil
	}
	if !git.IsNotRepoError(err) || strict {
		return nil, err
	}
	// 目录必须真实存在：显式传入不存在的路径时报错，而不是回退。
	if !git.IsRemoteSpec(dir) {
		if fi, statErr := os.Stat(dir); statErr != nil || !fi.IsDir() {
			return nil, err
		}
	}
	// 远程项目需要当次输入密码（不落盘），无法静默恢复，仍按首次使用处理。
	if last == "" || git.IsRemoteSpec(last) {
		return nil, err
	}
	// 上次项目就是当前目录时不必重复尝试。
	if absDir, e := filepath.Abs(dir); e == nil {
		if absLast, e2 := filepath.Abs(last); e2 == nil && absDir == absLast {
			return nil, err
		}
	}
	target := resolveFallbackTarget(last)
	if r2, err2 := git.OpenLocation(target); err2 == nil {
		return r2, nil
	}
	if target != last {
		if r2, err2 := git.OpenLocation(last); err2 == nil {
			return r2, nil
		}
	}
	return nil, err
}

// resolveFallbackTarget 在非仓库目录启动回退到上次项目时，优先使用该项目
// .gitc-workspace 记录的上次选中项目/worktree（尤其 worktree 行），使启动后
// 当前仓库就是退出前正在看的项目/worktree；记录缺失或失效时回退到 last。
func resolveFallbackTarget(last string) string {
	if last == "" || git.IsRemoteSpec(last) {
		return last
	}
	ws, err := workspace.Load(last)
	if err != nil {
		return last
	}
	target := strings.TrimSpace(ws.LastWorktree)
	if target == "" {
		target = strings.TrimSpace(ws.LastProject)
	}
	if target == "" || git.IsRemoteSpec(target) {
		return last
	}
	if abs, e := filepath.Abs(target); e == nil {
		target = abs
	}
	if fi, e := os.Stat(target); e != nil || !fi.IsDir() {
		return last
	}
	return target
}

// runOnboarding 在非 Git 仓库目录提供 git init 引导。
func runOnboarding(dir, reason string) {
	m := ui.NewOnboarding(dir, func(d string) error {
		out, err := exec.Command("git", "-C", d, "init").CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %w", strings.TrimSpace(string(out)), err)
		}
		return nil
	})
	m.SetReason(reason)
	final, err := tea.NewProgram(m).Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "gitc:", err)
		os.Exit(1)
	}
	if o, ok := final.(ui.Onboarding); ok && o.Done() {
		fmt.Println(i18n.S("已初始化仓库，请重新运行 gitc", "repository initialized; run gitc again"))
	}
}

// printStats 输出本地统计摘要（仅本机，不上传）。
func printStats(s stats.Summary) {
	fmt.Println(i18n.S("gitc 本地使用统计（仅本机，不上传）", "gitc local usage stats (local only, never uploaded)"))
	if s.Total == 0 {
		fmt.Println(i18n.S("暂无记录", "no events yet"))
		return
	}
	fmt.Printf("%s: %s\n", i18n.S("记录时间", "since"), s.First.Format("2006-01-02"))
	fmt.Printf("%s: %d\n", i18n.S("事件总数", "total events"), s.Total)
	for _, n := range s.Names() {
		fmt.Printf("  %-14s %6d  %s\n", n, s.Counts[n], s.Last[n].Format("2006-01-02 15:04"))
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `gitc %s — 终端交互式 Git 客户端

用法: gitc [选项]

选项:
  -C <dir>       指定仓库目录（默认当前目录）
  --lang <l>     界面语言：zh / en（默认跟随 LANG）
  --theme <名>   主题：default / light / ocean / forest / fire / rose / high-contrast（覆盖配置）
  --check        输出仓库摘要后退出（供 CI/脚本使用）
  --stats        显示本地使用统计（仅本机、不上传）
  --export-stats 导出本地统计 JSON（脱敏，可自愿附到 issue）
  --update       检测并安装最新版本
  --version      显示版本

环境变量:
  GITC_MIRROR    更新镜像前缀（默认直连 GitHub）
                 提示：第三方镜像非可信来源，可能篡改下载内容，请您注意风险
`, displayVersion())
}

// runCheck 输出仓库摘要，便于无终端环境验证。
func runCheck(repo *git.Repo) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := repo.Status(ctx, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gitc:", err)
		os.Exit(2)
	}
	refs, _ := repo.Refs(ctx)
	count := "?"
	if out, err := repo.RunGitArgs(ctx, []string{"rev-list", "--count", "--all"}); err == nil {
		count = strings.TrimSpace(out)
	}
	branch := st.Branch
	if st.Detached {
		branch = "(detached)"
	}
	fmt.Printf("repo:     %s (%s)\n", repo.Name(), repo.Root)
	fmt.Printf("branch:   %s", branch)
	if st.Upstream != "" {
		fmt.Printf(" -> %s", st.Upstream)
	}
	if st.Ahead > 0 || st.Behind > 0 {
		fmt.Printf(" (ahead %d, behind %d)", st.Ahead, st.Behind)
	}
	fmt.Println()
	fmt.Printf("refs:     %d\n", len(refs))
	fmt.Printf("commits:  %s\n", count)
	fmt.Printf("changes:  %d (staged %d, unstaged %d, untracked %d)\n", st.Total(), len(st.Staged), len(st.Unstaged), len(st.Untracked))
}
