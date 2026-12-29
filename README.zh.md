# gitc — 终端里的 Git 工作台

[English](README.md) · [**简体中文**](README.zh.md) · [官网](https://ssk-wh.github.io/gitc/zh/)

[![Release](https://img.shields.io/github/v/release/ssk-wh/gitc?display_name=tag&sort=semver)](https://github.com/ssk-wh/gitc/releases)
[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Windows%20%7C%20macOS%20%7C%20Linux-4B5563)](#)
[![Single binary](https://img.shields.io/badge/single%20binary-no%20runtime-2EA043)](#)
[![License](https://img.shields.io/badge/License-MITNC-4B5563)](LICENSE)

`gitc` 是一款终端交互式 Git 客户端：在仓库目录执行 `gitc`，即进入全屏工作台。左侧管理项目、分支与提交信息，右侧查看提交图、文件差异和命令历史；键盘和鼠标都能操作，危险操作会二次确认。

## 为什么是 gitc

- **快**：Go 单二进制，流式加载提交历史；1 万提交仓库首帧 < 50ms。
- **好用**：右键菜单浮在当前界面之上，hover/点击都顺手；分支持久着色、当天提交、HEAD 和工作树状态一眼可见。
- **专注**：命令历史只记录你主动触发的操作；所有耗时 Git 调用异步执行，界面不阻塞。
- **跨平台**：Windows / macOS / Linux，只依赖系统 `git`（>= 2.20），不需要 Node、Python 或数据库。

## 界面预览

![gitc 主界面](docs/images/gitc-main.png)

提交右键菜单、行内搜索、提交详情与复制提示：

![gitc 交互演示](docs/images/gitc-demo.gif)

## 功能亮点

- **分支概览**：本地/远程分支、tag、stash 分区展示；当前分支、上游与同步状态清晰可见。
- **提交图**：按提交时间排序 + 多 lane 图布局，分支按最近提交时间分配 20 种颜色。
- **项目与 worktree**：一个工作区管理多个项目；每个项目的 worktree 以树形列出，可切换、新建、锁定、prune 或在文件管理器中打开。
- **远程仓库（SSH）**：输入 `user@host` 即可连接远程机器，免密优先，需要时输入密码；用键盘或鼠标浏览远端目录并选择仓库，所有 Git 操作都在远端执行。
- **文件工作区**：未提交变更按文件树展示，支持暂存、取消暂存、丢弃单个/目录/全部改动，以及加入 `.gitignore`。
- **提交操作**：详情、检出、创建分支、打 tag、cherry-pick、revert、reset、stash、push/pull/fetch。
- **多选合并**：`Ctrl` 多选连续提交后可 squash，并自动汇总所有选中提交的完整信息。
- **命令透传**：按 `:` 固定带 `git ` 前缀输入任意 Git 命令。
- **命令日志**：`L` 查看每次操作的原始命令和输出；成功/失败/执行中状态一目了然。
- **历史搜索**：`/` 行内实时过滤，`Enter` 搜索完整历史。
- **主题**：内置 7 套主题，支持自定义语义色；布局分隔线可拖动并持久化。
- **安全与整洁**：敏感信息脱敏；破坏性操作必须确认；外部变更自动刷新。

## 安装

### 一条命令安装（推荐）

Linux / macOS：

```bash
curl -fsSL https://ssk-wh.github.io/gitc/install | bash
```

Windows（PowerShell）：

```powershell
irm https://ssk-wh.github.io/gitc/install.ps1 | iex
```

安装脚本会从 GitHub Releases 下载对应平台安装包，强制校验 SHA256，并写入 PATH。可用 `GITC_VERSION` 指定版本；默认仅直连 GitHub，只有显式设置 `GITC_MIRROR` 时才会在直连失败后尝试镜像。

Release 页面提供各平台的**安装包**：

- Windows：`gitc-{版本}-windows-{amd64,arm64}.exe`，**双击安装**（自包含安装器：内置 gitc、写入用户 PATH，装完即可在 PowerShell 运行 `gitc`）；
- Linux：`gitc-{版本}-linux-{amd64,arm64}.deb`，用 `sudo dpkg -i` 或软件商店安装（一键安装脚本会下载 deb 并解出二进制）；
- macOS：`gitc-{版本}-darwin-{amd64,arm64}.pkg`，双击安装到 `/usr/local/bin`（一键安装脚本会下载 pkg 并解出二进制）。

> 所有产物文件名都带版本号。Release 只提供安装包：Windows 自包含 exe、Linux deb、macOS pkg。安装脚本与 `gitc --update` 都会下载对应安装包并解出其中的 gitc 二进制。

> **注意**：`GITC_MIRROR` 指向的是第三方镜像，第三方镜像非可信来源，可能篡改下载内容，请您注意风险。gitc 默认直连 GitHub，不经过任何第三方；不要轻易设置 `GITC_MIRROR`。

### 其他方式

```bash
go install github.com/ssk-wh/gitc@latest   # 需要 Go 1.27+
```

或本地构建：

```powershell
build/build.ps1     # Windows
```

```bash
build/build.sh      # macOS / Linux
```

本地构建脚本不压缩二进制；GitHub Actions 发布流水线会使用 UPX 压缩发布产物（约 3 MB）。

每次推送 `v*` tag，GitHub Actions 的独立 test job 会先运行 `go vet` / `go test`，再构建 Windows / macOS / Linux（amd64 + arm64）并发布到 Releases。

## 快速开始

```bash
cd /path/to/repo
gitc

gitc -C /path/to/repo  # 指定仓库
gitc --lang zh         # 中文界面（默认跟随系统语言）
gitc --lang en         # English UI
gitc --theme ocean     # default / light / ocean / forest / fire / rose / high-contrast
gitc --update          # 检测最新 Release 并自动更新（安装到系统目录时可能需要 sudo）
gitc --check           # headless：输出仓库摘要后退出，适合 CI/脚本
gitc --version
```

## 界面说明

lazygit 风格工作台：每个区域有完整边框，右上角显示标题，右下角显示 `x of y` 计数，焦点区域边框为绿色。

- 左侧：项目、分支、提交信息；右侧：提交、工作区文件、内容、命令日志。
- 顶部项目区支持多项目切换；添加项目会持久化到当前仓库的 `.gitc-workspace`。
- 底部通知区显示操作结果、命令进度和小技巧；小技巧每次启动随机展示一次。
- 提交行支持分支/远程/HEAD/tag 徽标；同名本地和远程分支合并为 `master|origin`。
- 提交详情页支持滚动、右键双击返回。
- 外部 Git 变化每 3 秒检查一次；worktree 列表约 15 秒刷新一次。
- 启动后自动检查新版本，底部显示可升级徽标。
- 在非 Git 目录启动时自动回到上次使用的项目；只把「当前目录本身」识别为仓库，不会向上把父级仓库当成当前项目（子目录会提示不是仓库根目录）。

## 远程仓库（SSH）

在项目区右键菜单或命令面板（`Ctrl+P` → “添加远程项目”）选择“添加远程项目（SSH）…”，输入 `user@host`（也可以直接输入 `user@host:/path` 跳过浏览）。

- 优先使用本机已有的 SSH 密钥 / ssh-agent 免密登录；失败时弹出密码框，密码只保存在当前进程内存中，不写盘、不写入日志。
- 登录成功后展示远端目录列表：`↑↓` 选择、`Enter` 进入、`←` 上级、`s` 选择当前目录，也支持鼠标点击；选中的目录若在某个 Git 仓库内，会自动使用该仓库根目录。
- 项目以 `host:仓库名` 展示；提交图、分支、工作区改动、push/pull/stash 等操作都通过 `ssh` 在远端执行，本地不会克隆代码。
- 支持 Linux/macOS 与 Windows 远端；Windows 远端需要安装 Git for Windows（在 PATH 中或装在默认目录），没有 git 时会给出明确提示。
- 远程项目不提供 worktree 与“在文件管理器中打开”等本地路径功能。
- 首次连接会自动记录主机密钥（`StrictHostKeyChecking=accept-new`），之后仍会校验；密码认证需要远端 `sshd` 允许密码登录，且本机 OpenSSH ≥ 8.4。

也可以直接从命令行打开远程仓库（需已配置免密）：

```bash
gitc -C git@example.com:/srv/repo
```

## 键位

| 键 | 行为 |
|----|------|
| `↑/↓` | 当前区选择/滚动 |
| `PgUp/PgDn`、`Ctrl+U/D` | 翻页；内容区整页滚动 |
| `Home/End`、`g/G` | 首尾 |
| `Tab` / `Shift+Tab` / `←` `→` | 七区循环：项目 → 分支 → 提交信息 → 提交 → 文件 → 内容 → 命令历史 |
| `Alt+方向键` | 按空间位置切换区域 |
| `Enter` | 分支检出 / 提交详情 / 文件聚焦内容区 |
| `Space` | 工作区文件区：暂存或取消暂存；目录：展开/折叠 |
| `Ctrl+P` | 命令面板：搜索并执行所有操作 |
| `c` / `A` | 提交 / amend（多行信息，`Ctrl+S` 提交） |
| `a` / `u` | 全部暂存 / 全部取消暂存 |
| `D` | 工作区文件区：丢弃全部未提交改动（二次确认） |
| `f` / `F` | fetch / fetch --prune |
| `p` / `P` | pull / push（无上游时引导设置） |
| `z` / `Z` | stash / 跳到 stash 分组 |
| `v` | 选择提交视图的分支（或右键 COMMITS 标题） |
| `b` 或鼠标右键 | 上下文菜单：分支/分组/提交/文件/未提交改动/命令历史 |
| `C` / `V` / `X` | cherry-pick / revert / reset（soft/mixed/hard） |
| `t` / `y` | 打标签 / 复制 sha 与提交信息 |
| `m` / `B` | 分支区：合并到当前 / 当前 rebase 到所选 |
| `d` / `r` / `n` | 分支区：删除 / 重命名 / 新建；工作区文件区：丢弃所选 |
| `o` | 分支区 stash：pop |
| `-` / `+` | 折叠 / 展开当前分组 |
| `M` | 冲突态 continue / abort |
| `/` | 行内搜索：实时过滤 hash/提交信息，`Enter` 搜全部历史 |
| `:` | 运行 git 命令（交互式命令请在终端执行） |
| `T` | 切换主题 |
| `F5` / `R` / `L` / `?` | 刷新 / 命令输出日志 / 帮助 |
| 右键双击 / 鼠标侧键 | 从提交/文件 diff 详情页返回 |
| `q` / `Ctrl+C` | 退出 |

## 设计要点

- **流式加载**：单个 `git log` 进程按提交时间流式读取；首批 200 条立即出图，后台续传并增量布局。
- **分支着色**：按分支最近提交时间分配颜色，本地与远端同名分支同色；多源 BFS 为提交继承最近分支颜色。
- **异步与取消**：变更操作在 goroutine 中执行，互斥避免 `index.lock` 冲突；`Esc` 可取消进行中的操作。
- **安全**：删除分支、丢弃改动、`reset --hard`、stash drop 等必须确认；外部文本剥离控制字符；日志和错误中的凭据自动脱敏。
- **性能**：只渲染可视行；图布局 O(n·lane) 增量算法；5 万提交约 20ms，单帧 < 1ms。
- **配置**：`os.UserConfigDir()/gitc/config.json` 保存主题、语义色、分栏尺寸。

## 开发

```bash
go test ./...            # 单元 + 集成测试（真实临时仓库）
go vet ./...
CGO_ENABLED=1 go test -race ./...   # 竞态检测（需要 gcc，如 WinLibs/MSYS2）
go test -bench . -benchmem ./internal/graph
```

目录：`internal/git`（Git 访问层）、`internal/graph`（图布局）、`internal/ui`（Bubble Tea 界面）、`internal/config`、`internal/clipboard`、`internal/sanitize`、`internal/i18n`、`internal/update`、`internal/workspace`。

## 反馈与贡献

- 问题反馈：[GitHub Issues](https://github.com/ssk-wh/gitc/issues)
- 发布版本：[GitHub Releases](https://github.com/ssk-wh/gitc/releases)
- 欢迎提交 Issue、PR 或使用建议；提交前请先运行 `go vet ./...` 和 `go test ./...`。

---

如果 gitc 对你有帮助，欢迎点一个 Star ⭐。
