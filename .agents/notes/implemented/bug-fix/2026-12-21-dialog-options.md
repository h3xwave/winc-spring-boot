# Agent Note: 弹窗按所选入口读取配置

Status: implemented

## Problem

Winc v1 只按项目记忆输入框，切换入口时不能回填。[只显式保存](2026-12-21-explicit-save.md)避免覆盖，但本次启动仍可能误用上一个入口的参数。

## Decision

启动和调试只接收入口选择及全局设置，按入口查保存值，无独立配置时沿用项目通用参数。五个输入框不记忆，只供明确保存。非弹窗命令仍允许环境变量覆盖。

## Alternatives considered

非空输入临时覆盖便于试跑，但无法识别上个入口留下的非空值。自动回填要等宿主支持入口切换事件。

## Consequences

切换后可以直接启动；修改前需查阅本地配置并填全表单，避免留空清除旧值。`tests/dialog-options.ps1` 和 `tests/dialog-options.sh` 保存两个入口，验证切回第一个入口时忽略第二个的五项输入，普通启动仍接受覆盖。
