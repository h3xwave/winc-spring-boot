# Agent Note: 缺少配置时发现 Maven 入口

Status: implemented

## Problem

已有构建声明和主类的项目也要先手抄入口，容易写错模块或 Kotlin 的 JVM 类名。

## Decision

沿用[唯一项目配置](../simplification/2026-12-21-go-launcher.md)。仅当文件不存在时，按 POM 的模块树读取 Spring Boot 插件的 `mainClass` 或 `start-class`，没有声明才用标准源码目录内的 Spring Boot 入口。ID 由模块路径和全限定类名组成，启动仍须[核对源码与输出](../bug-fix/2026-12-21-go-main.md)。

## Alternatives considered

执行 Maven 能得到生效模型，但打开选择框就可能运行项目代码。递归搜所有 POM 更简单，却会列出不属于构建的示例项目。

## Consequences

发现不执行构建，也不写配置。继承、动态 profile 和非标准布局可显式配置。`go test ./...` 检查嵌套模块、声明优先、同模块消歧和坏配置不回退。
