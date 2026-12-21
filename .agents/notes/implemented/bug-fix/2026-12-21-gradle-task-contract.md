# Agent Note: 保留 Gradle 任务的工作目录和类路径

Status: implemented

## Problem

[按目录选择任务](../feature/2026-12-21-go-gradle.md)不能证明当前文件属于根应用。根脚本可以统一配置没有构建文件的库。另一个问题是，强制指定模块目录并要求主源码集输出，会覆盖项目的相对路径基准，拒绝只运行 JAR 的任务。

## Decision

根据模块直属文件、标准源码树或显式 `mainSource` 确定归属。无法确认时优先使用显式默认项，否则要求选择。启动和调试沿用任务类路径，只在用户指定时覆盖工作目录。仅快速重跑额外检查任务类路径的目录与 JAR。Windows 复用 [Maven Wrapper](../feature/2026-12-21-maven-wrapper.md) 的命令解释器选择规则，批处理路径与应用参数分开处理。

## Alternatives considered

在选择器中执行 Gradle 可以得到完整项目图，但仅打开选择器就会运行项目代码。检查主源码集能避免误用依赖中同名类，却会拒绝合法的自定义类路径。因此启动时按 Gradle 任务本来的解析顺序运行。

## Consequences

无源码的 JAR 入口不能依赖启动器检查源码是否过期，需要该保护时显式配置 `mainSource`。Windows 和 Ubuntu 的 `TestGradleLaunch` 通过库文件触发 CLI，同时验证工作目录覆盖、无 Java 插件的 JAR、缺失字节码和复跑隔离。
