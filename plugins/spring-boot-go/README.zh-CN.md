# Spring Boot（Go 预览）

[English](README.md)

这是单独启用的 Winc 插件（`h3xwave.spring-boot-go`），不会替换原脚本插件或修改其已保存设置。

1. 在 Windows 或 Linux 安装 Winc 0.3.978 或更新版本，并安装 JDK 17 或更新版本和 Maven 3.x。将 Java 和 Maven 放到 `PATH`，或用 `JAVA_HOME` 和 `MAVEN_HOME` 指定安装目录（Maven 目录内应包含 `bin` 和 `boot`）。
2. 打开 Winc 前，把单独构建的 `winc-spring-boot-go.exe`（Windows）或 `winc-spring-boot-go`（Linux）放到 `PATH`。插件清单不包含也不会安装二进制；使用已经构建好的二进制不需要安装 Go。
3. 在「设置 → 插件 → 添加插件 → 加载开发插件」中选择 `plugins/spring-boot-go` 文件夹，启用并批准运行指定启动器。只在信任的项目中运行，Maven 构建可以执行项目中的代码。
4. 用 Winc 打开 Maven 聚合工程根目录，创建 `.winc/spring-boot-go.json`，参考 [英文版中的配置示例](README.md)，按自己的项目修改模块、主类和参数。根模块的 `module` 填 `"."`；示例中的路径相对工作区根目录。每条 JVM 或应用参数占一个 JSON 数组元素。构建前请保存改动。

工具栏「启动」按当前文件匹配已配置的模块，或使用配置中的默认入口。遇到入口不明确时，用「选择应用」显式选择。选项来自配置文件，预览版不扫描源码寻找入口。

此预览只支持 Maven 编译和直接启动应用。通过 Java 引导已安装的 Maven 3.x，不调用 `mvnw`、`mvn.cmd`、`mvnd` 或 shell。不支持 Gradle、调试、快速重跑、导入旧设置或其他平台。

预览版使用 Maven 标准的 compile/runtime 类路径，尚不包含 `system` 作用域的本地 JAR；如果应用依赖这些 JAR，请继续使用旧版启动器。`provided` 和测试依赖不会被加入运行时类路径。每次启动仍通过 Maven 编译、导出类路径并查询构建输出目录，不替代 IDE 的增量项目模型。
