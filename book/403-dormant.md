# 403 插件停用后配置还必须存在吗

有人为节省配置把停用插件的 `config` 删了。普通插件可以通过，同样是停用状态的商品组却被拒绝。是不是校验器前后矛盾？先区分插件自己的要求和装配器对组结构的要求。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 403
go test -v ./_work -run '^Test403'
```

打开 `_work/403_dormant.go`，补全 `NeedsConfig`。先读[测试输入和预期](../go/learn/403_dormant_test.go)，再核对[参考实现](../go/learn/403_dormant.go)。

## 先回答“必须出现吗”

当 `group: true` 时，补丁查找会进入子列表。即使插件暂时不工作，列表也得存在。`disabled` 是表达式时，导出阶段不能求值，模型化时允许它进入停用分支。

| 声明要求配置 | 强制成组 | 停用方式 | 可省略 config |
| --- | --- | --- | --- |
| 是 | 否 | 未停用 | 否 |
| 是 | 否 | true | 是 |
| 是 | 否 | 表达式 | 是 |
| 否 | 是 | true | 否 |

1. 在 `NeedsConfig` 里先判断强制组。若为真，结构校验一定要求提供列表。
2. 再处理明确停用和停用表达式。小练习只回答字段能不能缺席，不执行表达式。
3. 如果以上条件都没有命中，就使用插件声明自己的要求。进一步问，若用户已经写了值，内容还要不要校验？这个问题需要进阶题的规则对象来回答。

## 用反例检查实现

把停用判断放在组判断之前，表格最后一行会变成可省略。恢复顺序后，再试一条 `{name: "cordis:group", group: true, disabled: true, config: []}`。这里提供了一个空列表，已满足结构要求。把它换成整数 0，再有这个字段也不能通过。

## 原版 DSH 怎样处理这一步

- [`groupRule`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L128-L138)　先读独立的 group 条件。只要 group 为真就要求出现 config 列表，插件停用也不能解除结构约束。
- [`dormant`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L111-L119)　沿 disabled、表达式和非强制组这几个条件，确认缺少 disabled 字段本身不会被当成停用。
- [`requiredConfigs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L119-L128)　比较普通插件与树载体在停用时的校验分支。可以省略某个字段，不代表显式传入的任意内容都合法。

原版文档里有独立的 `groupRule`，同时为每个已收集的插件生成按名称选择的条件。Go 和 TS 的 `entryRule` 只构造后一部分，外层文档函数还会补上强制组的总规则。停用的普通插件仍要检查显式给出的值，停用且没有强制成组的树载体可跳过子项声明校验。

## 进阶实作　插件停用后配置还必须存在吗

```sh
go run ./cmd/learn -deep 403
go test -overlay=./_deep403/overlay.json -v ./internal/launcher -run '^TestDeep403'
```

编辑 `_deep403/schema.go` 中的 `entryRule`。用[进阶断言](../go/internal/launcher/deep403_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/schema.go)和 [TypeScript 的 `entryRule`](../ts/launcher-schema.ts)分别追踪同一个输入。

先查看进阶测试构造的条件，再跟到 [Ajv 消费者测试](../tests/cli-launcher.mjs)中的 `validate entry and patch schemas`。让同一条记录依次缺失、停用、强制成组。真正执行 JSON Schema 校验可以发现“规则对象形状对，但条件没有约束力”的错误。

[402 同一插件出现两次需要几份定义](402-configref.md) ← [全书目录](README.md) → [404 只给真正命中的补丁套上校验规则](404-patchscope.md)
