# Agent Note: Windows 构建工具的二次分词

Status: implemented

## Problem

直接用空格拼回参数会丢失边界。例如 `--label="A B"` 到达构建工具时变成 `--label=A B`，应用收到两个参数。

## Decision

`Join-BuildToolArgs` 为 Maven 的 JVM、应用参数和 Gradle 的 `--args` 共用一套编码。Plexus 和 Gradle 都会再次分词，因此用单引号包住带空格或引号的词，词内的单引号单独放进双引号片段。仅在 PowerShell 以旧模式传参时额外保护内层双引号。

## Alternatives considered

原样转发输入不需要再次编码，但 Windows PowerShell 经批处理转发时会剥掉双引号。改用 Gradle 初始化脚本传数组能避开分词，却不能解决 Maven 的两个字符串参数。

## Consequences

`tests/windows-build-tool-args.ps1` 用批处理和 Java 校验实收参数。另以 Spring Boot Maven 插件 3.5.16 和 Gradle 8.13 的 JavaExec 验证含空格路径和单引号。此修复保证分组，不保证 Maven 的 Plexus 保留独立空串，也不保证 Java 子进程保留字面双引号。
