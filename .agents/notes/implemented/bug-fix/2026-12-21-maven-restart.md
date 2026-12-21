# Agent Note: 重跑保留 Maven 启动模式

Status: implemented

## Problem

只用构建工具启动过的工程没有直启缓存，重跑会失败或选中另一次直启留下的依赖。

## Decision

构建工具模式重跑调用模块的 `spring-boot:run`，明确提示 Maven 可能编译。直启的重跑仍不运行 Maven。

## Alternatives considered

切换到直启可以跳过构建，但会绕开插件的启动参数和生命周期。仅报错要求切换模式则不能完成重跑。

## Consequences

不再依赖其他模式的产物，代价是重跑速度取决于项目。两端工作目录测试在无直启缓存时断言仍执行 Maven 目标。
