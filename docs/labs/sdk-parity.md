# 用原版 SDK 驱动 Go 和 TypeScript

第 08 阶段实现了自己的 `run/event`。第 09 阶段让两种语言接收原版客户端真正发出的请求。实际验证基线为官方 `@deepseek-ai/dsh-sdk-client@0.2.3-alpha.3`，对应源码提交 `841f76d3c51966375ebed9b25512ebce4ac02079`。

## 从失败开始

在课程根目录创建练习工作树。

```sh
git worktree add --detach ../dsh-sdk-practice lesson-09-start
cd ../dsh-sdk-practice
npm ci
npm run lesson -- 09
```

`initialize` 等不到响应，因为旧二进制没有 `--profile sdk-minimal`。先实现这个入口。对照两端代码用 `git diff lesson-09-start lesson-09 -- go/cmd/dsh ts`。代码入口为 [Go 服务](../../go/cmd/dsh/sdk.go)、[Go 会话调度](../../go/cmd/dsh/sdk_session.go)、[TS 服务](../../ts/sdk.ts)。

## 1. 先拿到收据，再等结果

在原版，`session/prompt` 返回消息 ID。高级的 `DeepSeekHarness.run()` 通过 `session/query` 得到这笔收据，然后一直消费对应 Session 的通知。它用 `agent/inbox/spliced.data.inserted[].id` 匹配输入，再从 `assistant/message` 带出的内容块取得文本，最后等 `session.status: idle`。因此把 `run()` 当同步 RPC 来实现，就会错过原版客户端的状态机。 [原版 prompt](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L354) · [原版客户端收据匹配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/api.ts#L196)

把一个 Go 会话实现成「队列加单消费者」。锁只保护会话状态和发出顺序，`app.RunObserved` 调模型时释放锁。全进程共享一个 stdout 编码器，完整一行才能让 SDK 解析。TS 以相同的 Session 对象持有队列和当前活动 Promise。把收据写入 stdout 的 Promise 当作调度的前置条件。

```mermaid
sequenceDiagram
    participant Client as Official SDK
    participant Server as Go or TS stdio
    participant A as Session A
    participant B as Session B
    Client->>Server: prompt A1
    Server-->>Client: inbox event + receipt
    Server->>A: A1 runs
    Client->>Server: prompt A2
    Server-->>Client: receipt (A2 queued)
    Client->>Server: wait A
    Client->>Server: prompt B1
    Server-->>Client: receipt
    Server->>B: B1 runs before A1 finishes
    A-->>Server: A1 done, A2 starts
    A-->>Server: A2 done, idle
    Server-->>Client: wait A returns
```

## 2. 用等待屏障找到竞态

跑 `node --test --test-name-pattern 'SDK receipts precede blocked' tests/contract.mjs`。用例让本地模型保持挂起。它在 A1 未完成时收到 A2 的收据，并且可以收齐 B1 的响应。释放 A1 后才看到 A2 发 HTTP。最后 wait 在 A2 已提交、会话发出 idle 后才返回。

直接把 `session/wait` 写成 stdin 分派中的阻塞调用会把 stdout、stdin 和 agent 生命周期混在一起。A 等待时，服务器将读不到 B1。课内实现把 wait 托给 Go goroutine 或 TS Promise，stdin 继续读取。收到关机或 stdin EOF 时停止调度并取消已经开始的 provider 请求，等待本地任务退出。固定原版发行包的挂起请求也在两种情况下断开。原版的 wait 还涵盖受管理的子代理及其活动，本阶段只验了根 Session。 [原版 wait](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L468)

## 3. 让同一轮模型看到工具成功与失败

两个 SDK 进程现在可以用 `deepseek-official` 路由走原版的 Messages 请求子集。与既有 Chat Completions 比，原生工具声明是 assistant 的 `tool_use` block。下一次请求把同一批结果合在一个 user turn，每块使用 `tool_use_id` 对上调用。失败标记单独用 `is_error: true`，成功块省略它。切回 Chat Completions 路由时，适配器仍按原 dialect 输出，不把这个字段透传过去。

运行 `node --test --test-name-pattern 'SDK Messages carries' tests/contract.mjs`。回环模型同一轮发出 `catalog_status` 与参数超界的 `catalog_total`。成功块是 `catalog:ok`，失败块为 `invalid_arguments`，回环服务拿到两个相关的 ID。第一段与最后一段文本夹着工具块时，下一次 Messages 请求仍按这个顺序发送。没有工具调用的最后一轮必须等 `message_stop` 才交付答复。 [Go Messages](../../go/harness/messages.go) · [TS Messages](../../ts/messages.ts) · [原版模型事件投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L111)

## 4. 让官方包验收

在单独目录安装固定版本的官方 SDK，从课程根目录执行命令。官方包适用的 Node 版本见 [原版发行包实验](../original-dsh.md#09-用同一组字节跑原版传输层与课程-cli)。

```sh
dsh_sdk_install="$(mktemp -d)"
printf '%s\n' '{"name":"dsh-sdk-parity","private":true}' > "$dsh_sdk_install/package.json"
pnpm --dir "$dsh_sdk_install" add --ignore-scripts @deepseek-ai/dsh-sdk-client@0.2.3-alpha.3
npm run compare:sdk-client -- "$dsh_sdk_install/node_modules/@deepseek-ai/dsh-sdk-client"
```

探针只替换 SDK 内部的子进程启动目标。请求序列、收据过滤、通知解码与高层结果仍用官方发行包的代码。能看到两端各运行两轮工具，收到 `round_limit` 终态，并跨进程恢复一条已提交消息。Go 写入后用 TS 恢复，再由 Go 恢复 TS 写入的记录。已有磁盘会话需先显式 `session/resume`，直接 `session/prompt` 会失败。 [客户端探针](../../tests/sdk-client-parity.mjs)

写到这里区分两种持久化。我们保存的是已完成回合，当前排队收据和 SDK 事件仍由活进程持有。原版的 Session 事件日志还记录已入队与已认领，并修复崩溃时留下的未闭合状态。实验的重启测试覆盖已提交的历史。收据后、结算前的恢复属于 [对齐账本](../parity.md) 后续门禁。
