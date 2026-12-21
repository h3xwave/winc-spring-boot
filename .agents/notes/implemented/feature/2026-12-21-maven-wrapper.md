# Agent Note: 运行时优先使用项目根目录的 Maven Wrapper

Status: implemented

## Problem

项目可以用 Wrapper 锁定 Maven 版本。只查找全局 Maven 会让没有全局安装的机器无法启动，也可能用不同版本构建同一份代码。

## Decision

只有在用户显式运行可信项目时，启动器才执行工作区根目录的 `mvnw`（Windows 上为 `mvnw.cmd`）。`discover` 不调用它。`binaries(root)` 仍检查 Java；仅当对应脚本不存在时才查找已安装的 Maven 3 并通过 Java 引导。脚本损坏或执行失败直接报错，不更换构建工具。Wrapper 自行处理 Maven 选项和 JVM 配置。

Unix 保留脚本的解释器选择；缺少执行位时用 `/bin/sh` 读取，不改项目权限。Windows 固定执行 `cmd.exe /d /v:off /c .\mvnw.cmd %WINC_MAVEN_ARGS%`，仅向子进程传入逐项检查并加引号的参数，避免批处理将空格、等号和逗号当作分隔符。应用自身的参数仍直接交给 Java。

Windows 仅从绝对的 `ComSpec` 或 `SystemRoot` 定位 `cmd.exe`。单引号不是批处理引号，不限制普通参数。若根路径含单引号，另检查脚本是否直接使用 `'%~dp0'` 或 `'%~f0'`：Apache `only-script` 3.3.4 将其展开到 PowerShell 源码中，直接调用也会解析失败。命中时明确报错，不改写项目脚本。此检查仅针对已知模板，不能代替对项目脚本的信任判断。

## Alternatives considered

- Wrapper 失败后重试全局 Maven 可以绕开临时下载故障，却会掩盖版本偏差，还可能重复执行有副作用的构建步骤。
- 直接让 Go 按常规 Windows 可执行文件规则转义参数，代码更短，但批处理会再次解析参数，不能保留所有边界。

## Consequences

有 Wrapper 的项目无需全局 Maven，但第一次构建可能下载发行版。Windows 不接受 UNC 工作目录、危险的批处理字符和超长命令。`go test ./...` 中的 `TestProjectWrapper` 在清空 Maven 环境后检查带空格和单引号的路径、参数边界和退出码，并在 Windows 检查已知模板与危险字符，在 Unix 检查缺少执行位的脚本。`TestWindowsCommandProcessor` 检查解释器路径和环境缺失情形。

现有的[发布入口决策](../simplification/2026-12-21-go-launcher.md)只规定插件调用哪个 Go 程序，不约束该程序选择哪个 Maven 发行版。
