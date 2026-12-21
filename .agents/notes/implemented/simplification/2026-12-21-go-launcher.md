# Agent Note: 仓库根目录只发布 Go 启动器

Status: implemented

## Problem

从仓库根目录安装和从构建产物安装会得到不同的命令、权限和配置来源。

## Decision

根目录的清单和语言包是唯一发布入口。插件使用 `h3xwave.spring-boot-go`，只调用 `PATH` 上的 Go 程序，仅读取项目的 `.winc/spring-boot-go.json`。配置格式号与插件版本独立。构建产物和源码安装使用同一目录布局。

## Alternatives considered

并行维护两个入口可以保留更多命令，但会让用户安装到不同的实现。自动导入其他配置可以节省录入时间，但会引入第二套参数语义和隐式状态，因此不提供导入或回退。

## Consequences

用户需要显式配置 Maven 应用，并确保启动器在 `PATH` 上。插件不修改项目以外的配置。集成测试先核对清单与程序的版本，再验证 Maven 构建和实际启动。构建与下载见[分发约定](../process/2026-12-21-go-distribution.md)。
