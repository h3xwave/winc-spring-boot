# Spring Boot（Go）

[English](README.md)

Winc 插件 `h3xwave.spring-boot-go` 可发现并启动 Spring Boot 应用。打开 Maven 或 Gradle 根目录即可点击「启动」，常规 Java、Kotlin 工程无需手写配置。

## 安装

1. 在 Windows、Linux 或 macOS 上安装 Winc 0.3.978+、JDK 17+。优先使用可信项目根目录的 Wrapper，否则使用已安装的 Maven 3.x 或 Gradle（已测 8.13）。配置 `JAVA_HOME`、`MAVEN_HOME` 或 `PATH`。Wrapper 失败不回退；Windows 批处理需使用不含命令特殊字符的本地路径。
2. 在 [Releases](https://github.com/h3xwave/winc-spring-boot/releases) 选择与系统、架构匹配的 ZIP，不要选 **Source code**。对照 `SHA256SUMS` 校验：Windows 用 `Get-FileHash .\package.zip -Algorithm SHA256`，Linux 用 `sha256sum`，macOS 用 `shasum -a 256`。尚未首发时，可登录 GitHub 下载 [main 构建产物](https://github.com/h3xwave/winc-spring-boot/actions/workflows/go-launcher.yml?query=branch%3Amain)，取出产物内同名平台的 ZIP 再解压。
3. 解压到固定目录。必要时在「设置 → 模块」启用插件，再到「设置 → 插件 → 添加插件 → 加载开发插件」选择包含 `plugin.json` 的目录，启用并批准所列权限。发布包的清单直接调用同包 `dist/` 下的启动器。**本地工作区不用把启动器放进系统 PATH，也不用安装 Go。** 构建工具仍需可用的 JDK；只打开可信项目。
4. Windows 在解压目录运行 `.\dist\winc-spring-boot-go.exe --version`，Unix 运行 `./dist/winc-spring-boot-go --version`，输出应与清单版本相同。Unix 解压工具未保留执行权限时，运行 `chmod +x dist/winc-spring-boot-go`。

Apple Silicon 选 `darwin-arm64`，Intel Mac 选 `darwin-amd64`。macOS 包未经 Apple 公证，请遵循系统安全提示；必要时将 `MAVEN_HOME` 指向 `$(brew --prefix maven)/libexec`。Windows/Linux ARM64 为交叉构建，原生验收情况以发布说明为准。

Git URL 或源码本身不是二进制包。自行构建时需 Go 1.23+ 和 Python 3，例如 `python scripts/package.py windows-amd64` 后解压产物。源码清单仍可使用 PATH 中独立安装的启动器；普通 `go build` 的版本显示为 `dev`。发布包内的启动器只面向本地工作区，不会传送到远程主机。

工作区根目录有 `mvnw` 或 `mvnw.cmd` 时无需全局安装 Maven，首次构建可能下载 Maven。Windows 支持模块路径中的空格和单引号。部分 Wrapper（例如 Apache `only-script` 3.3.4）将自身路径插入 PowerShell 单引号字符串；使用这些脚本时，工作区根路径不能包含单引号。

维护者：按 [Windows 真机验收清单](docs/windows-acceptance.md) 验收。CI 生成六个架构包，在四个原生环境验证；仅在已审提交上推送与源清单版本相符的标签时发布同一批 ZIP 和校验和。普通 CI 通过不会自动发布。

## 升级与回退

- Go 预览版用户：移除指向 `plugins/spring-boot-go/` 的开发插件路径，改为加载已解压的整包目录并重新载入 Winc。可保留现有格式号为 `1` 的项目 JSON。
- [原脚本插件固定下载](https://github.com/h3xwave/winc-spring-boot/archive/refs/tags/v0.0.1.zip)使用不同的 ID（`h3xwave.spring-boot`，部分本地版本为 `local.spring-boot`）。如需回退，请解压后加载含清单的目录。切换到 Go 版时请停用脚本插件，按下面的示例手工填写主类、Profile、工作目录和逐项参数。不会导入原设置和快捷键。

## 配置应用

同一个主类的多套运行参数可保存为[命名启动方案](docs/launch-configurations.md)。要使用「单实例拒绝重复」或「并行实例」策略，从配置弹窗或独立 CLI 入口启动，不要用会复用终端的工具栏直接启动。

如需定制，在工作区根目录创建 `.winc/spring-boot-go.json`，参考[配置示例](README.md#configure-an-application)修改模块、主类和参数。此文件会取代自动扫描。`version` 是项目配置格式号，填 `1`。根模块的 `module` 填 `"."`；路径相对工作区根目录。每条 JVM 或应用参数占一个 JSON 数组元素。

「启动」优先匹配当前主类文件，再匹配所在模块及适用的默认入口。也可点击「配置 → 启动方案」指定入口。未提供配置时，按 Maven 模块读取 Boot 插件的 `mainClass` 或 `start-class`，无声明则扫描 `src/main/java` 和 `src/main/kotlin`。仅由 Profile 启用的模块和非标准源码目录建议显式配置。

工具栏空间足够时，插件按钮从左到右为「启动、调试、停止、配置」。「更多」（…）是 Winc 自己的溢出菜单，由编辑器决定是否显示和显示在哪边，不是插件的第五个按钮。

点工具栏「配置」选择已保存的启动方案或原有应用、输入本次 JVM 参数，或执行增量编译。下拉框记住本项目上次选择；在弹窗里「启动」或「调试」会使用该选择。直接点工具栏仍优先按当前文件和项目默认值选择。Maven 方案可通过 `beforeLaunch: "reuse"` 使用已核验的缓存重跑；插件全局 JDWP 设置只作为未指定时的默认值。

「附加 JVM 参数」仅用于这次弹窗启动或调试。例如 `-Xmx1g -Dlabel='two words'`。用空格分隔选项，含空格的值请用英文单引号。Windows 的 Cmd 参数检查可能拒绝双引号、`%` 和 `!`；此类值请写入应用的 `jvmArgs` 数组。弹窗参数追加在数组之后，不写回项目，重新打开弹窗时为空。请勿填写密码。

**多应用与重启**：请从「配置 → 启动 / 调试」分别启动 A、B，使用不同的服务端口和调试端口。每次启动是独立的 Winc 后台任务，日志在插件输出中查看。再次选择同一应用会先停止旧实例，再正常构建。直接点工具栏启动或调试使用集成终端；Winc 会按命令复用终端，即使换了应用也可能结束上一个任务，不要用它来并行启动。Winc 0.3.1030 的后台命令限时一小时，长期服务请用独立终端。

**停止**：点工具栏「停止」，从当前工作区的运行列表选择应用，确认停止。列表不读取项目配置，重命名或删除入口后仍可按原 ID 停止。旧列表不能停止刚重启的新实例；若目标已变更，请重新打开列表。

同时更新插件和启动器，并批准列出会话和停止的权限。旧版或非受管程序仍需回到原终端停止。命令行使用 `run --managed` 或 `debug --managed` 加入管理，`sessions --root .` 列出实例，`stop --root . [--app ID]` 停止。停止为强制终止，不保证执行 JVM 关闭钩子。受管 Gradle 使用 `--no-daemon`。Linux/macOS 上，Winc 取消后台任务或达到一小时上限时，也会清理受管子进程；应用或脚本自行脱离受管进程组的后台任务除外。

按 `Ctrl+Alt+R` 启动、`Ctrl+Alt+D` 调试，或右键 Java/Kotlin 文件。调试只监听本机回环地址，默认端口 `5005`。在「配置」调整端口和是否等待附加，用远程 JVM 调试器连接 `localhost`。远程主机请使用端口转发。

「快速重跑」(`reuse`) 跳过 Maven，检查启动模块有效模型中的源码和资源目录、工作区依赖的标准源码、构建配置、Profile 及产物。无法核实的布局只禁用重跑，不影响普通启动。外部 JAR 和 Java 程序按路径、大小和修改时间校验。更改工作区外的父 POM，或替换外部文件却保留大小和修改时间后，请重新「启动」。仅调整运行参数不必重新构建。本地 POM 和 settings 的 Profile 属性激活只检查实际引用的环境变量；POM 中模块内的字面文件路径检查存在性。插值路径、外部路径或 settings 中的文件激活会禁用重跑。不检查只在工作区外父 POM 中定义的激活。

普通启动在 Maven 解析本次类路径之后、启动 JVM 之前，按有效 POM 的包含与排除规则检查已有构建记录的**未过滤资源**。如果先前匹配的唯一源文件已删除，本次又没有找到替代来源，但记录中的字节仍留在本次类路径上，请针对受影响的 Profile 单独执行 Maven clean 后再启动，启动器不会自动清理。换到使用另一输出目录的 Profile、删除从未被复制的排除文件，或把内容相同的文件移到其他未过滤资源根，不需要 clean。这不是通用的旧 .class 检查：首次运行或已有未记录的产物、经过过滤或生成的资源、自定义插件扫描规则、自定义依赖布局、外部源码目录不在检查范围内。私有记录不可读时只停用快速重启，不阻止普通启动，警告会指出受影响的记录。

「增量编译」(`compile-reload`) 保存并编译选中模块和所需的 Maven 依赖模块，不再启动第二个应用。运行中的应用需包含 `spring-boot-devtools` 并启用重启，才能自动响应类目录变更。

Maven 编译项目并导出运行时类路径。只追加启动模块有效 POM 中的 `system` 依赖（含从父 POM 继承和当前 Profile 启用的依赖）。仅在兄弟模块声明的本地 JDBC 驱动不会传递给启动模块，请在启动模块或其父 POM 中声明。不引入 `provided` 或测试依赖。

启动前会核对所选主类源码，并检查对应字节码是否存在；文件存在不代表本次重新编译。非标准源码路径可设置 `mainSource`，值为相对模块目录的 Java 或 Kotlin 文件路径。

### 编译诊断、当前测试类与构建耗时

在 Maven 工程的文件树、标签或编辑区右键已保存的 Java 测试，选「Maven：运行当前测试类」。CLI 等价命令是 `winc-spring-boot-go test-class --root . --file 测试文件.java`。按源文件声明的包名和文件名构造 Surefire 类名过滤器，用根 Reactor 构建测试模块及所需模块，不执行 `install`，也不启动 Spring。支持标准 `src/test/java`。在其他标准测试源码树或残留的 `target/test-classes` 里发现相同全类名时，会用 Maven 的有效 POM 确定该目录是否实际参与本次 Reactor，仅对确实参与的冲突在测试执行前拒绝。未纳入构建的示例不阻塞测试。非标准或额外生成的测试目录不在此检查范围内。操作会检查所选模块的 `target/surefire-reports` 中有本次的标准 XML 报告；自定义或禁用 XML 报告时不能确认测试结果。

测试使用项目 Maven/JDK 设置；当前模块内只有一个应用或匹配默认应用时采用其构建 JDK 和 Maven Profiles，不把运行期环境变量或调试参数交给 Maven。

Maven/javac 打印的文件、行列、诊断信息已接入 Winc 的终端链接/问题面板。普通 JVM 堆栈中的 `App.java:12` 不含模块信息，不猜测同名文件。

普通启动和调试每次都走 Reactor 编译并解析类路径。使用已安装的 Maven 3.9，且能用上一次记录核对编译前的输入目录时，这一次 Maven 同时读取所选模块的有效模型。Profiles、源码与资源规则、system 依赖都取自本次构建，不会用旧模型或旧 JAR 代替。首次或无法核实输入的启动、Maven Wrapper、`mvnd`、显式更换 Help 插件或已有 Maven 核心扩展仍分两次。发现未经快照的有效目录时，不签发旧的快速重跑记录。在 Winc 环境设置 `WINC_MAVEN_TIMINGS=1`，可显示 Maven 调用次数和合并或分段耗时。临时类路径文件会在应用启动前删除，构建失败也会清理。

默认仍优先项目 Maven Wrapper，其次本机 Maven。可选装 Apache Maven Daemon 原生客户端，将 `mvnd`（Windows 为 `mvnd.exe`）放进 PATH，并在启动 Winc 前设置 `WINC_MAVEN_RUNNER=mvnd`。显式选择会替代 Wrapper；找不到 mvnd 会报错，不回退。Maven Daemon 是构建服务，不是停止列表中的应用。用实际工程分别测冷/热启动，不承诺固定加速。

## Gradle

根目录无 POM 时，Gradle 项目使用 `gradlew` 或 `gradle` 执行目标模块的 `bootRun`（`JavaExec`）或 `classes`。`module` 填目录而非任务路径。省略 `workingDirectory` 即保留任务原有的工作目录。

发现入口时只扫描标准源码树，不执行 Gradle 设置脚本，也不解析 `springBoot.mainClass`。未纳入构建的示例工程可能出现在列表中，启动时由 Gradle 核实模块。当前文件属于库模块或嵌套目录归属不明时，请设置 `defaultApp` 或手动选择应用。特殊源码布局可显式配置 `mainSource`；没有本地源码的任务也可以直接运行 JAR。

启动和调试使用任务自身的类路径。快速重跑跳过主构建的其他任务（包括前置和收尾任务），在类路径目录和 JAR 中查找主类，不验证依赖新旧。改动后请普通启动。构建逻辑和复合构建仍可能执行。Wrapper 损坏时直接报错，不切换全局 Gradle。Windows 的工作区、Gradle 和临时目录需使用本地路径，并避开 `%`、`!`、`&` 等批处理特殊字符。

**项目配置**：`winc-spring-boot-go doctor --root .` 显示实际启动器、JDK 和构建工具路径，不执行构建、不输出环境变量值。`init --root .` 自动发现应用并生成配置，不覆盖旧文件。见[可复制的完整配置示例](docs/project-options.md)，按应用设置 `javaHome`、`debugPort`、`envFile` / `env`，并指定离线 Maven 插件版本。请把私有环境文件加入项目的 `.gitignore`。
