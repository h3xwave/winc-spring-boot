# Agent Note: 区分分支构建和长期下载

Status: implemented

## Problem

临时工件会过期，Git 源码不含平台程序，单独安装清单无法启动应用。

## Decision

沿用[根目录清单](../simplification/2026-12-21-go-launcher.md)。主分支推送和 PR 生成临时工件，只有匹配清单版本的标签推送才能在全平台验证后发布。仅发布任务有写权限，打包已测试的文件，不另行编译。

## Alternatives considered

把二进制加入仓库能简化初次下载，但会让源码历史持续携带多平台构建产物。每次合入即发布则无法区分开发快照和正式版本。

## Consequences

用户选择平台包、解压并配置 PATH。发布者在审核通过后打标签；PR 不会创建 Release。通过核对工件目录、清单和 CLI 版本验证打包内容。macOS 使用 Intel 和 Apple Silicon 两套原生运行器，分别验证 Maven 启动，不做 Apple 公证。分开打包便于逐架构测试，代价是用户须选择相应架构。
