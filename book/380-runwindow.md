# 380 日志有两轮为什么终端只该看见后一轮

历史里已经有一次库存回答，恢复后又有子任务报告。若把整个日志直接投影，新进程就会输出旧答案和其他任务的进度。

在 `go` 目录运行

```sh
go run ./cmd/learn 380
go test -v ./_work -run '^Test380'
```

在 `_work/380_runwindow.go` 补全 `RunWindow`。先读[用例](../go/learn/380_runwindow_test.go)，再对照[参考实现](../go/learn/380_runwindow.go)。

## 动手跟一次状态变化

1. **先保存本轮分界**。找到 `if e.Owner != id`。序号是单个会话的追加位置。只有会话身份和序号都符合，才可能成为本轮输出。
2. **等待根回合开始**。找到 `if e.Kind == "start"`。恢复时先来一条旧的结束记录并不代表新任务结束。没有看到新的开始就不要沿用它。
3. **只交付本轮事件**。找到 `return seen`。这段练习把两个过滤层合并展示。原版的结果折叠检查序号，机器行订阅检查会话对象。

## 原版 DSH 在哪里做这件事

- [`firstSeq`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L375-L382) 先应用权限变更，再记下本次序号并选择机器输出或即时诊断。
- [`summarize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L90-L103) 折叠结果前过滤旧序号，只在本轮确实收到回合开始后更新答案与原因。
- [`onSessionEvent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L256-L266) 机器输出订阅只接收目标会话的事件，回合与步骤分别产生状态行。

## 进阶实作　把根会话新事件投影成独立输出

```sh
go run ./cmd/learn -deep 380
go test -overlay=./_deep380/overlay.json -v ./internal/headless -run '^TestDeep380'
```

在 `_deep380/projection.go` 重建 [`Observe`](../go/internal/headless/projection.go)，用[进阶测试](../go/internal/headless/deep380_test.go)检查。

把练习的起点从 4 调成 6。即使第 6 条是根会话的新回答，窗口里也没有开始事件。注意 Go 观察内部序号，TS 读取减一后的外部序号，同一条事件的两个数字不能直接混用。

对照 [TypeScript 的 `observe`](../ts/headless-output.ts) 和 Go 的 `Observe`，画出归属、起始序号和回合开始三个筛选条件。

[379 同一个会话号为什么换目录就不能继续](379-adopt.md) ← [全书目录](README.md) → [381 答案还没完成怎样先看到一小段进度](381-livedelta.md)
