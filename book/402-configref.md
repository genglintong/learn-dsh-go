# 402 同一插件出现两次需要几份定义

价格插件被两个分店使用。每家店都要在导出结果里留下一个位置，但如果校验规则相同，读者需要维护两份完全一样的配置定义吗？再加入一个没有配置的已知插件，以及一个从未识别的插件，观察它们分别改变什么。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 402
go test -v ./_work -run '^Test402'
```

打开 `_work/402_configref.go`，补全 `ConfigRefs`。先读[测试输入和预期](../go/learn/402_configref_test.go)，再核对[参考实现](../go/learn/402_configref.go)。

## 把条目位置和定义编号拆开

`$defs` 是 JSON Schema 存放复用定义的地方。`$ref` 像一条指向定义的地址。`config0` 表示第一次收集到的专用配置规则，与业务 ID、插件在列表中的位置都无关。

练习将 `quote` 和 `tax` 登记为有配置，`agent` 登记为没有配置，不登记 `new`。

| 顺序 | 输入名 | 返回引用 | 新增定义 | 此刻完整 |
| --- | --- | --- | --- | --- |
| 1 | tax | config0 | 是 | 是 |
| 2 | agent | unknownConfig | 否 | 是 |
| 3 | quote | config1 | 是 | 是 |
| 4 | tax | config0 | 否 | 是 |
| 5 | new | unknownConfig | 否 | 否 |

1. 用 `hasConfig, known := declared[name]` 获取两个独立事实。只看第一个布尔值会混淆表中的第二行和第五行。
2. 遇到有声明的插件时查本次的 `refs`。只为新定义编号，编号由已分配的数量决定。
3. 每次都追加一条引用。处理未知项时将整份文档标为不完整，继续看下一项。

## 用反例检查实现

一个常见错误是预先遍历 Go 的 map 编号。Go 不承诺 map 的遍历顺序，`tax` 可能不再获得第一号定义。修复方法是沿有效条目列表分配。交换 `tax` 和 `quote` 的输入顺序，结果中第一个有声明的项依旧拿到 `config0`。

## 原版 DSH 怎样处理这一步

- [`configOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/collect.ts#L199-L221)　对比插件加载失败与成功但没有 Config 的处理。两者都可能没有专用定义，却只有前者需要报告错误。
- [`projections.get`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L78-L96)　从原生声明对象查映射，再看首次命中时如何按已生成数量分配 config 编号，避免同一声明重复投影。
- [`limitations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L95-L109)　即使得到 configRef，投影限制仍可能令该项成为 partial。按所在路径留下提示，调用者才知道哪里要复查。

原版用原生声明对象作为复用键，允许同名插件因解析环境不同拥有多份声明。课程对固定目录按包名复用，未执行第三方模块。这里还要分清两个维度，`dsh-agent-preset` 可以拿到自身 Schema，收集它管理的子树时仍有错误。`dsh-tool-document` 则能生成定义，但正则约束无法无损投影，条目标为 `partial`。TS 的 `register` 和 Go 一样分别保留引用和诊断。

## 进阶实作　同一插件出现两次需要几份定义

```sh
go run ./cmd/learn -deep 402
go test -overlay=./_deep402/overlay.json -v ./internal/launcher -run '^TestDeep402'
```

编辑 `_deep402/schema.go` 中的 `register`。用[进阶断言](../go/internal/launcher/deep402_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/schema.go)和 [TypeScript 的 `register`](../ts/launcher-schema.ts)分别追踪同一个输入。

在进阶测试里先重复两次 `sdk-app`，再放入 `agent-preset`、`tool-document` 和未知插件。数 `configN` 的新增次数，接着查看 `notes`，解释为什么只统计 `status == "schema"` 无法证明整份文档完整。

[401 两个分店能否引用同一份价格表](401-filestack.md) ← [全书目录](README.md) → [403 插件停用后配置还必须存在吗](403-dormant.md)
