# 404 只给真正命中的补丁套上校验规则

清单里曾经有一个 `id: price` 的旧插件。后来另一个插件也用了这个 ID。此时送来一条写着 `id: price, name: old` 的补丁。若程序同时按 ID 和名称过滤，再拿第一条命中项，就会悄悄改回旧插件。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 404
go test -v ./_work -run '^Test404'
```

打开 `_work/404_patchscope.go`，补全 `PatchReference`。先读[测试输入和预期](../go/learn/404_patchscope_test.go)，再核对[参考实现](../go/learn/404_patchscope.go)。

## 先锁定目标，再验证断言

练习中有两条记录，顺序是 `{price, old, config0}`、`{price, quote, config1}`。`name` 是对当前目标身份的断言，不能用来换目标。

| 补丁 | 找到的当前项 | 目标专用约束 |
| --- | --- | --- |
| 只写 price | quote | config1 |
| 再写 name 为 quote | quote | config1 |
| 再写 name 为 old | quote | 跳过专用规则 |
| 带 insert | 不走普通更新 | 由插入项规则处理 |

1. 先排除插入和缺少 ID 的情况。插入表示增加子项，不应该拿已有行的配置规则套在外层补丁上。
2. 从后向前按 ID 找。遇到首个同 ID 行，就已经确定唯一候选，接下来只能接受或拒绝。
3. 名称不一致时立即返回空引用。不能继续往前寻找一条名字更合适的记录。若末项本身无效，也不能重新启用旧项。

## 用反例检查实现

把名称不符处的 `return ""` 改成 `continue`，测试中针对旧名称的补丁便会错误使用 `config0`。修好后还要区分两件事。通过通用补丁结构检查，只意味着文档接受这种形状。真正执行时，名称不匹配的更新仍然会报出警告并跳过。

## 原版 DSH 怎样处理这一步

- [`indexTargets`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/collect.ts#L239-L252)　沿深度优先次序查看同一 ID 被覆盖或删除的情况，核对组子项与独立 include 子树的可见边界。
- [`target.name`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L143-L154)　原版把插入排除在更新之外，未写名称、空名称和匹配的名称才能进入目标配置的条件分支。
- [`configRef`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L145-L157)　沿引用追到对应 $defs。没有匹配时这条专用规则不生效，但通用补丁结构仍由同一文档校验。

原版在收集完成后建立根目标索引，后来的无效记录可以删除旧目标。课程在遍历时同步维护根目标和次序，include 子项不会出现在根索引。Go 和 TS 的 `patchRule` 将条件写进 JSON Schema 的 `if` 与 `then`。它描述当前有效树，无法预测未来补丁先插入再更新的所有组合。

## 进阶实作　只给真正命中的补丁套上校验规则

```sh
go run ./cmd/learn -deep 404
go test -overlay=./_deep404/overlay.json -v ./internal/launcher -run '^TestDeep404'
```

编辑 `_deep404/schema.go` 中的 `patchRule`。用[进阶断言](../go/internal/launcher/deep404_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/schema.go)和 [TypeScript 的 `patchRule`](../ts/launcher-schema.ts)分别追踪同一个输入。

取实际插件 `dsh-sdk-jsonrpc-server` 的 `startupWaitMs` 字段。匹配目标时负数会被专用规则拒绝。再换成不匹配的名称，负数不再受这一条专用规则约束。检查[进程测试](../tests/cli-launcher.mjs)里独立编译 `$defs.patchList` 的步骤，别把整个条目列表的校验器当成补丁校验器。

[403 插件停用后配置还必须存在吗](403-dormant.md) ← [全书目录](README.md) → [405 已经写出完整的 JSON 为何退出码仍是 1](405-schemaexit.md)
