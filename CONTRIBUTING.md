# 贡献指南

治理与重构在 `governance/cleanup` 分批提交，评审通过后合并到 `main`。每个提交只处理一个改动。

提交标题用 `type(scope): subject`。type 可选 `feat`、`fix`、`refactor`、`style`、`perf`、`test`、`docs`、`build`、`ci`、`chore`。正文写明原因、范围和验证结果；无自动化覆盖时写 `无自动化覆盖，验证方式=...`。

复用标准库和已有依赖。删除代码前检查全库引用、构建和测试。结构调整保持原行为。合并文档时在文首标注来源，原文存入 `docs/archive/`。

## 提交前检查

```powershell
gofmt -l .            # 必须无输出
go vet ./...
go build ./...
go test ./...
```

涉及并发的改动（`internal/scheduler`、`internal/actor`）追加 `go test -race ./...`。

## 不动的区域

- 协议编解码字节布局：`internal/protocol/dnf/*codec*.go`、`party_*_wire.go`、`crypt/*`
- actor 状态机：`internal/actor/*`（`actor_loop.go` 的超时与 `done` 收敛路径）
- 调度器并发契约：`RobotManager` 的锁顺序、`slots` 信号量、`supervisor*`
- 内存补丁与 PVF 二进制解析：`internal/entry/webadmin/party_patch*.go`、`capability/pvf/pvf_*.go`

这些区域只允许「只增不改」：加常量、加注释、加测试，不改行为。
