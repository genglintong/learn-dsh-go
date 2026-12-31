# 167 同一段结果为什么有三种长度

## 为什么结果含有表情就截错了

总价算完了，商品名里有一只梨。拿结果里的 `价🍐7` 做实验，暂时去掉 JSON 的引号。你在手机上看到三个字符，在 Go 中用 `len` 会得到 8，原版 JavaScript 的 `length` 又会得到 4。想要和原版在同一处截断，先把单位说清楚。

在 `go` 目录运行

```sh
go run ./cmd/learn 167
go test -v ./_work -run '^Test167'
```

在 `_work/167_flowclip.go` 补全 `PreviewJSON`。先读[用例](../go/learn/167_flowclip_test.go)，再对照[参考实现](../go/learn/167_flowclip.go)。

## 画出每个字符占用的格子

| 片段 | UTF-8 字节 | Unicode 码点 | UTF-16 码元 |
| --- | --- | --- | --- |
| 价 | 3 | 1 | 1 |
| 🍐 | 4 | 1 | 2 |
| 7 | 1 | 1 | 1 |

1. 把上限设为 3。按字节截只留下第一个字，按码点截得到整段。要保留价格和梨并报告还剩 1 个单位，就要按第三列数。
2. 写出 `utf16.Encode([]rune(text))`，在这个切片上限制范围，再解码。把上限调到 2，正好切开代表一只梨的两个码元。Go 的解码器会显示替代字符，原版字符串切片可以暂存一个未配对的代理项。这个边界仍有表示差异。
3. 回到完整输入。引号、缩进和换行也参与计算。计数完成后再加标题和截断说明。不要用裁过的文本继续算钱，程序需要的是完整返回对象。

## 原版 DSH 哪一层负责裁剪

从 [`maxResultChars`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L61-L66) 找到默认值，沿 [`renderResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L241-L248) 核对先格式化再切片的顺序。沿着 [`jobOutcomeOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L221-L235) 看后台运行完成后是否也使用这个函数。这里控制的是工作流结果的显示长度，后面通知能容纳多少字节还有另一道限制。

## 进阶实作　按原版长度裁剪结果预览

```sh
go run ./cmd/learn -deep 167
go test -overlay=./_deep167/overlay.json -v ./internal/workflow -run '^TestDeep167'
```

在 `_deep167/config.go` 重建 [`clip`](../go/internal/workflow/config.go)，用[进阶测试](../go/internal/workflow/deep167_test.go)检查。

对比 [Go 的 clip](../go/internal/workflow/config.go) 与 [TS 的 render](../ts/workflow-config.ts)。再看 [Go 的工作流工具](../go/cmd/dsh/sdk_workflow.go)，当脚本从 `run_code` 发起时，`ProgramValue` 保留可继续计算的对象，`Text` 负责显示。给很小的展示额度，两个出口仍应各司其职。

[166 脚本算到一半失败，父会话收到什么](166-flowreturn.md) ← [全书目录](README.md) → [168 只有两个空位，第三个子任务去哪等](168-flowslots.md)
