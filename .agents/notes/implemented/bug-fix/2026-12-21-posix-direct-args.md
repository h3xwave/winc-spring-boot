# Agent Note: Maven 直启按参数边界传给 Java

Status: implemented

## Problem

Shell 不会把变量值里的引号当语法；按空白展开会拆开含空格的路径，还会把引号传给应用。

## Decision

仅在 POSIX Maven 直启路径中逐字解析 JVM 和应用参数，直接追加到 `"$@"`，中间保留主类。单引号内全为字面值；双引号内只转义双引号和反斜杠；引号外还可转义单引号和空白。未配对引号中止启动。

## Alternatives considered

`eval` 虽短，却会执行输入中的命令替换。Python 的 `shlex` 可减少手写解析，但给原本只需系统 Shell 和 JDK 的启动增加依赖。

## Consequences

保留空参数、空白和字面通配符；不解释变量或命令。逐字切片适用于短表单，超长参数宜另用参数文件。`sh tests/posix-direct-args.sh` 对照模拟 Java 收到的每个参数并验证未闭合引号报错。
