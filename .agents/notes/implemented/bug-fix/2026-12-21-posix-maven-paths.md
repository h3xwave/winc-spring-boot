# Agent Note: 解耦 Maven 路径与 Wrapper 解释器

Status: implemented

## Problem

把 `sh` 和 Wrapper 路径放进同一字符串必须依赖空白拆分，项目目录或 Maven 安装目录中的空格也因此被拆开。

## Decision

`resolve_maven` 只返回路径。`exec_maven` 只为缺少执行位的项目 Wrapper 在参数列表前加入 `sh`。编译、导出依赖在子 Shell 中调用，`spring-boot:run` 直接替换当前进程。

## Alternatives considered

仅引用原字符串可以保护空格，但会把 `sh` 误当路径的一部分。统一用 `sh` 运行所有 Wrapper 虽简单，却绕过可执行脚本声明的解释器。

## Consequences

各调用点保留参数边界；后续需要继续运行的调用点也必须使用子 Shell。`sh tests/posix-maven-paths.sh` 覆盖两种 Wrapper 权限、含空格的模块路径及 `mvn`、`mvnd` 安装目录。
