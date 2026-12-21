# Agent Note: Maven 的模块目录与应用工作目录分开

Status: implemented

## Problem

用户指定应用工作目录后，Maven 在该目录找不到模块 POM，或使用了另一个项目的 POM。

## Decision

两端均在模块目录执行 `spring-boot:run`。仅当用户指定工作目录时，才通过 [Spring Boot Maven 插件的 workingDirectory 属性](https://docs.spring.io/spring-boot/3.5/maven-plugin/run.html#run.run-goal.parameter-details.working-directory) 传入应用目录的绝对路径。

## Alternatives considered

在应用目录传 `-f` 能选中 POM，但应用默认仍以模块为基准，依然要传工作目录。始终传入模块目录也可统一命令，但会改变未配置时的默认行为。

## Consequences

应用目录无需 POM；工作目录由插件启动的子进程采用，不适用于禁用派生进程的旧版配置。`tests/maven-working-directory.ps1` 和 `tests/maven-working-directory.sh` 用模拟 Wrapper 检查含空格路径和默认值。
