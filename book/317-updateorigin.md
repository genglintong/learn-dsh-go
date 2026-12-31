# 317 列出更新之前先证明旧版能装回去

一个名字叫 `stock` 的依赖，真正指向 `npm:other`。现在软件源返回了更高版本的 `stock`。如果自动替换，新装的可能是另一个项目。更棘手的是，旧包已经卸下才发现没有留下可供重装的来源。

所以先倒过来问一次。现在如果操作失败，手里的资料够把旧状态找回来吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 317
go test -v ./_work -run '^Test317'
```

在 `_work/317_updateorigin.go` 补全 `Replaceable`。先读[用例](../go/learn/317_updateorigin_test.go)，再对照[参考实现](../go/learn/317_updateorigin.go)。

## 先不要接触磁盘

第一步只看宿主清单。当前配置是否安装过这个包？组件是否在保护范围内？假设一个包提供管理器自己依赖的功能，把它卸载可能让后续恢复动作无从执行。遇到受保护项应当停在这一步。

第二步把 `stock@1.0.0` 的安装名前缀去掉，检查余下的声明。把它换成 `stock@npm:other`，虽然开头相同，冒号却表示还有一层别名。小题仅允许继续核对第一种形式，指向其他名称的依赖也要停下。

## 进阶实作　在发起更新前证明替换资格

```sh
go run ./cmd/learn -deep 317
go test -overlay=./_deep317/overlay.json -v ./internal/plugin -run '^TestDeep317'
```

在 `_deep317/versions.go` 重建 [`PlanUpdate`](../go/internal/plugin/versions.go)，用[进阶测试](../go/internal/plugin/deep317_test.go)检查。

把完整输出视为一份替换前的记录。它至少要能回答旧包的实际版本、管理者、来源类别。先检查当前配置直接安装的第三方包，再验证实际版本是合法语义版本。

- 普通注册表声明要求包名相同并保留安装版本。旧范围 `^1` 可能匹配多个版本，恢复时要知道当初装的具体版本。
- Git 声明沿用[第 310 章](310-pluginorigin.md)的来源键。保留含完整提交的声明，分支名 `main` 无法提供同样的保证。

把进阶测试中 `readOnlyReason` 的赋值移到最开始。即使版本和来源都没问题，结果也应当拒绝。

## 原版 DSH 在哪里把关

[`updateRefusal`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L188-L195) 先核实安装归属和管理职责。[`installed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L195-L200) 再检查当前版本并尝试固定提交的路径，最后 [`parsedForRegistry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L199-L205) 核实注册表名称和别名。[课程 TS](../ts/plugin-versions.ts)和 Go 都会在这个阶段给出目标或拒绝。这里验证的是恢复资料是否够用。远端是否仍然提供旧版本、失败后真正恢复了哪些文件，需要后面的变更实验再回答。

[316 为什么候选版本十一排在二前面](316-nextrelease.md) ← [全书目录](README.md) → [318 本地有源码为什么仍然找不到官方包](318-officialtarget.md)
