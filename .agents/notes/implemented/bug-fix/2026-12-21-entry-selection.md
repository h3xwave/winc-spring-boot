# Agent Note: 同模块入口按文件和默认选择消歧

Status: implemented

## Problem

非主类文件只能定位到模块。多个入口并列时，按排序取第一个可能把调试器连到另一应用；POSIX 工具栏即使打开另一主类也会选错。

## Decision

自动启动优先匹配已发现的当前主类。否则只看包含当前文件的最深入口模块（含根模块），并列时只接受候选中已保存的默认入口，仍不唯一就报错。显式选择和右键运行不走该规则。

## Alternatives considered

总是优先项目默认入口方便重跑，但会越过当前模块。并列就一律报错不依赖保存状态，却让已选过默认入口的用户反复选择。

## Consequences

同模块多入口首次使用时可能需要手动选择。`sh tests/entry-selection.sh` 用模拟 Gradle Wrapper 检查 Java、Kotlin、根模块和嵌套模块；Git for Windows 下还调用 Windows PowerShell。
