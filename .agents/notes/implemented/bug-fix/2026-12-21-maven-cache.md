# Agent Note: Maven 直启缓存的有效期

Status: implemented

## Problem

POM 未变时切换构建 Profile，编译使用新依赖，但 JVM 仍可读取旧列表。分别写入的 runtime 和 system 文件也可能只有一份成功。

## Decision

缓存记录模块路径、Wrapper 设置及可用性、Maven 命令偏好和有序的构建 Profile。导出前使标记失效，所需文件全部生成后才写标记。快速重跑遇到缺失、过期或不匹配的缓存要求普通启动，不自动编译。

## Alternatives considered

按 Profile 保留多份列表切换更快，但字节码只有一个输出目录，不能据此安全复用旧产物。每次强制重新编译则违反快速重跑的约定。

## Consequences

升级后必须普通启动一次。外部 Maven 设置和环境激活的 Profile 不在标记内。`sh tests/maven-cache.sh` 覆盖双作用域、配置切换及失败后重跑。
