# Agent Note: 应用选择不再排在工具栏第五位

Status: implemented

## Problem

用户的 Winc 只展示四个位置，原来的第五个按钮让多入口项目无法选择应用。

## Decision

前三项固定为启动、调试、配置。配置弹窗把应用下拉框放在第一行，按项目记忆选择，增量编译放在弹窗中。直接启动仍按文件选择。`reuse` 仅保留 CLI，不在 Winc 声明命令和权限。

## Alternatives considered

单独增加下拉框更直观，但声明式按钮只支持命令和对话框目标。把配置移到第四项也会占用停止的位置。

## Consequences

工具栏顺序由清单契约测试检查。弹窗选择不覆盖项目默认应用。
