# 34 两条消息已经出队，模型还没开始

把上一章的算税要求拆成两条。a 是“按含税价”，b 是“保留两位小数”。`price` 的第一个模型请求刚结束，下一步需要带上两条输入。队列里还有另一位同事排在后面的 c。这时进程退出了。

重启时看到 `next-step=[]`，`next-turn=[c]`。如果只看两个队列，似乎下一件事就是 c。先把日志多读两行。

## 1　空队列能证明什么

```text
step/end              step=1
agent/inbox/spliced   target=next-step start=0 removedCount=2 inserted=[]
                      ← 进程退出
```

这里用的是事件摘要。往前找两条 `inserted` 记录可以知道删掉的是 a、b。日志里没有第二个 `step/start`。这两条已经被提出来准备使用，却还没有迈过真正的消费点。下面用“认领”称这个状态。

原版 DSH 的 [`claim`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L194-L207) 先拿走全部 `next-step`。如果这一步还需要从 `next-turn` 取一个请求，才顺手取一个。两次取出都必须留痕。读 [`foldInboxSplice`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L61-L83) 时，把 `outcome: "canceled"` 圈出来。用户主动撤销的工作不能被当成普通认领恢复。

| 日志推进 | next-step | next-turn | 正在认领 |
| --- | --- | --- | --- |
| 两条都到了 | a b | c | 空 |
| 记录取走两条 | 空 | c | a b |
| 修复中断，归还队首 | 空 | a b c | 空 |

在原版里，最后一步是两个动作。先随中断收尾保留认领，再用 [`restoreInterrupted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/index.ts#L624-L638) 把还缺的消息放回去。放在 `next-turn` 队首意味着它们会按原次序进入后续回合，未承诺下一次请求一定会把 a、b 两条打包发送。

## 2　让代码能承受第二次退出

在 `go` 目录运行，先读 [Test34](../go/learn/34_reclaim_test.go)，再打开 `_work/34_reclaim.go`。

```sh
go run ./cmd/learn 34
go test -v ./_work -run '^Test34([^0-9]|$)'
```

先只做 a、b 都不在队列的情况。错版只返回 a，b 消失。把返回值改成 `claimed`，第一个问题似乎解决了。再想一种情况，进程刚把 a、b 放回去，又退出了一次。第二次打开仍然能看到前面的认领事件。这时整批再放，会变成 `a b a b c`。

按 [`returnClaim`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L168-L183) 的思路做一次去重。用 `map[string]bool` 记下**两条当前队列**里已有的 ID。再按 `claimed` 的顺序追加还缺的 ID。Go 的 `range map` 没有顺序保证，所以只拿 map 查成员。

```go
prefix := ReturnClaims([]string{"a","b"}, []string{"c"}, []string{"b"})
// prefix 应只有 a。b 还在 next-step，c 保持原位。
```

看 `Test34TwoQueues` 为什么故意改返回切片的第一个元素。若输出切片和日志快照共用底层数组，调用方就能反过来改掉用来恢复的证据。复跑测试，再对照[Go 参考实现](../go/learn/34_reclaim.go)。

## 3　原来的 Go 实现为什么丢消息

打开 [sdkOpenTurn](../go/cmd/dsh/sdk_recover.go)。原来只有一个指向 `sdkJob` 的 `claim`。它能回答“启动回合的主输入是谁”。本例中主输入早在第一步就用过了。第二步新取出来的两条根本放不进这个字段。

沿下面四处断点看状态如何穿过重启。

1. [spliceNotices](../go/cmd/dsh/sdk_directory.go) 把取出的这一批保留在 `pending`。校验后续 `user/message` 时还需要 `notices`，它们的寿命不一样。
2. `lifecycle` 只在出现对应步骤的 `step/start` 时清空 `pending`。上一次已经开过步，不能替这一批计数。
3. `repair` 按序补一次 `next-turn` 的插入，旧队列留在后面。若日志已经有中断收尾，回放也会还原这一批。
4. [TS 的 Projection.splice](../ts/sdk-recover.ts) 和 Go 一样，看到已经写过的归还时，会核对整批内容，避免再追加一份。

课程端生成的归还是一次完整的追加，读回时整批通过才接受。小练习还展示了原版对“有些 ID 早就在别的队列里”的防重处理。这里没有宣称支持任意顺序的队列编辑。

## 进阶实作　确认归还的还是原来那两条

```sh
go run ./cmd/learn -deep 34
go test -overlay=./_deep34/overlay.json -v ./cmd/dsh -run '^TestDeep34([^0-9]|$)'
```

[进阶测试](../go/cmd/dsh/deep34_test.go)会依次给出空批次、互换顺序、复制两次 a、同 ID 换来源、同 ID 换正文。先检查长度，再按下标核对完整消息。`sdkUserMessage` 含切片和 map，不能直接用 `==`。可以复用文件里已在使用的 `reflect.DeepEqual`。

回仓库根目录运行 `npm run build` 和下面的实验。测试先通过两次独立的 `send_message` 产生真实 V4，再在临时副本保留到取出两条的位置。恢复后还要重新打开一次，并逐条核对 ID 与下一次模型请求。

```sh
node --test --test-name-pattern='SDK recovery .* (cut at claimed|returns a claimed batch)' tests/contract.mjs
```

[三方运行方式](../docs/original-dsh.md#进程退出时的交接)还可以换掉接手这份日志的程序。下一章只多保留一条 `step/start`，再猜一次会有几条回到队列。

[33 显示已送达，消息就能从日志里找回吗](33-relay.md) ← [全书目录](README.md) → [35 只写下一半输入，再重启一次会怎样](35-prefix.md)
