# gitc 架构说明

## 总览

`gitc` 是单二进制终端应用，基于 Bubble Tea（Elm 架构：Model / Update / View）+ lipgloss 渲染。

```
main.go ──► internal/ui (Bubble Tea Model/View/Update)
                │
                ├── internal/git        Git 命令封装（本地/远程/工作区/进度）
                ├── internal/graph      提交图布局
                ├── internal/config     配置读写
                ├── internal/workspace  多项目/工作区持久化
                ├── internal/stats      提交/分支统计
                ├── internal/sanitize   终端输出净化
                ├── internal/i18n       中英文文案
                ├── internal/platform   打开文件管理器/目录选择
                ├── internal/clipboard  剪贴板
                └── internal/update     版本检查与自更新
```

依赖方向单向：`ui` 依赖各领域包；领域包不反向依赖 `ui`。`internal/git` 只依赖系统 `git` CLI，不引入 CGO。

## internal/ui 文件组织

| 文件前缀 | 内容 |
|---|---|
| `model*.go` | 状态结构（`App`、面板、选择、布局）与纯状态辅助函数 |
| `update.go` + `update_*.go` | `Update` 入口与消息分发；`update_handlers_*.go` 按领域处理消息（state / refresh / content / remote）；`update_keys.go`、`update_nav.go`、`update_actions.go`、`update_modal.go`、`update_mouse*.go`、`update_layout.go` 为各类输入与交互 |
| `view.go` + `view_*.go` | 纯渲染：顶栏/面板/提交图/抽屉/浮层/模态框/底部提示；`view_util.go` 为文本宽度与滚动条工具 |
| `commands*.go` | 异步命令构造（刷新/搜索/复制/工作区/项目切换/diff 加载）与提示框 |
| `menus*.go` | 上下文菜单项构造（分支/提交/文件/项目/表头） |
| `remote*.go` | 远程仓库连接、目录浏览与凭据会话 |
| 其他 | `theme*.go`/`palette.go`/`styles*.go` 主题配色；`panes.go`/`hunks.go`/`undo.go` 等交互辅助 |

## 消息流

1. 用户按键/鼠标 → `App.Update` → `App.update`（`internal/ui/update.go`）分发到 `update_handlers_*.go` 或输入处理文件。
2. 处理函数返回 `tea.Cmd`（不阻塞 UI），异步执行 git 操作或读取文件。
3. 结果以 `xxxMsg` 回到 `update`，更新 `App` 状态并调用 `invalidateView()`。
4. `App.View` 经 `finalizeView` 裁剪到终端尺寸后输出。

## internal/git

- `Repo` 封装一个仓库路径；`Service` 接口供 UI 调用（便于测试替身）。
- `ops*.go`：分支/提交/重置/标签/暂存/工作区/补丁/stash/远端操作；路径参数统一用 `:(literal)` 防止特殊字符被 git 解释。
- `remote*.go`：通过 `ssh` 执行远端 git 命令（Windows/macOS/Linux 兼容的引号与编码处理）。
- 所有执行都接受 `context.Context`；进度型操作通过回调输出。

## 扩展指引

- 新 UI 交互：在对应的 `update_*` 文件加分支；纯逻辑放 `model*` 或新增文件，不堆回 `update.go`。
- 新渲染：放 `view_*.go`，保持函数无副作用；统一用 `strWidth`/`truncate`/`padRight` 处理宽字符。
- 新 git 操作：放 `internal/git/ops*.go`，补 `ops_test.go` 风格的真实仓库测试（`newTestRepo` 辅助）。
- 新消息类型：在 `internal/ui/commands*.go` 定义 `xxxMsg` 并在 `update_handlers_*.go` 处理。
