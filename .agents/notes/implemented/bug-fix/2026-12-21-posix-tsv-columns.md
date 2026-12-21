# Agent Note: POSIX 入口配置保留空列

Status: implemented

## Problem

`read` 把连续制表符当成一次分隔。只填程序参数时，重启后它会变成 Spring Profile。

## Decision

沿用七列 TSV。逐个消费字面制表符，完整入口优先于 `_default`。写前拒绝包含制表符或换行的字段，避免拆成多列或多条记录。

## Alternatives considered

JSON 能表示多行值，但会引入解析工具和旧配置迁移。换用非空白分隔符可简化 `read`，但这个字符本身也可能出现在路径或参数中。

## Consequences

无需迁移旧数据；列数异常的匹配记录会明确报错。若表单允许多行值，需引入可转义格式。`sh tests/posix-tsv-columns.sh` 覆盖旧默认行、独立入口及非法写入不覆盖原文件。
