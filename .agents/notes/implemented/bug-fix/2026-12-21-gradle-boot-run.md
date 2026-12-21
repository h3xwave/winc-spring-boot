# Agent Note: Gradle 启动参数与脚本分离

Status: implemented

## Problem

工作目录中的单引号会截断生成的 Groovy 字符串。POSIX 先按空白拆分 JVM 参数，还会拆掉引号内的空格。

## Decision

两端都加载随插件分发的 `boot-run.init.gradle`。工作目录和 JDWP/JVM 参数只通过环境传递。PowerShell 将已分词的数组编码为 JSON；POSIX 保留引号，复用 Gradle 随附的 Ant 分词器，不执行表达式。Git Bash 的目录先转换为 Windows JVM 可读路径。

根项目也用完整任务名 `:bootRun`。脚本只在主构建按绝对项目路径查找任务，并核对模块目录；目录与项目路径不一致时拒绝启动，避免改到同名项目。`test_only_selected_project` 同时验证根项目、嵌套子项目和未选中的任务。

主类以 `SB_GRADLE_MAIN` 传给任务，项目求值后显式设置 `mainClass`，旧版 Gradle 回退到 `main`。仅依赖构建文件中已有的默认值改动更少，却可能实际运行另一个入口。`test_main_overrides_project_default` 在没有额外 JVM 参数时也要启动用户所选的类；设置 `TEST_SPRING_BOOT=1` 可使用真实 Spring Boot Gradle 插件验证。

`reuse` 只保留主构建中选定的 `bootRun`，任务图就绪时检查 classpath 目录中的主类字节码，并禁用其他任务。任务图监听器不兼容配置缓存，仅本次调用通过系统属性关闭该缓存。

## Alternatives considered

补转义改动少，却要求两端同时维护 Groovy 字面量规则。统一用 JSON 便于校验，但在 POSIX 启动 Gradle 时还要引入额外的编码器。

用 `allprojects` 不用查找目标，却会改到其他模块；根项目省略冒号还会让 Gradle 递归选择同名任务。

`-x classes` 写法简单，却漏掉运行时依赖直接带入的编译、资源和打包任务；独立启动 Java 可以省去 Gradle 配置，但会丢失 `bootRun` 自己的 classpath、工具链和启动配置。

## Consequences

无需创建临时脚本；打包必须包含固定脚本。Ant 支持单双引号分组，不是完整的 shell 语法。`python tests/gradle.py` 用 Gradle 自带的 JavaExec 模拟 bootRun，检查空格、引号、反斜杠与美元符号的实际传递。

复跑跳过自定义前置与收尾任务，不能保证依赖产物齐全或最新；构建逻辑、复合构建和 `bootRun` 自身动作不在跳过范围。`test_reuse_runs_existing_bytecode_only` 验证首次无产物报错，正常构建后即使源码语法错误且有必失败的独立前置任务，仍能重跑原字节码。
