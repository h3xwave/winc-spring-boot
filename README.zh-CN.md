# Spring Boot（Go）0.1.0

[English](README.md)

Winc 插件 `h3xwave.spring-boot-go` 可发现并启动 Spring Boot 应用。打开 Maven 根目录即可点击「启动」，常规 Java、Kotlin 工程无需手写配置。

## 安装

1. 在 Windows 或 Linux 上安装 Winc 0.3.978+、JDK 17+。优先使用可信项目根目录的 Maven Wrapper，否则使用已安装的 Maven 3.x。配置 `JAVA_HOME`、`MAVEN_HOME` 或 `PATH`。Wrapper 失败不回退；Windows 批处理需使用不含命令特殊字符的本地路径。
2. 从 [Releases](https://github.com/h3xwave/winc-spring-boot/releases) 选择对应系统和 CPU 架构的插件 ZIP 并解压，不要下载 **Source code**。正式发布前，可登录 GitHub 下载 [main 分支临时构建](https://github.com/h3xwave/winc-spring-boot/actions/workflows/go-launcher.yml?query=branch%3Amain)。也可使用 Go 1.23+ 在仓库根目录执行 `go build -o ./dist/ ./cmd/winc-spring-boot-go`。
3. 打开 Winc 前，将 `dist` 目录的绝对路径加入 `PATH`。Linux 下如有需要，给 `dist/winc-spring-boot-go` 添加执行权限。用 `winc-spring-boot-go --version` 确认版本为 `0.1.0`。运行已构建的启动器不需要安装 Go。
4. 如未启用插件模块，先在「设置 → 模块」中开启。在「设置 → 插件 → 添加插件 → 加载开发插件」中选择包含 `plugin.json` 的根目录，启用插件并批准运行启动器。只在信任的项目中运行，Maven 构建可以执行项目中的代码。

仅通过 Git URL 安装**不会**构建启动器或将它加入 `PATH`。仍需按第 2、3 步安装同版本的二进制文件，保留解压目录，修改 `PATH` 后重启 Winc。

工作区根目录有 `mvnw` 或 `mvnw.cmd` 时无需全局安装 Maven，首次构建可能下载 Maven。Windows 支持模块路径中的空格和单引号。部分 Wrapper（例如 Apache `only-script` 3.3.4）将自身路径插入 PowerShell 单引号字符串；使用这些脚本时，工作区根路径不能包含单引号。

维护者：推送到 `main` 会自动生成测试产物。在审核通过的提交上推送与清单版本一致的 `v` 标签，所有平台测试通过后，工作流将 ZIP 包和 `SHA256SUMS` 发布到 Releases。

## 升级与回退

- Go 预览版用户：移除指向 `plugins/spring-boot-go/` 的开发插件路径，重新加载仓库根目录，替换 `PATH` 中的启动器并重启 Winc。可保留现有格式号为 `1` 的项目 JSON。
- [原脚本插件固定下载](https://github.com/h3xwave/winc-spring-boot/archive/refs/tags/v0.0.1.zip)使用不同的 ID（`h3xwave.spring-boot`）。如需回退，请解压后加载含清单的目录。切换到 Go 版时请停用脚本插件，按下面的示例手工填写主类、Profile、工作目录和逐项参数。不会导入原设置和快捷键。

## 配置应用

如需定制，在工作区根目录创建 `.winc/spring-boot-go.json`，参考[配置示例](README.md#configure-an-application)修改模块、主类和参数。此文件会取代自动扫描。`version` 是项目配置格式号，填 `1`。根模块的 `module` 填 `"."`；路径相对工作区根目录。每条 JVM 或应用参数占一个 JSON 数组元素。

「启动」优先匹配当前主类文件，再匹配所在模块及适用的默认入口。也可点击「选择应用」指定入口。未提供配置时，按 Maven 模块读取 Boot 插件的 `mainClass` 或 `start-class`，无声明则扫描 `src/main/java` 和 `src/main/kotlin`。仅由 Profile 启用的模块和非标准源码目录建议显式配置。

按 `Ctrl+Alt+R` 启动、`Ctrl+Alt+D` 调试，或右键 Java/Kotlin 文件。调试只监听本机回环地址，默认端口 `5005`。在「选择应用」调整端口和是否等待附加，用远程 JVM 调试器连接 `localhost`。远程主机请使用端口转发。

「快速重跑」(`reuse`) 跳过 Maven，检查启动模块有效模型中的源码和资源目录、工作区依赖的标准源码、构建配置、Profile 及产物。无法核实的布局只禁用重跑，不影响普通启动。外部 JAR 和 Java 程序按路径、大小和修改时间校验。更改工作区外的父 POM，或替换外部文件却保留大小和修改时间后，请重新「启动」。仅调整运行参数不必重新构建。本地 POM 和 settings 的 Profile 属性激活只检查实际引用的环境变量；POM 中模块内的字面文件路径检查存在性。插值路径、外部路径或 settings 中的文件激活会禁用重跑。不检查只在工作区外父 POM 中定义的激活。

普通启动在 Maven 解析本次类路径之后、启动 JVM 之前，按有效 POM 的包含与排除规则检查已有构建记录的**未过滤资源**。如果先前匹配的唯一源文件已删除，本次又没有找到替代来源，但记录中的字节仍留在本次类路径上，请针对受影响的 Profile 单独执行 Maven clean 后再启动，启动器不会自动清理。换到使用另一输出目录的 Profile、删除从未被复制的排除文件，或把内容相同的文件移到其他未过滤资源根，不需要 clean。这不是通用的旧 .class 检查：首次运行或已有未记录的产物、经过过滤或生成的资源、自定义插件扫描规则、自定义依赖布局、外部源码目录不在检查范围内。私有记录不可读时只停用快速重启，不阻止普通启动，警告会指出受影响的记录。

「增量编译」(`compile-reload`) 保存并编译选中模块和所需的 Maven 依赖模块，不再启动第二个应用。运行中的应用需包含 `spring-boot-devtools` 并启用重启，才能自动响应类目录变更。

Maven 编译项目并导出运行时类路径。只追加启动模块有效 POM 中的 `system` 依赖（含从父 POM 继承和当前 Profile 启用的依赖）。仅在兄弟模块声明的本地 JDBC 驱动不会传递给启动模块，请在启动模块或其父 POM 中声明。不引入 `provided` 或测试依赖。

启动前会核对所选主类源码，并检查对应字节码是否存在；文件存在不代表本次重新编译。非标准源码路径可设置 `mainSource`，值为相对模块目录的 Java 或 Kotlin 文件路径。
