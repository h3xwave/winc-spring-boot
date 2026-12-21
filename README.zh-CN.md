# Spring Boot（Go）0.0.2

[English](README.md)

Winc 插件 `h3xwave.spring-boot-go` 用于启动工作区中配置的 Maven Spring Boot 应用。

## 安装

1. 在 Windows 或 Linux 安装 Winc 0.3.978 或更新版本，并安装 JDK 17 或更新版本和 Maven 3.x。将 Java 和 Maven 放到 `PATH`，或用 `JAVA_HOME` 和 `MAVEN_HOME` 指定安装目录（Maven 目录内应包含 `bin` 和 `boot`）。
2. 从 GitHub Actions 的 **Go launcher** 下载并解压对应平台的构建产物，或使用 Go 1.23+ 在仓库根目录执行 `go build -o ./dist/ ./cmd/winc-spring-boot-go`。
3. 打开 Winc 前，将 `dist` 目录的绝对路径加入 `PATH`。Linux 下如有需要，给 `dist/winc-spring-boot-go` 添加执行权限。用 `winc-spring-boot-go --version` 确认版本为 `0.0.2`。运行已构建的启动器不需要安装 Go。
4. 在「设置 → 插件 → 添加插件 → 加载开发插件」中选择包含 `plugin.json` 的根目录，启用插件并批准运行启动器。只在信任的项目中运行，Maven 构建可以执行项目中的代码。

## 配置应用

用 Winc 打开 Maven 聚合工程根目录，创建 `.winc/spring-boot-go.json`，参考[配置示例](README.md#configure-an-application)修改模块、主类和参数。`version` 是项目配置格式号，填 `1`。根模块的 `module` 填 `"."`；示例路径相对工作区根目录。每条 JVM 或应用参数占一个 JSON 数组元素。构建前请保存改动。

工具栏「启动」按当前文件匹配已配置的模块，或使用默认入口。入口不明确时，点击「选择应用」。选项来自配置文件，不扫描源码。

每次启动均通过 Java 引导已安装的 Maven 3.x，编译项目、导出运行时类路径并查询构建输出目录，再直接启动 Java 应用。运行时类路径包含标准 compile/runtime 依赖，不包含 `system`、`provided` 或测试依赖。
