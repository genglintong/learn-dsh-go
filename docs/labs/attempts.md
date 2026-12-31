# 贯穿实验：模型挂起之后，怎样证明 Harness 做了什么

给 IDE 写 Harness 客户端时，两个时间点很容易混在一起。一个是模型已经回答，另一个是本地会话已提交。还有一种情况更难解释。RPC 连接断了，客户端既没有结果，也不知道工具有没有进入执行边界。这次把这些时刻变成可以从两个进程观察的证据。

源码入口为 [Go loop](../../go/harness/runtime.go)、[TS loop](../../ts/runtime.ts)、[Go App](../../go/harness/app.go)、[TS App](../../ts/app.ts)、[Go 尝试日志](../../go/harness/attempts.go)、[TS 尝试日志](../../ts/attempts.ts)。模型请求始终走同一个 provider 接口，教学工具只操作固定的目录数据。

## 1. 在旧版复现信息丢失

旧版只会在整个 run 成功后返回事件。打开两个终端，在一个新的个人练习工作树执行下面的命令，教材继续在原工作树阅读。

```sh
git worktree add -b practice-attempts ../dsh-practice-attempts lesson-08-start
cd ../dsh-practice-attempts
npm ci
npm run build
node --test --test-name-pattern 'successful and failed attempts' tests/contract.mjs
```

