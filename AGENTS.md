# AGENTS.md — gitc 协作指令

本文件给仓库内的 AI 编码代理与新人使用。修改代码前先读本文件与 `docs/ARCHITECTURE.md`。

## 项目

`gitc` 是终端交互式 Git 客户端（Go + Bubble Tea），默认展示项目/分支/Markdown 提交详情、提交图、文件 diff 与命令历史；纯键盘或鼠标操作，破坏性操作必须二次确认。唯一运行时依赖是系统 `git`（>= 2.20）；不得引入 CGO。

## 构建、测试与检查（必须与 CI 一致）

```bash
# 构建（本机 Go 1.27+）
go build -tags nethttpomithttp2 ./...

# 静态检查
go vet -tags nethttpomithttp2 ./...

# 全量测试（CI 同款；Windows/macOS/Linux）
GOEXPERIMENT=nojsonv2 go test -tags nethttpomithttp2 ./... -count=1

# 竞态检查（Linux CI 跑以下包）
GOEXPERIMENT=nojsonv2 go test -tags nethttpomithttp2 -race ./internal/graph/ ./internal/git/ ./internal/ui/ ./internal/config/ -count=1

# 格式化
gofmt -w <changed files>
```

- `internal/git`、`internal/ui` 的测试较慢（约 2–3 分钟），改动相关文件后必须跑全量。
- 跨平台文件用 `//go:build` 约束；不要破坏 Windows/macOS/Linux 构建。

## 目录与边界

| 路径 | 职责 | 注意 |
|---|---|---|
| `main.go` | 程序入口、参数解析 | 保持薄 |
| `cmd/gitc-setup/` | 安装/引导器 | 独立 main 包 |
| `internal/ui/` | Bubble Tea 模型/视图/命令/菜单/远程面板 | 同包多文件按职责拆分；`update_handlers_*.go` 处理各类消息；`view*.go` 纯渲染；`model*.go` 状态与选择；`commands*.go` 异步命令；`menus*.go` 菜单构造 |
| `internal/git/` | Git 命令封装与远程/进度/工作区操作 | 所有 git 调用必须支持 `context` 异步执行；路径参数用 `:(literal)` 形式 |
| `internal/graph/` | 提交图布局 | 纯算法 |
| `internal/config/` `internal/stats/` `internal/workspace/` `internal/sanitize/` `internal/i18n/` `internal/platform/` `internal/clipboard/` `internal/update/` | 配置、统计、工作区、脱敏、国际化、平台适配、剪贴板、自更新 | 不反向依赖 `internal/ui` |

## 约定

- 注释、文档、提交信息用中文；提交格式 `<type>: <中文描述>`（如 `refactor: 拆分 internal/ui 大文件`）。
- 所有 git 调用异步执行，UI 永不阻塞；破坏性操作二次确认。
- 终端输入/日志输出经 `internal/sanitize` 清洗；不要直接打印未净化的 git 输出。
- 临时文件只放 `tmp/`；不要提交构建产物、截图、二进制。
- 修改行为时同步补测试：测试文件与被测文件同目录、同包（例如 `foo.go` 对应 `foo_test.go`）。
- 不引入新的第三方依赖（除已锁定版本）；依赖升级走仓库 `.github/` 下的 Dependabot 配置。

## 验证清单（提交前）

1. `gofmt -l` 对改动文件为空。
2. `go vet -tags nethttpomithttp2 ./...` 通过。
3. `go test -tags nethttpomithttp2 ./... -count=1` 通过。
4. 若改 UI 事件：确认无同步阻塞调用、无新增后台 goroutine 泄漏。
5. 提交/推送按仓库规范：本地 `master`，推送到 `origin/master`。
