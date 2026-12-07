# 治理基线（W0）

2026-12-07 · `governance/cleanup` · Windows 10 x64 19044 · Python 3.14.6 · Go 1.26.4 · zig 0.17.0

## 检查结果

| 检查 | 命令 | 结果 | 备注 |
|---|---|---|---|
| 格式 | `gofmt -l .` | **1 个文件待修** | `internal/protocol/dnf/party_dungeon_observe_bench_test.go` |
| 静态检查 | `go vet ./...` | **通过** | 无输出 |
| 单元测试 | `go test ./...` | **通过** | 全部包 ok（含 `internal/architecture` 的 AST 护栏） |
| 竞态 | `go test -race ./...` | 未运行 | 计划在 W1 接入 CI |

涉及 `scheduler` 或 `actor` 并发的改动另跑 `go test -race ./...`。
