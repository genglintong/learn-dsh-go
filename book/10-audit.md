# 10 模型已经答完，提交却失败了

假想你在排查一次工单。界面显示模型答完了，用户重启却找不到答案。翻上一章的成功记录，根本没有这一轮。程序真发过请求吗？如果你现在点重试，会不会重复某个动作？

这一章用**同一场故障的两份证据**回答。`Replay` 告诉你下次能读到哪些已发布的回合。`Attempts` 让你检查开过头的尝试。它们的条数本来就可能不同。

## 1　亲手把故障放在两个成功信号之间

```sh
go run ./cmd/learn 10
go test -v ./_work -run '^Test10([^0-9]|$)'
```

打开 `10_audit_test.go`。`app.Audit = true` 后先跑一次 `hello`，再跑一次一直要工具的 `loop`。第 3 次最容易被漏掉。

```go
stopped := errors.New("simulated observer failure")
_, err = app.RunObserved(t.Context(), "hello", "", func(e harness.Event) error {
    if e.Type == "turn.completed" {
        return stopped
    }
    return nil
})
```

第 8 章的观察者只记录，这个观察者会让宿主提前返回。先画出这次调用的顺序。`runObserved` 得到了最终模型答复，准备发出 `turn.completed`。审计写入这条事件，再调用外部观察者。外部观察者报错，`App.run` 无法走进成功提交分支，最后往尝试记录追加 `attempt.failed`。正式版本一个也没增加。

| 尝试 | 最后发生了什么 | Replay 里出现吗 | Attempts 的判断 |
| --- | --- | --- | --- |
| hello | 正式版本引用这次尝试 | 是 | committed |
| loop | 达到轮次上限 | 否 | failed |
| hello 加故障 | 观察者返回错误 | 否 | failed |

## 2　修复一份看似合理的统计

`_work/10_audit.go` 目前只统计 `len(records)`。这个数恰好是 1。它能算出成功数，却没有材料区分“失败两次”和“一次也没试”。把输入源换成 `app.Attempts`，先处理读取错误，再遍历。

```go
attempts, err := app.Attempts(session)
if err != nil {
    return Evidence{}, err
}
var view Evidence
for _, a := range attempts {
    switch a.Status {
    case "committed":
        view.Committed++
    case "failed":
        view.Failed++
    default:
        view.Open++
    }
}
return view, nil
```

运行 `go test -v ./_work -run '^Test10([^0-9]|$)'`。第一条日志应是 3 次尝试、1 次提交、2 次失败。这里 `default` 代表当前投影剩下的 `unclosed`。如果将来新增状态，先决定它应被单独报告，还是算作尚无终局。

## 3　半行写入是一道不同的题

测试末尾在自己的临时目录创建一份合成记录。第一行写完换行，第二行只写到 `"type":` 就停。此时没有正式版本引用它，也没有完整的失败事件。再次统计，应新增 1 次未闭合尝试。它可能仍在运行，也可能已经中断。

现在读 [Go `projectAttempt`](../go/harness/attempts.go) 和 [TS `project`](../ts/attempts.ts)。看清三个顺序。

1. 先从正式记录建立尝试 ID 到版本号的映射。`turn.completed` 自己没有提交权。
2. 按换行消费完整事件，并检查序号和事件形状。末尾没写完的一截可以忽略。若给那半截末尾再补换行，它就成了一条完整却无效的记录，应得到 `audit_corrupt`。
3. 只有明确失败或已发布的引用才构成终局。审计记录只保留必要的结构字段。排障时先看轮次和错误码，别把模型正文和认证信息写进日志。

## 4　对照原版 DSH 的一处关键差异

沿 [Go `App.run`](../go/harness/app.go) 或 [TS `App.run`](../ts/app.ts) 把观察回调、生成草稿、调用 `commit` 三处连起来，然后比较以下三个原版位置。

- [`invokeContainedSessionObservers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L671-L685) 在把事件推入会话日志后通知观察者。失败会被隔离。课程中的外部观察者能让尚未提交的回合失败，这个故障注入在原版不能照搬。
- [`turn/end`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L384-L411) 区分错误与取消，并在收尾阶段尝试写终点。看 `reason` 才知道如何结束。
- [`this.paused`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/buffer.ts#L69-L84) 在后端写入失败时管理待写批次和暂停状态。会话内的事件顺序与后端落盘进度需要分开诊断。

## 用命令行再核查一次

```sh
audit=$(mktemp -d)
DSH_STORE="$audit" DSH_AUDIT=1 DSH_MAX_ROUNDS=2 go run ./cmd/dsh run loop
DSH_STORE="$audit" go run ./cmd/dsh attempts demo
DSH_STORE="$audit" go run ./cmd/dsh replay demo
```

第二行预期以 `round_limit` 失败。继续执行后两行，尝试记录里有失败，回放没有成功回合。若工具已经把订单提交给外部系统，哪一份记录能单独证明订单没创建？两份都不能。需要查询外部事实或依赖业务幂等性。第 18 章会再次遇到这个问题。

下一章回到成功记录。即使每条都可靠，全部交给模型也可能放不下。

[失败用例](../go/learn/10_audit_test.go) · [Go 参考实现](../go/learn/10_audit.go)

---

[09 重启之后，谁还记得单价](09-store.md) ← [全书目录](README.md) → [11 上下文放不下时，保留哪几条消息](11-window.md)
