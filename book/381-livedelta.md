# 381 答案还没完成怎样先看到一小段进度

让回环服务器发送两个合成片段，再扣住正文。等完整消息后才把进度补到终端，最终文本虽然相同，用户在等待时却什么也看不见。

在 `go` 目录运行

```sh
go run ./cmd/learn 381
go test -v ./_work -run '^Test381'
```

在 `_work/381_livedelta.go` 补全 `LiveNote`。先读[用例](../go/learn/381_livedelta_test.go)，再对照[参考实现](../go/learn/381_livedelta.go)。

## 动手跟一次状态变化

1. **什么时候写标题**。找到 `if out.Len() == 0`。不要因为连接已经打开就先写进度标题，真正收到非空内容时才说明有一段新进度。
2. **每次只送新片段**。找到 `out.WriteString(text)`。上游还未返回全部消息时，诊断通道已经能看到这些片段。空字符串不负责关闭当前进度。
3. **关闭前检查末尾**。找到 `if done && out.Len()`。若最后一个片段已经带换行，不要额外制造空行。这里用引号明确显示末尾的控制字符。

## 原版 DSH 在哪里做这件事

- [`streamReasoning`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L113-L128) 注册根任务的实时流，维护是否已开启输出和上次是否已经换行。
- [`reasoning-delta`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L137-L146) 空片段直接忽略，首个非空片段写标题，后续片段接在同一段末尾。
- [`close`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L147-L160) 工具、正文和结束信号会关闭进度段，统计用量不会把一段进度拆开。

## 进阶实作　为连续增量维护开头与换行

```sh
go run ./cmd/learn -deep 381
go test -overlay=./_deep381/overlay.json -v ./internal/headless -run '^TestDeep381'
```

在 `_deep381/projection.go` 重建 [`Stream`](../go/internal/headless/projection.go)，用[进阶测试](../go/internal/headless/deep381_test.go)检查。

定位 `streams the diagnostic`。服务端必须先看见子进程的标准错误输出才放行正文，超时后收到的片段不计成功。沿 [Go 消息流](../go/harness/assistant_stream.go) 和 [TS 消息流](../ts/assistant-stream.ts) 查看合并片段前的通知位置。

对照 [TypeScript 的 `stream`](../ts/headless-output.ts) 和 Go 的 `Stream`，在服务端扣住答案的条件下核对终端是否已经收到片段。

[380 日志有两轮为什么终端只该看见后一轮](380-runwindow.md) ← [全书目录](README.md) → [382 工具参数解析失败时原样保留什么](382-callinput.md)
