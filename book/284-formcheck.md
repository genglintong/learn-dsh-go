# 284 一批修改应该在哪一步校验

用户一口气改了商品名称和分数。第一步合法，第二步把分数改成 21，超过允许的上限 20。用户得到一条错误消息。此时重新打开设置页，应该看见哪一个名字？

在 `go` 目录运行

```sh
go run ./cmd/learn 284
go test -v ./_work -run '^Test284'
```

在 `_work/284_formcheck.go` 补全 `CheckSetting`。先读[用例](../go/learn/284_formcheck_test.go)，再对照[参考实现](../go/learn/284_formcheck.go)。

## 找到提交点

先在内存里保存一份原值。整批动作只改变候选，原值继续供其他地方读取。所有动作应用完，再检查候选是否完整和合法。

| 初始分数 | 同一批次的变化 | 最终结果 |
| --- | --- | --- |
| 4 | 20 → 21 | 拒绝，仍为 4 |
| 4 | 21 → 20 | 接受，最终为 20 |
| 4 | 20 → 7，同时名称为空 | 拒绝，仍为 4 |

练习用完整商品快照表达每次覆盖，并把空名称视为无效。生产路径对每条操作都要先检查路径权限与数组下标。只有数据类型、范围等最终候选校验可以推迟。不能借第二行去提交一条越界路径，指望后续操作帮它修好。

## 进阶实作　校验生效前的完整配置

```sh
go run ./cmd/learn -deep 284
go test -overlay=./_deep284/overlay.json -v ./internal/settings -run '^TestDeep284'
```

在 `_deep284/schema.go` 重建 [`resolve`](../go/internal/settings/schema.go)，用[进阶测试](../go/internal/settings/deep284_test.go)检查。

## 原版 DSH 把检查拆在三处

输入先到 [`cloneJsonShaped`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L134-L149)。JavaScript 的循环引用、日期实例和非有限数不应被悄悄改成别的值。[TypeScript 的 cloneData](../ts/settings-schema.ts) 会检查普通对象和访问栈。Go 在进入写入流程前复制 JSON 数据，直接用 Go 测试传入无穷大或循环 map，观察返回的错误里没有原值。

接着 [`change`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L391-L400) 一次构造完整候选。最后到编辑器的 [`resolveConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L183-L192)，由活动插件检查完整配置。课程只实现常见数据类型、数值范围、缺省和必填等约束，插件仍可以附加自己的验证。没有执行任意转换函数。

做完进阶再运行 `go test ./internal/settings -run '^TestSettingsInvalid$' -v`。除了错误本身，测试还会确认旧视图和旧版本保持原样。只验证“看到了错误”，无法发现前半笔数据已经写入。

[283 改了主题色为什么地址还在](283-coldfields.md) ← [全书目录](README.md) → [285 同一个模型为什么不显示两页](285-autopage.md)
