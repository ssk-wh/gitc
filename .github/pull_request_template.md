## 改动说明

<!-- 一句话说明本 PR 做了什么、为什么 -->

## 验证

- [ ] `gofmt -l` 对改动文件为空
- [ ] `go vet -tags nethttpomithttp2 ./...` 通过
- [ ] `GOEXPERIMENT=nojsonv2 go test -tags nethttpomithttp2 ./... -count=1` 通过
- [ ] 涉及 UI 交互/跨平台行为时，已在受影响平台手动验证
- [ ] 新增/修改行为已补测试

## 风险与回滚

<!-- 可能影响哪些功能？如何回滚？ -->

## 关联 issue / 截图

<!-- 可选 -->
