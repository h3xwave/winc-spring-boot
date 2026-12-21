# Spring Boot（Winc 通用插件）

[English](README.md) · 简体中文

面向 Maven / Gradle（含多模块）项目的通用 Winc v1 声明式插件（`h3xwave.spring-boot`）。

## 功能

- **多入口自动发现**：同时扫描 `@SpringBootApplication` + `main` 启动类、`pom.xml` 中 `spring-boot-maven-plugin` 的 `<mainClass>` / `<start-class>`，以及 `build.gradle(.kts)` 中 `springBoot.mainClass`。
- **按模块自动切换 & 独立记住参数**：打开哪个模块里的任意文件，点工具栏「启动」/「调试」即自动启动对应模块；在「Spring Boot 配置」弹窗中也可手动切换并独立保存每个入口的 Spring Profile、Maven Profile、JVM 参数、程序参数与工作目录，互不覆盖。
- **直启模式（Maven 默认，推荐）**：从项目根目录执行 `compile`（多模块自动带 `-pl <module> -am`），仅在首次运行或 `pom.xml` 变更时导出 runtime（及项目含 `<scope>system</scope>` 时的 system）classpath，直接用 `java` 启动（Windows 下 classpath 超长时自动切换 `@argfile`）。
- **构建工具模式**：Maven 可选切换为 `spring-boot:run`；Gradle 统一使用 `bootRun`（通过临时 init script 安全注入 JVM/JDWP 参数与可选工作目录）。
- **JDWP 调试启动**：监听 `127.0.0.1:<端口>`（默认 `5005`），供 IDEA / VS Code Remote JVM Debug 或终端 `jdb -attach 127.0.0.1:5005` 附加。
- **快速重跑与热重载**：提供跳过编译的「快速重跑」与后台「增量编译（DevTools 热重载）」命令。
- **快捷入口**：
  - 标签栏下方插件工具栏：启动、调试、快速重跑、增量编译、Spring Boot 配置
  - 底部状态栏：`Spring Boot 配置` 弹窗（下拉自动列出扫描到的入口类）
  - `.java` / `.kt` 文件、标签页、编辑器右键：运行/调试当前主类
  - 快捷键：`ctrl+alt+r`（启动）、`ctrl+alt+d`（调试）
  - 终端日志中的 Java/Maven/Kotlin 错误与调用栈支持 `Ctrl + 点击` 跳转源码行。

## 切换应用入口

Winc v1 切换入口不会回填表单。弹窗启动、调试只读所选入口已保存的参数，没有独立配置时使用项目通用参数（如有），不使用未保存的输入。

- 要修改参数，先选入口并填全 Spring Profile、Maven Profile、JVM 参数、程序参数与工作目录，再点「保存表单参数」。这会将该入口设为默认，留空的字段会清除原值。不选入口时保存的是项目通用参数。
- 查看已存值：按项目路径与入口查找 Windows 的 `%LOCALAPPDATA%\winc-plugins\spring-boot-projects.json`，或 POSIX 的 `${XDG_STATE_HOME:-$HOME/.local/state}/winc-plugins/spring-boot-projects.tsv`（前两列为项目与入口，后五列顺序同上）。请勿公开含敏感参数的内容。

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
