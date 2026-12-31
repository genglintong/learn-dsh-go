# 277 页面上的值究竟从哪里来

分数框显示 4。当前用户写过 4，还是店铺继承了 4，抑或程序恰好默认 4？当用户按下“恢复默认”时，单看这个数字答不出来。

在 `go` 目录运行

```sh
go run ./cmd/learn 277
go test -v ./_work -run '^Test277'
```

在 `_work/277_formlayers.go` 补全 `FormLayers`。先读[用例](../go/learn/277_formlayers_test.go)，再对照[参考实现](../go/learn/277_formlayers.go)。

## 用指针留住“没有填”

练习里的 `*int` 既能表示一个整数，也能用 `nil` 表示没有提供。别的语言可以用可选类型，或者检查字典里是否存在这个键。试着把读取顺序写在纸上。

| 程序默认 | 继承层 | 用户层 | base | value | user 里有分数 |
| --- | --- | --- | --- | --- | --- |
| 7 | 4 | 0 | 4 | 0 | 有 |
| 7 | 4 | 缺席 | 4 | 4 | 无 |
| 7 | 缺席 | 缺席 | 7 | 7 | 无 |

先把继承层单独求值，得到 `base`。在当前配置上求值得到 `value`。`user` 则保留用户补丁原本提供的部分。如果把三个视图都从最终配置复制，第三行会让用户看见一个从未设置过的覆盖项。

再把判定改成 `user != nil && *user != 0`。第一行立刻失败。这里允许零是为了看清“缺席”，稍后进阶夹具的商店分数另有 1 到 20 的约束。

## 进阶实作　单独投影每一层

```sh
go run ./cmd/learn -deep 277
go test -overlay=./_deep277/overlay.json -v ./internal/settings -run '^TestDeep277'
```

在 `_deep277/schema.go` 重建 [`Project`](../go/internal/settings/schema.go)，用[进阶测试](../go/internal/settings/deep277_test.go)检查。

## 原版 DSH 为什么分别读三次

[`inheritedConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L213-L220) 处理一个麻烦情形。假设字段必须填写，可这个值只存在用户层。单独解析继承层会失败，原版保留这一层的原始值，仍有可能展示其余字段。[`projectForm`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/schema.ts#L59-L67) 负责按可编辑模式选取键，符号表达式作为整体保留。[`effectiveConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L319-L331) 附近可以看见三份数据不同的来源。

在 [TypeScript 的表单投影](../ts/settings-schema.ts) 和 Go 的 `Project` 中试验 `page.host`。它应该在插件原始配置中存在，却从三个视图中一起消失。Go 与 TS 课程端不执行配置里的 JavaScript 表达式。原版还会解析继承层的插值，所以这一步只对照普通数据和投影边界。

[276 哪些字段允许在线修改](276-livefields.md) ← [全书目录](README.md) → [278 默认值也可能把内容带出去](278-formdefaults.md)
