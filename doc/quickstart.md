# 构建与启动

在仓库根目录执行，需要 Go 1.22 或更新版本。主程序与部署启动器分别构建。

## Windows

```powershell
go build -o robot.exe ./cmd/robot
.\robot.exe --config-dir D:\robot-config
```

DNF-Native 管理实例时会传入专属配置目录和宿主 profile。本机联调示例使用 API/Web `18111/18112`、游戏 `10011`。部署默认端口见 [VM 说明](vm.md)，旧夹具的位置见[历史路径](https://github.com/zmbksyyr/dnf-robot/blob/38687bb680f31ce527f4eddc44ab37811208fa10/doc/quickstart.md?plain=1#L14)。

## Linux

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o robot ./cmd/robot
./robot --config-dir /root/config
```

由 Windows 交叉构建时先设置同名环境变量，再执行 `go build`。部署与正常启动遵循 [VM 说明](vm.md)；原游戏服务端运行要点见 [Linux 说明](linux-server-recipe.md)。

## 检查

```sh
go test ./...
go vet ./...
```

真实客户端的位移、攻击和资源验收见[战斗记录](combat.md)。