看到退出 2 与预期 0 的差异。旧适配器尚未实现查询尝试的入口。完成下面的六步后，回到同一目录执行 `npm run lesson -- 08`。实现对照为 `lesson-08`。构建命令及两个 shell 函数见 [本地运行](../../README.md#本地运行)。

在旧版本里正常运行 `report 3` 可以得到四个工具事件。如果模型一直等不到响应，`run` 既没有成功结果，也没有独立事件源能回答它当前在哪一步。让 loop 在模型调用的前后产生可等待的观察事件，才有机会跨进程观察。

## 2. 定义三种可观察状态

| 状态 | 磁盘证据 | 可以得出的结论 |
| --- | --- | --- |
| `unclosed` | 有完整尝试前缀。这个 ID 暂时无 revision，也无失败行 | 只能确认看到这些步骤，可能仍在运行，也可能已中断 |
| `failed` | 末尾是一条 `attempt.failed` 及稳定 code | 本次尝试明确失败，会话不会接纳它的消息 |
| `committed` | 会话 revision 携带同一个 `attemptId` | 会话状态已提交，可以进入后续模型历史 |

把终态证据放进承载会话历史的那次提交。这样进程不必在两个文件中各写一个「完成」标记，读者也不会因为第二次写入失败而把已提交回合误判为失败。即使日志里的最后一条是 `turn.completed`，仍要检查 revision 才能确认历史已提交。

```mermaid
sequenceDiagram
    participant R as RPC
    participant A as App
    participant L as Attempt log
    participant M as Model
    participant J as Session journal
    R->>A: run(prompt, events=true)
    A->>L: append model.request 后同步
    A-->>R: run/event
    A->>M: 发送模型请求
    M-->>A: 结果
    A->>L: append turn.completed 后同步
    A-->>R: run/event
    A->>J: 发布含 attemptId 的 revision
    A-->>R: 最终响应
```

如果模型返回错误，写 `attempt.failed` 并返回错误。如果进程在模型挂起时退出，前两行仍可读，revision 路径为空。此时重放只读取现有文件。

## 3. 把观察点挂在执行前

先让 Go 和 TS 的 loop 在 `model.request` 发出之后才调用模型。Go 的 observer 返回 error，TS 的 observer 可以返回 Promise。错误要走同一个 run 的失败通道，避免磁盘已无法记录时仍对外执行。

Go 把 Observer 传给 loop，让 emit 分配 seq 并调用它。在 emit 返回错误时提前返回。

```go
if err := emit(Event{Type: "model.request", Round: round}); err != nil {
    return Draft{}, err
}
answer, err := model.Complete(ctx, messages, registry.Definitions())
```

TS 在相同位置等待 emit。

```ts
await emit({ type: 'model.request', round });
const answer = await model.complete(messages, registry.definitions());
```

做一次反例。把 emit 移到 Complete 之后，执行 `node --test --test-name-pattern 'RPC progress precedes' tests/contract.mjs`。测试无法在挂起期间取得预期的第二条通知。恢复代码后，测试可以同时观察 provider 收到请求和观察者写下的事件。这比在模型返回后比较最终事件数组更能防止顺序回归。

## 4. 把持久化与进度推送接到同一个观察点

App 在已校验 session 和 prompt 后创建独占文件。每次事件只投影为 `seq`、`type`、有值时的 `round` 和 `code`。完整 prompt、模型文本、调用 ID 和工具结果依旧留在已有的运行时或者会话契约里。尝试目录只需要元数据就能回答发生顺序。

Go 在观察者里调用 `writer.append`，返回成功再调用外部 observer。TS 先 await 写盘，再 await observer。写盘需要两步。

```text
append(JSON(event) + LF)
sync(file)
```

写入的顺序是本实验的 POST 边界。可以用普通文件阻塞 `.attempts` 目录创建，然后运行 `node --test --test-name-pattern 'audit startup failure' tests/contract.mjs`。预期两端都给出 `audit_io`，回环服务收到的请求数为零。即使调用方忽略错误，也不会冒出一个远端请求。

RPC 根据 `params.events === true` 建立观察者。报文 `id` 仍然只出现在最终响应上，通知里的 `requestId` 关联原请求。普通 JSON-RPC 通知无须收到进度推送。 [进程驱动实验](../lessons/09-rpc.md)

## 5. 读回去，处理写到一半的一行

每次尝试有自己的 `<id>.jsonl`。不同进程不会向同一个尝试文件写入。发布会话 revision 仍然竞争同一个版本路径，所以哪次提交成功以已有原子发布点为准。用 `node --test --test-name-pattern 'a concurrent commit loser' tests/contract.mjs` 观察失败方可以先有 `turn.completed`，再因发布时冲突写出 `attempt.failed`。

读者只解析以 LF 结束的完整前缀。编号自 1 连续，第一条完整事件是 `turn.started`。有 LF 的坏 JSON 表示完整记录损坏，返回 `audit_corrupt`。无 LF 的末尾在本地可能是部分写入，读者先跳过它。这个选择刻意保存已证实的信息。

```text
有效行       {"seq":1,"type":"turn.started"}\n
有效行       {"seq":2,"type":"model.request","round":1}\n
未完成的尾巴  {"seq"
```

实现时 Go 用字节切分拿完整行，TS 拆行后去掉最后一个未提交片段。运行 `node --test --test-name-pattern 'torn last row' tests/contract.mjs`。这个用例只对自建临时目录追加坏字节。追加 LF 前仍能读，追加 LF 后查询尝试会明确失败，已经提交的会话记录仍可重放。

## 6. 跟着一笔成功和一笔失败验收

在成品工作树运行下面的命令。shell 函数见 [本地运行](../../README.md#本地运行)。

```sh
export DSH_STORE="$(mktemp -d)"
export DSH_AUDIT=1
go_dsh run 'remember synthetic-order'
DSH_MAX_ROUNDS=2 ts_dsh run loop
ts_dsh attempts demo
go_dsh replay demo
```

第二条 run 给出 `round_limit`，可以继续在 shell 中执行下一条。attempts 返回两个 ID 与各自的状态，顺序按 attempt 文件名排列。成功项对应 replay 里的 revision 1。失败项的最后两个事件是第二次 `model.request` 和 `attempt.failed`。盘上日志在 `"$DSH_STORE/.attempts/demo"`，会话记录在 `"$DSH_STORE/demo"`。

完整崩溃演练由测试管理子进程和临时目录。它等待回环服务确实接到请求，先读取另一实现的 `attempts`，只终止本测试创建的子进程，再从新的进程重放。

```sh
npm run lesson -- 08
node --test --test-name-pattern 'RPC progress precedes' tests/contract.mjs
```

这个验证覆盖进程中断。磁盘文件同步与整个目录在断电后的持久性属于不同承诺。这里也没有对外部工具做重放。对于能写外部状态的工具，看到 `tool.request` 后没有结果只表示结果未知。是否重试要先看业务幂等键或外部可查状态。

## 7. 回到官方源码

官方 `step` 会准备请求和运行时上下文，把更丰富的消息写进 session，然后使用 `AssistantStreamAttempt` 投影活跃流。请求构建还要追踪 request header 和工具集合变化。课程的尝试日志只存执行元数据，模型历史仍来自单独提交的回合。两个实现可以用「外部副作用前先留下可诊断证据」来对照，盘上格式和恢复行为各有自己的契约。 [Agent 请求与流](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L422) · [请求头的生成与版本变化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L645)

再读官方 `openTurnClosers`。它根据持久化记录合成关闭事件，对工具区分未记录开始和结果未知，并能投影进模型可见历史。本课把未知状态留给读者和调用方观察，历史只包含成功提交的消息。这是理解官方恢复逻辑时要保留的一道边界。 [上游尾部修复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53)

[返回课程索引](../lessons/README.md)
