# 维护与发布说明

## 本地验证

```bash
gofmt -l main.go internal cmd            # 应无输出（仅改动文件）
go vet -tags nethttpomithttp2 ./...
GOEXPERIMENT=nojsonv2 go test -tags nethttpomithttp2 ./... -count=1
```

测试分三类：纯函数单测（`internal/ui`、`internal/graph`、`internal/stats` 等）、真实临时仓库集成测试（`internal/git`、`internal/ui/app_test.go` 等，需要系统 `git`）、跨平台构建约束（`//go:build`）。

## 依赖管理

- 运行时依赖仅系统 `git` >= 2.20；Go 依赖在 `go.mod` / `go.sum` 锁定。
- 升级策略：`.github/dependabot.yml` 每周检查 Go modules 与 GitHub Actions 依赖并开 PR；合并前必须跑全量测试（Windows/macOS/Linux CI）。
- 不引入 CGO 与新的运行时依赖。

## 发布

- 版本由 git tag（`vX.Y.Z`）驱动；`build/build.ps1`（Windows）与 `build/build.sh`（macOS/Linux）生成二进制，`.github/workflows/release.yml` 负责三平台打包。
- 本文件不替代发布流程文档；改动构建脚本时同步检查 `install.sh` / `install.ps1` 与 `internal/update` 的资产命名规则。

## 维护约定

- 大文件拆分与重构只做等价移动；行为变更单独提交并补测试。
- 目录职责见 `docs/ARCHITECTURE.md`；提交前按 `AGENTS.md` 的验证清单执行。
- 已知边界：UI 层仍直接调用 `internal/git` 包（A1 耦合项），后续如引入 `git.Service` 接口收敛边界，需同步调整测试替身。
