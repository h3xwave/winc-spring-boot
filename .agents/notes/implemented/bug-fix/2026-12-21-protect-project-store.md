# Agent Note: 无法读取的 Windows 配置不可覆盖

Status: implemented

## Problem

Windows 将全部项目保存在同一文件。把解析失败当成空配置，会让下一次保存删除其他项目的参数。

## Decision

只有文件或目录不存在才初始化。读取失败、空文件、无效 JSON 及无法按现有格式写回的结构均报错退出，提示备份和检查路径，不回显可能包含敏感参数的原文。保留旧版扁平配置迁移。

## Alternatives considered

仅拦截解析异常最简单，但数组等合法 JSON 仍可能被转换成空配置，或在重新序列化时丢失字段。

## Consequences

配置损坏时必须先修复文件才能启动或保存，新增字段也需要同步读写规则。`tests/corrupt-config.ps1` 检查受损文件字节不变，并验证首次保存及跨项目的旧格式迁移。
