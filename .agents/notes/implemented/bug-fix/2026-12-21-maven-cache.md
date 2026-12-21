# Agent Note: Maven 直启缓存的有效期

Status: implemented

## Problem

POM 未变时切换构建 Profile，编译使用新依赖，但 JVM 仍可读取旧列表。分别写入的 runtime 和 system 文件也可能只有一份成功。

## Decision

缓存记录模块路径、Wrapper 设置及可用性、Maven 命令偏好、有序的构建 Profile 和实际导出内容。导出前使标记失效，所需文件全部生成后才写标记。快速重跑遇到缺失、过期或不匹配的缓存要求普通启动，不自动编译。

子模块普通运行始终在同一次 `-pl … -am compile` 中导出依赖，由 Maven 解析当次参与构建的模块。快速重跑核对导出快照，防止另一个应用的 `-am` 改写本模块列表。标准 `target/classes` 依赖缺失时拒绝启动。

## Alternatives considered

按 Profile 保留多份列表切换更快，但字节码只有一个输出目录，不能据此安全复用旧产物。每次强制重新编译则违反快速重跑的约定。

按文件名或 groupId 与 artifactId 强制替换 JAR 可以绕开部分旧依赖，但会错误覆盖其他版本、分类器和未参与构建的模块。以 Maven 在当前编译中选择的输出为准，不改写 Maven 主动选用的制品。

## Consequences

升级后必须普通启动一次。子模块普通启动多执行导出目标，换取对动态激活模块的支持。外部 Maven 设置和环境激活的 Profile 不在快速重跑标记内。`sh tests/maven-cache.sh` 覆盖双作用域、配置切换及失败后重跑。`python tests/maven-reactor.py` 对比仓库旧 JAR 与同版本工作区输出，验证列表被覆盖和模块被清理后拒绝快速重跑。
