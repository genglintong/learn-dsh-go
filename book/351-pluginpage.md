# 351 五行清单怎样分三次取完

团队装了五个插件。把整份清单一次塞进上下文当然可行。换成几百个插件时，模型也许只想找库存那一行。先做一个能停下来的读取器，让模型在没找到时拿到下一次查询的起点。

在 `go` 目录运行

```sh
go run ./cmd/learn 351
go test -v ./_work -run '^Test351'
```

在 `_work/351_pluginpage.go` 补全 `InventoryCut`。先读[用例](../go/learn/351_pluginpage_test.go)，再对照[参考实现](../go/learn/351_pluginpage.go)。

## 先用笔把清单切开

把五个名字写成 `a b c d e`。第一次给起点零，页长二。Go 中 `rows[0:2]` 取走编号 0 和 1，右端本身不包含在内。第二页从 2 开始，第三页只剩一个名字。

| 起点 | 区间 | 读到 | 下一起点 |
| --- | --- | --- | --- |
| 0 | [0, 2) | a b | 2 |
| 2 | [2, 4) | c d | 4 |
| 4 | [4, 5) | e | 无 |
| 7 | [5, 5) | 空 | 无 |

先在函数开头挡住负数和不合法页长。再把过大的偏移收回到末尾，右边界使用“起点加上能取到的数量”。如果先算 `offset + limit` 再取小值，接近整数上限时加法可能已经溢出。在这个练习里用 `-1` 表示结束，真实响应要写 `null`。

## 进阶实作　校验数字后再转成 Go 切片下标

```sh
go run ./cmd/learn -deep 351
go test -overlay=./_deep351/overlay.json -v ./internal/plugin -run '^TestDeep351'
```

在 `_deep351/tool.go` 重建 [`ParseWindow`](../go/internal/plugin/tool.go)，用[进阶测试](../go/internal/plugin/deep351_test.go)检查。

## 为什么还要校验一次

原版 DSH 在工具定义里把 [`offset`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L98-L100) 标成数字，`1.5` 也符合这个类型。调用时的 [`Number.isInteger`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L123-L129) 要求它是整数、从零开始，页长必须在 1 到 100 之间。只有没有传页长才用 25，明确给零会报错。

Go 的通用 JSON 参数会把数字放进 `float64`。若一进函数就用 `int` 强转，`1.5` 就悄悄成了 1。进阶测试还给了一个远大于机器整数范围的起点。先验证整数性，直到看见实际切片长度才有足够信息做安全转换。对照 [TS 的 page](../ts/sdk-plugin-tool.ts)，它使用数组的 `slice` 收住过大的起点。最后回到 [`nextOffset`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L130-L139)，代入第三页的 4 和 1，确认客户端知道何时停下来。

[350 为什么查看插件也要先问一次](350-checkaccess.md) ← [全书目录](README.md) → [352 同一份清单为何要返回两种形状](352-toolview.md)
