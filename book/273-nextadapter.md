# 273 请求正在路上还能切换模型吗

向模型问三件商品多少钱。请求已经发出，用户这时选择了新模型。旧模型稍后返回工具调用。工具算完总价，把结果交给谁继续回答？这个问题逼我们给“当前”加一个时间范围。

在 `go` 目录运行

```sh
go run ./cmd/learn 273
go test -v ./_work -run '^Test273'
```

在 `_work/273_nextadapter.go` 补全 `StepChoice`。先读[用例](../go/learn/273_nextadapter_test.go)，再对照[参考实现](../go/learn/273_nextadapter.go)。

## 分清一轮对话里的两次调用

模型先向工具要数据，拿到结果才能给最终回答。用户只问了一次，模型却发起了两次调用。把它们分别叫作第一步与第二步。练习中的 `active` 跟着步骤走，`waiting` 表示下一步应该采用哪个模型。

| 时点 | 正在使用 | 等待采用 |
| --- | --- | --- |
| 第一个请求已发出 | a | 空 |
| 第一次点击 | a | b |
| 接着又点了一次 | a | c |
| 第二步开始 | c | 空 |

把当前值与等待值合成一个变量试试。接到点击立刻替换，会让第一步后续的错误重试、图片策略或请求记录和原请求对不上。只在整个对话轮次开始时读一次，又会让第二步错过选择。需要给每一步固定自己的适配器。

## 进阶实作　在步骤边界一次接管完整路由

```sh
go run ./cmd/learn -deep 273
go test -overlay=./_deep273/overlay.json -v ./cmd/dsh -run '^TestDeep273'
```

在 `_deep273/sdk_model_host.go` 重建 [`adoptChoiceLocked`](../go/cmd/dsh/sdk_model_host.go)，用[进阶测试](../go/cmd/dsh/deep273_test.go)检查。

## 让测试决定请求什么时候回来

从 [跨进程实验](../tests/sdk-default-model.mjs) 中的 `switches at a step boundary` 开始。回环服务收到第一条请求就停住。测试确认服务器已经收到请求后，调用 `session/selectModel`，随即检查服务器仍然只有一条请求。随后放开屏障，返回一次 `catalog_total` 工具调用。第二条请求使用新模型，输出上限从 1200 变为 2048。

```sh
npm run build
node --test --test-name-pattern='SDK model host .* switches at' tests/contract.mjs
```

在仓库根目录运行。检查的不仅是模型名称，还包括请求头的次序和重启后的选择。去掉 [Go 循环](../go/harness/runtime.go) 中给步骤绑定适配器的分支，日志可能已经写成新模型，HTTP 实际却仍使用老模型。

## 原版 DSH 在哪一步冻结选择

[`select`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts#L113-L120) 先给会话追加已选事实。[`preStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L285-L298) 在准备具体步骤时读取一次选择，再经 [`modelSelection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L295-L310) 和工具、系统提示一起进入本步。课程用 `nextChoice` 暂存已绑定的适配器，在边界整体交接。[TS 的循环](../ts/runtime.ts) 也把接纳放在当前步骤的重试循环外。

内存里的等待值交接完毕时，会话投影仍可能保留待用记录。必须有匹配的请求头，日志才知道这次选择真的被用了。下一章专门看这一层。

[272 同名模型的两种强度能互借吗](272-choiceroute.md) ← [全书目录](README.md) → [274 重启后新旧会话为什么用不同模型](274-choicereplay.md)
