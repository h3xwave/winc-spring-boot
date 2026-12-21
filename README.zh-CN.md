# Spring Boot（Winc 通用插件）

[English](README.md) · 简体中文

面向 Maven / Gradle（含多模块）项目的通用 Winc v1 声明式插件（`h3xwave.spring-boot`）。

## 功能

- **多入口自动发现**：同时扫描 `@SpringBootApplication` + `main` 启动类、`pom.xml` 中 `spring-boot-maven-plugin` 的 `<mainClass>` / `<start-class>`，以及 `build.gradle(.kts)` 中 `springBoot.mainClass`。
- **按模块自动切换 & 独立记住参数**：打开哪个模块里的任意文件，点工具栏「启动」/「调试」即自动启动对应模块；在「Spring Boot 配置」弹窗中也可手动切换并独立保存每个入口的 Spring Profile、Maven Profile、JVM 参数、程序参数与工作目录，互不覆盖。
- **直启模式（Maven 默认，推荐）**：从项目根目录执行 `compile`（多模块自动带 `-pl <module> -am`），仅在首次运行或 `pom.xml` 变更时导出 runtime（及项目含 `<scope>system</scope>` 时的 system）classpath，直接用 `java` 启动（Windows 下 classpath 超长时自动切换 `@argfile`）。
- **构建工具模式**：Maven 可选切换为 `spring-boot:run`；Gradle 使用 `bootRun`，由插件内置的固定 init script 从环境变量读取 JVM/JDWP 参数与可选工作目录。
- **JDWP 调试启动**：监听 `127.0.0.1:<端口>`（默认 `5005`），供 IDEA / VS Code Remote JVM Debug 或终端 `jdb -attach 127.0.0.1:5005` 附加。
- **快速重跑与热重载**：Maven 直启模式和 Gradle 可复用已有产物重跑，另提供后台增量编译。Gradle 快速重跑在主构建中只执行选中的 `bootRun`，跳过编译、资源处理、依赖模块打包和自定义前置、收尾任务。首次或改动后请正常启动。Gradle 仍配置项目并解析依赖，构建逻辑、复合构建中的其他构建和 `bootRun` 内部动作仍可能执行；仅本次禁用配置缓存。
- **快捷入口**：
  - 标签栏下方插件工具栏：启动、调试、快速重跑、增量编译、Spring Boot 配置
  - 底部状态栏：`Spring Boot 配置` 弹窗（下拉自动列出扫描到的入口类）
  - `.java` / `.kt` 文件、标签页、编辑器右键：运行/调试当前主类
  - 快捷键：`ctrl+alt+r`（启动）、`ctrl+alt+d`（调试）
  - 终端日志中的 Java/Maven/Kotlin 错误与调用栈支持 `Ctrl + 点击` 跳转源码行。

## 依赖环境

- Winc `>=0.3.798`
- JDK（配置 `JAVA_HOME` 或加入 `PATH`）
- Maven 项目需要 `mvnw` / `mvnd` / `mvn`；Gradle 项目需要 `gradlew` / `gradle`
- Windows 使用系统自带 `powershell`；macOS / Linux / WSL / SSH 使用 `sh`

## 安装方式

1. 打开 Winc 的「设置 → 插件 → 添加插件」。
2. 选择「选择 ZIP 压缩包」并选中 `h3xwave.spring-boot-0.0.1.zip`，或通过 Git 地址 `https://github.com/h3xwave/winc-spring-boot.git` 安装，也可选择「加载开发插件」并指向本插件目录。
3. 启用 **Spring Boot** 并批准脚本执行权限。

## 已知边界

- 不提供 `main` 方法上方的行内 `Run | Debug`（CodeLens）和左侧 Spring Boot Dashboard 树形面板（Winc 当前暂不支持）。
- 断点调试通过 JDWP 端口配合外部调试器或 `jdb` 完成。

## 许可证

MIT
