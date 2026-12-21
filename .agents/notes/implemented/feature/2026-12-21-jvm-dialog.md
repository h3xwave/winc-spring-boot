# Agent Note: 弹窗 JVM 参数只影响本次选择

Status: implemented

## Problem

临时调试时只想增加一个 JVM 参数，不应为了修改启动选项就手写整份配置、替换自动发现结果。

## Decision

[配置弹窗](../bug-fix/2026-12-21-compact-toolbar.md)提供可选文本框。只有弹窗的启动与调试引用该字段，复用现有参数拆分逻辑，不经 shell。先解析参数与校验 JDWP，再交接旧实例。项目参数仍按数组传递，额外参数在其后追加。

## Alternatives considered

Winc 可以按项目记忆输入，但同一项目下可能有多个应用，自动沿用上一个应用的 JVM 参数会造成误配。长期参数仍由用户按应用配置。

## Consequences

弹窗输入不写回配置，也不传给停止和增量编译。清单测试限制输入字段与调用范围，真实 Maven 和 Gradle 测试验证含空格属性能抵达 JVM。
