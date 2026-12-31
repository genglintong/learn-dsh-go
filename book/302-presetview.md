# 302 预设详情里哪些字段可以发给客户端

插件作者想知道分组里有哪些工具，于是界面增加了查看预设的按钮。第一次实现直接把 YAML 发回去。后来有人在停用的扩展里放了一条内部备注，按钮也把它显示出来。即使插件从没有运行，读取配置这个动作本身仍可能泄露内容。

在 `go` 目录运行

```sh
go run ./cmd/learn 302
go test -v ./_work -run '^Test302'
```

在 `_work/302_presetview.go` 补全 `PublicPresetRow`。先读[用例](../go/learn/302_presetview_test.go)，再对照[参考实现](../go/learn/302_presetview.go)。

## 只用虚构备注复现

在一个组里放两条普通行。第一条给工具加上 `ownerMemo`，第二条禁用并放一条叫 `internal` 的参数。用纸盖住两个参数块，仍然能数出组里有几个插件、分别叫什么。现在我们知道对外展示需要保留哪部分了。

1. 从空对象开始。只取字符串形式的编号和模块名。
2. 遇到组才把 `config` 当成子项列表。递归处理每一行，建立新的数组。
3. 走到叶子就停止，不复制叶子的 `config`。把新对象里的名称改掉，再确认原对象没有被写穿。

实际接口还保留布尔开关。遇到动态条件只返回“待定”标记。检查另一个出口也很重要，清单里的 `condition` 可能带着原始表达式。

## 进阶实作　从允许展示的字段重建树

```sh
go run ./cmd/learn -deep 302
go test -overlay=./_deep302/overlay.json -v ./internal/preset -run '^TestDeep302'
```

在 `_deep302/registry.go` 重建 [`filteredRows`](../go/internal/preset/registry.go)，用[进阶测试](../go/internal/preset/deep302_test.go)检查。

## 读原稿和给外部查看

原版 DSH 的 [`readDocument`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L245-L256) 使用 [`stringifyEntryYaml`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L250-L256) 保留加载器方言，目的是读回完整声明。[`compositionInventory`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L414-L424) 在已挂载树和静态定义之间选择，能在挂载失败时继续解释结构。

课程保留可信代码使用的 `ReadDocument`。对外的 [Go 控制器](../go/cmd/dsh/sdk_presets.go)调用 `PublicDocument` 与 `PublicInventory`，[TypeScript 注册表](../ts/preset.ts)也有相同的过滤步骤。查看用的文档缺少参数，不能拿去覆盖原配置。

[回归测试](../tests/sdk-preset-host.mjs)同时检查关闭行、子组、表达式和未识别字段。这条规则仍把编号、模块名、标题与描述视为可展示文字。不要把私密信息写进这些字段。

[301 只在第一句话之前允许切换](301-presetswitch.md) ← [全书目录](README.md) → [303 不把工具列给模型就够了吗](303-presettools.md)
