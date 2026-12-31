# 16 收到了消息，什么时候才算完成

一个聊天窗口按下发送，马上收到 `messageId`。此时能把“正在处理”换成“完成”吗？如果现在直接退出子进程，谁保证工具已经跑完？这一章把“接受输入”“处理的是这条输入”“正常结束”拆成三个独立的判断。

## 1　第一次接到真正的 Go 子进程

```sh
go run ./cmd/learn 16
go test -v ./_work -run '^Test16([^0-9]|$)'
```

先读 `16_sdk_test.go` 的 `Test16SDK`。它把 `../cmd/dsh` 编译到临时目录，启动 `--profile sdk-minimal`，把子进程的 stdout 接到第 15 章的输入，把 stdin 接到客户端输出。标准输出只留给协议帧。若要自己调试，别往子进程 stdout 打日志。

`_work/16_sdk.go` 的起点调用 `initialize` 和 `session/prompt`，然后立刻 `shutdown`。它能把 `Accepted` 写成真，测试却还要你拿出匹配输入和回合终点的证据。先看一张因果图。数字是 JSON-RPC 请求号，`m` 是我们为了讲解写下的消息 ID。

```text
客户端                         SDK                   Agent
  1 initialize ──────────────→ 配置目录与模型
  2 session/prompt ──────────→ 接受 m ─────────────→ 入队
             收据 m ←────────┘                       处理输入
  3 session/wait ────────────→ 等待空闲               查询工具
        session.event ←──────┤ user/message 等事件
        session.event ←──────┤ tool/result、turn/end
             {} ←────────────┘ 确认空闲
  4 shutdown ────────────────→ 关闭服务
```

事件与收据都走同一条管道。图画出一种可能顺序。程序不能要求所有通知都恰好排在某行之后。

## 2　先安装监听器，再提交输入

把 `"encoding/json"` 和 `"errors"` 加回 import。保留 `var proof TurnProof`，在第一次 `client.Call` 前就设置 `client.Notify`。本章只处理一份新会话中的一条真实用户输入，声明 `const session = "demo"` 和 `var userID string`。使用和线上字段形状对应的匿名结构，只取需要的字段。

```go
client.Notify = func(method string, raw json.RawMessage) {
    if method != "session.event" {
        return
    }
    var n struct {
        SessionID string
        Event struct {
            Type string
            Data struct {
                ID string
                Source struct{ Kind string }
                Reason struct{ Kind string }
            }
        }
    }
    if json.Unmarshal(raw, &n) != nil || n.SessionID != session {
        return
    }
    event := n.Event
    proof.Events = append(proof.Events, event.Type)
    switch event.Type {
    case "user/message":
        if event.Data.Source.Kind == "user" {
            userID = event.Data.ID
        }
    case "turn/end":
        proof.Completed = event.Data.Reason.Kind == "completed"
    }
}
```

为什么多看了一眼 `Source.Kind`？同一轮可以出现多条 `user/message`，运行时补充的上下文也可能用这个角色。先把真正的用户 ID 保存下来。此时 `userID` 只写入还没读取，导入的 `errors` 也还用不上。下一节写完同一个 `Drive` 再一起编译。

## 3　把两个时钟合在一起

保留起点的初始化和提交参数，把 `session/prompt` 返回的第一个值从 `_` 改为 `raw`。检查错误后，替换原先结尾。

```go
var receipt struct{ MessageID string }
if json.Unmarshal(raw, &receipt) != nil || receipt.MessageID == "" {
    return proof, errors.New("no receipt")
}
proof.Accepted = true
if _, err := client.Call("session/wait", map[string]string{"sessionId": session}); err != nil {
    return proof, err
}
proof.Matched = receipt.MessageID == userID
_, err = client.Call("shutdown", struct{}{})
return proof, err
```

`wait` 在等待的同时让 `Client.Call` 继续消费通知。等服务报告空闲，再比对 ID。返回空对象只能说明等待请求正常返回，判定正常完成还要看 `turn/end` 的原因。不同会话、错误 ID、`aborted` 都各有反例。

先跑 `go test -v ./_work -run '^Test16ReceiptRaces$'`。在第一个样本上做一次反向实验。把 `if event.Data.Source.Kind == "user"` 包住的三行临时换成 `userID = event.Data.ID`，再跑同一条命令。收据仍然到了，回合也正常结束，`Matched` 却变成了 `false`。在测试里找 `contextUpdate`，确认是哪个后来到达的 ID 覆盖了真正的用户 ID。

恢复来源检查，运行 `go test -v ./_work -run '^Test16([^0-9]|$)'`。模拟对端强制制造收据与输入事件颠倒的两种顺序，真实进程测试还要看到 `tool/result`，并且关闭输入后子进程正常退出。两个用例都通过才算完成本章。

## 4　逐步对照原版 DSH 的 SDK 服务端

| 我们发出的动作 | 原版代码 | 阅读时找什么 |
| --- | --- | --- |
| initialize | [`initialize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L286-L304) | 工作目录、provider 和 model 在何时确定 |
| session/prompt | [`followup`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L361-L381) | 消息被提交给 Agent 后就能返回 `messageId`，无需等工具结果 |
| session.event | [`runtime-context`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L443-L457) | 找出哪里写了另一种来源的用户消息 |
| session/wait | [`whenIdle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L475-L492) | 原版还等待子树任务并再次核查会话序号与失败状态 |
| shutdown | [`performShutdown`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L573-L590) | 停止新工作、取消等待并清理资源的先后 |

在 [Go `admitPrompt`、`wait`](../go/cmd/dsh/sdk_session.go) 看接收记录、收据、队列和空闲通道。在 [TS SDK](../ts/sdk.ts) 搜 `session/prompt` 与 `session/wait`。本章的进程是课程 Go 服务，测试没有启动原版桌面程序。原版的子代理树、长驻客户端和多会话并发也超出这个单请求客户端的证明范围。

## 进阶设计题

若同一会话在一次等待里又提交第二条真实用户消息，一个 `userID` 和最后一个 `turn/end` 就不够了。画出 `messageId → 输入事件 → 所属回合 → 终止原因` 的关联，考虑收据先到和事件先到各往哪里存。无法建立关联时，保留未确认状态。

现在你知道该等到什么时候。但程序正常退出，能证明它写出的 Go 函数算对了吗？

[失败用例](../go/learn/16_sdk_test.go) · [Go 参考实现](../go/learn/16_sdk.go)

---

[15 同一条管道里，哪一行才是回复](15-rpc.md) ← [全书目录](README.md) → [17 让 Agent 修复一个 Go 函数](17-repair.md)
