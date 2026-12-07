# 贡献指南

## 分支

- `main` 只接受评审通过的合并，**不直接提交**。
- 治理与重构在 `governance/cleanup` 上进行，按批次提交，一批一个原子提交。

## 提交信息

Conventional Commits：`type(scope): subject`

- type：`feat` / `fix` / `refactor` / `style` / `perf` / `test` / `docs` / `build` / `ci` / `chore`
- scope：受影响的包或文件域
- body 写三件事：**为什么改、影响范围、怎么验证**
- 无自动化覆盖的改动必须写：`无自动化覆盖，验证方式=...`

## 通用规则

- 不新增第三方依赖；标准库或已有依赖能解决的，不引入新包。
- 删除代码前先确认无引用（grep 全库 + 构建 + 测试）。
- 结构调整只搬代码、不改行为；每批改动后跑对应验证。
- 文档合并时在文首标注「合并自 xxx」，原文进 `docs/archive/`。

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
