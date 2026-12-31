# 144 先返回的结果为什么排在后面

## 如果按完成时间排序

上一章可以辨认助手是否还在等待。现在让它发出两次调用，`a` 问单价，`b` 问数量。数量先返回 6，单价后返回 7。若你从“完成队列”依次取数填进“请求队列”，笔记就会写成单价 6、数量 7。乘积仍然是 42，看最终答案甚至找不到这个错误。

在 `go` 目录运行

```sh
go run ./cmd/learn 144
go test -v ./_work -run '^Test144'
```

在 `_work/144_toolpairs.go` 补全 `ResultOrder`。先读[用例](../go/learn/144_toolpairs_test.go)，再对照[参考实现](../go/learn/144_toolpairs.go)。

## 先留位置，再绑定结果

用切片负责展示顺序，用 `map[string]int` 把本回合的调用编号映射到切片下标。按下面顺序单步走一遍。

| 读到的事件 | 位置表 | 切片 |
| --- | --- | --- |
| 发起 a | a→0 | pending |
| 发起 b | a→0，b→1 | pending，pending |
| 收到 b | 保持 | pending，6 |
| 收到 a | 保持 | 7，6 |

现在把新回合的 `start` 插在最后两行之间。清空表后，之前的切片仍保存着第一回合的记录。迟到的 a 找不到位置，追加 `unknown`。故意去掉 `clear` 再跑测试，旧行就会被新回合改写。别忘了用双返回值查表，第一个有效下标恰好是 0。

## 原版 DSH 如何把一回合排成一页

[`collectTurns`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L103-L119) 逐个消费事件，回合结束时解除当前绑定。工具返回按 [`toolCallId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L146-L158) 找回原条目，展示状态和错误都记到那里。只有符合 [`finalReplyIndex`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L166-L170) 的末条回答能独立展开。用户输入会让之前积累的步骤先结算，[`collapsibleSection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L172-L176) 数的是折叠片段数，一次调用和它的返回只占一项。

## 进阶实作　把工具结果放回发起位置

```sh
go run ./cmd/learn -deep 144
go test -overlay=./_deep144/overlay.json -v ./internal/sessionexport -run '^TestDeep144'
```

在 `_deep144/markdown.go` 重建 [`collectTurns`](../go/internal/sessionexport/markdown.go)，用[进阶测试](../go/internal/sessionexport/deep144_test.go)检查。

正式 Go 代码让切片与映射指向同一个 `*entry`。如果改成保存结构体副本，更新映射不会改变已排好的行。[TS 的 turns](../ts/export-markdown.ts) 用对象引用保持这条关联。给工具传一条空结果和一次尚未返回的调用，页面应该分别显示 `(no output)` 和 `(no result recorded)`。格式化器能展示孤立结果，不代表日志恢复器接受任意乱序事件。

[143 导出一份能读的会话记录](143-viewblocks.md) ← [全书目录](README.md) → [145 一段工具输出如何截断后面的回答](145-mdfence.md)
