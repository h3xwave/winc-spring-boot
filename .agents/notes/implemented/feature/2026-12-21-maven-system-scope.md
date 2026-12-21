# Agent Note: Maven 直启加载 system 依赖

Status: implemented

## Problem

本地 JDBC 驱动声明为 `system` 时，Maven 能编译，直启却找不到驱动：`runtime` 类路径不含 `system`。

## Decision

Reactor 仍导出 `runtime`。原有的输出目录查询用同一组 Profile，对选中模块执行 `-f … -N help:evaluate -Dexpression=project`。只读有效模型的输出目录和顶层 `dependencies`，把 `systemPath` 追加到类路径。完整模型可能含凭据，只写入本次启动的私有临时目录，读完即删除。

## Alternatives considered

直接读 POM 省去模型导出，却无法可靠处理继承和 Profile。一次 Reactor 内逐模块导出完整模型可以少启动一次 Maven，但会把敏感信息写进其他模块，构建中断时可能残留。改用 `compile` 过滤则会混入 `provided`，并丢失纯运行期依赖。

## Consequences

仍调用两次 Maven，第二次解析的 XML 多于单个目录名。不会聚合仅在兄弟模块声明的本地驱动。Windows、Ubuntu 矩阵单独执行 `go test -v -tags=integration -count=1 -run '^TestSystemScope$' ./cmd/...`，在隔离仓库以真实 JAR 验证含空格路径、Profile 开关、空模块和依赖范围。仅测试 `./tests/...` 不会执行此用例。
