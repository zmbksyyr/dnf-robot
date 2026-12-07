# 变更记录

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循语义化版本。
历史逐条验证记录保留在 git log 与各仓库原有文档中；需要追溯时以提交历史为准。

## [Unreleased]

### Added

- `tools/build_deploy_launcher.py`：固定资源工具版本、在临时副本构建部署器并校验成品 manifest。
- 治理基线：新增 `CONTRIBUTING.md`、`.editorconfig`，建立 `governance/cleanup` 分支与提交约定。
- `internal/foundation/envfacts`：`/root/run`、`/root/stop`、`/home/neople` 等固定路径的单一来源。
- `internal/shared.DefaultChannelNo`：频道号 3011 的唯一定义。
- 架构测试新增"生产代码不得出现 TODO/FIXME/HACK"。
<!-- governance-wave -->

### Changed

- Windows-1252 编码表改用 `x/text`；本地 `minInt/maxInt`、`findSubstring`、`containsInt` 改用内建/标准库。
- 部署器错误统一用 `%w` 包装；诊断接口的常量正则提为包级。
- `pvf_parse.go` 按套装/主题/装备/城镇/词法拆分为五个文件。
- 删除 10 个无引用导出符号；停止跟踪 `rsrc.syso`；gofmt 全仓干净。
- 文档：VM 端口表与 `config.ini` 对齐；说明默认密钥对是公开配对。

### Fixed

- 删除市场配置校验的不可达返回；CI/Release 统一验证部署器模块及 manifest 构建入口。
- `Default()` 与 `Normalize()` 的 3 处默认值漂移（自动摆摊间隔、在线补足超时、系统轮询间隔）。
- `rsa.go` 注释与实际算法（裸 RSA，无 PKCS#1 填充）一致。
