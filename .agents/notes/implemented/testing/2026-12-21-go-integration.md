# Agent Note: 用 Go 验证实际交付的启动器

Status: implemented

## Problem

真实 Maven 测试原来额外依赖 Python。若改用开发机的 Maven 仓库直接跑，测试安装的旧版依赖会污染后续构建。

## Decision

`TestGoLauncher` 用 Go 标准库调用真实进程。CI 用 `WINC_TEST_BINARY` 指定待上传的程序，本地未指定时临时构建。每次使用临时 Maven 仓库，`WINC_TEST_SEED_REPO` 只提供副本来源。相对路径从仓库根目录解析。`WINC_TEST_OFFLINE=1` 同时约束预安装和启动器构建。

## Alternatives considered

保留 Python 脚本可以复用现有断言，但仍需第二套测试入口。直接调用 Go 函数调试方便，却无法验证实际产物的版本和跨进程参数。

## Consequences

`go test ./...` 不要求 JDK 或 Maven。运行 `go test -tags=integration -count=1 -timeout 10m ./tests/...` 可验证应用使用源码 `NEW` 而已安装的 `OLD` 类未被改写。离线运行需要完整且与 Maven 配置匹配的缓存，并为副本预留磁盘空间。
