# Agent Note: 启动和预览不写入口配置

Status: implemented

## Problem

弹窗启动在校验工作目录前就保存表单，连失败的启动和 Windows 预览也会覆盖原参数并改变默认入口。

## Decision

两端只在显式 `save-config` 时写入；Windows 的 `-DryRun` 对保存命令也只预览。启动时读取哪些值见[弹窗入口参数](2026-12-21-dialog-options.md)。

## Alternatives considered

成功启动后再保存能避开部分失败，但仍把一次运行当作修改配置的授权。

## Consequences

更换默认入口需要显式保存。运行 `powershell -NoProfile -ExecutionPolicy Bypass -File tests/explicit-save.ps1` 和 `sh tests/explicit-save.sh`，检查启动与调试前后隔离配置内容相同。
