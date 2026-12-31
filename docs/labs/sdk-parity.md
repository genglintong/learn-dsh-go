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

第 09 阶段的重启测试覆盖已提交的历史，排队收据和 SDK 事件由活进程持有。原版的 Session 事件日志还记录已入队与已认领，并修复崩溃时留下的未闭合状态。

## 5. 强杀以后恢复排队输入

先运行原版，再运行课程第 10 阶段的 Go 和 TypeScript 用例。将 `dsh_release_bin` 设为固定发行版的 `lib/bin.js` 路径，将 `dsh_release_node` 设为受支持的 Node 可执行文件路径。探针用本地回环模型。

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" crash
npm run lesson -- 10
```

看恢复测试时，先按中断位置找子用例。三个独立目录分别模拟已领取（`claimed`）、首步写到一半（`torn-first-step`）和已提交（`committed`）。每个目录都要经历两次重启。第一次只恢复并等待，不能产生新事件。第二次发出新输入，检查原收据是否应再次执行。

将 A 卡在 HTTP 请求里，B 只入队并收到收据。原版探针确认 B 的入队事件已出现在磁盘，再向子进程发送 `SIGKILL`。重启后只发 `session/resume` 和 `session/wait`，HTTP 请求总数仍为一。发送 C 才唤醒执行。模型看到的三份用户历史依次为 `[A]`、`[A,B]`、`[A,B,C]`。A 成为后续请求的上下文，B 继续用崩溃前的消息 ID。第 09 阶段的 Go 可执行文件在 `session/resume` 返回 `unknown_session`，因为 A 和 B 都还没有产生成功回合。 [原版恢复入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L438)

| 在这里中断 | 重启时如何处理 | 对照入口 |
| --- | --- | --- |
| B 已入队 | 恢复队列，新的输入唤醒它 | Go `sdkProjection.splice` 与 TS 会话投影 |
| A 已认领但 step 未打开 | 修复 turn，把认领的 A 放回队首 | Go `sdkProjection.repair` 与 TS 的尾部修复 |
| A 已发出模型请求 | 关闭开放的 step 和 turn，保留用户历史 | 两边的会话投影和尾部修复 |
| A 的成功记录已提交，SDK 结束事件仍缺失 | 按消息 ID 匹配 revision，保留一份历史 | 两边的 SDK 运行入口和 journal |

两端在回执前同步入队事件。在 `<store>/.sdk/<session>/events.jsonl` 追加带序号的 SDK 事件。首个 `step/start` 与 `user/message` 共用一个磁盘记录，防止只保存了 step 就丢掉用户输入。Go 与 TS SDK 共享同一内核文件锁，SDK 打开会话时持有独占锁，普通 CLI 和 RPC 写入使用共享锁。重启时先拿锁，再投影全量事件和已有 revision。未写完的最后一行可以截断，已完整写入的损坏行使恢复失败。`session/resume` 成功后，`session/wait` 仍让恢复的队列保持待命。下一条 `session/prompt` 才启动消费者。

第一组验收向四种进程组合发送 `SIGKILL`，包括 Go → TS 和 TS → Go。每组还验证活着的 SDK 持有写锁时，另一个 SDK、普通 CLI 和 RPC 无法写入该会话。第二组在临时会话上截断真实日志，逐个复现「认领未进 step」「首个 step 记录写到一半」和「已提交但日志没写完」，连续重启两次验证恢复结果。原版 JSONL 文件的互读仍列在账本。 [Go 恢复投影](../../go/cmd/dsh/sdk_recover.go) · [TS 恢复投影](../../ts/sdk-recover.ts) · [对齐账本](../parity.md)

## 6. 工具启动以后断进程

让模型在同一条助手消息里请求工具 A、B、C。原版探针临时使用单并发和只读 `read` 工具。在实际产生的日志里，保留 A 的结果和 B 的 `tool/call`，把后面的记录截掉。课程使用无副作用的 catalog 工具，按同样的位置截取实际 SDK 日志。

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" tool-tail
npm run lesson -- 11
```

| 截断时已有的记录 | 恢复时发生什么 | 下一次模型请求如何看到 |
| --- | --- | --- |
| A 有开始记录和结果 | A 的结果保留一份 | 成功的 `tool_result` |
| B 有开始记录 | 写 `TOOL_OUTCOME_UNKNOWN`，引用 B 的开始序号 | `is_error: true`，提示先根据工具语义判断能否重试 |
| C 只在助手消息里 | 写 `TOOL_NOT_STARTED` | `is_error: true`，标注尚无开始记录 |

先找到 `runObserved` 的助手回复回调。回复中的全部 `tool-call` 都随 `assistant/message` 持久化。调度消费其中一项时先写 `tool/call` 再进入工具执行，只有结果行写完才完成该项结算。Go 的工具事件和恢复逻辑从 `writeToolStart`、`writeToolResult`、`repairToolResults` 进入，TS 的运行事件和投影沿用相同记录。原版把开始记录放在 `BatchSettlement.start`，结算记录由 `BatchSettlement.commit` 追加。 [Go 运行循环](../../go/harness/runtime.go) · [Go 工具事件](../../go/cmd/dsh/sdk_tools.go) · [TS 运行循环](../../ts/runtime.ts) · [原版工具批次](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L154)

恢复先补 B 和 C，再关闭 step 和 turn。补写顺序沿助手声明顺序，事件序号紧跟原日志，时间沿用最后一条完整记录。`session/resume` 本身不会调用模型或重跑工具。新提示到达后，在实际发出的 Messages 请求中核对 A、B、C 的结果和调用 ID。再把第一次恢复的日志截到第一个补写结果，第二次恢复只补剩余部分。完整关闭的 step 如果缺少它声明过的工具结果，会使课程会话恢复失败。 [原版尾部修复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53) · [跨语言契约](../../tests/contract.mjs)

## 7. 并发派发和有序结算

运行 `npm run lesson -- 12`。用回环模型一次声明六个工具，真正在 SDK 进程内注册的测试工具各自等待本机 HTTP 释放信号。课程运行时用注册定义判断单个工具能否并行。模型报文只选择已注册工具和输入。原版在 `ToolExecutionPipeline.executionMode` 判断模式，`executeToolBatch` 默认允许同一 step 最多并行 10 个工具。 [原版模式判定](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L169) · [原版滚动限额](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L186)

设置 `DSH_MAX_PARALLEL_TOOL_CALLS=2`，调用顺序为 A、B、C、独占 X、D、E。等 A、B 都进入工具函数后，先释放 B，保持 A 等待。此时 C 可以开始。直到释放 A，结果都停在模型顺序槽位里。A、B、C 按声明顺序结算后，X 才开始。在 X 释放前，D、E 都保持等待。stdout 的 `tool/call` 提供开始记录，工具体的进入和结束由测试 HTTP 请求观测。下一次 Messages 请求携带六份有序结果。 [Go 协调循环](../../go/harness/tool_batch.go) · [TS 协调循环](../../ts/sdk-tool-scheduler.ts) · [原版顺序与屏障用例](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/tool-calls.spec.ts#L142)

把上限改为 3，再让 C 在 B 结束前被判为独占。C 首次接受判定时池里还有空间。释放 B 后协调器重新判定 C，即使 A 仍在运行，C 也可以开始。这能检出只在整批都结束后才重新判定的实现。 [原版重新判定的位置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L186)

取消实验用默认上限，先把 10 个工具停在函数中，再发 `shutdown`。关机回执必须等它们收尾。原版公开 SDK 没有会话取消方法，原版源码用例从 `Agent.cancel()` 触发同一批次语义。课程 SDK 从进程关机传入取消信号，再让另一种语言恢复会话，用下一次真实的回环模型请求验证结果。 [原版取消用例](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/tool-calls.spec.ts#L574) · [原版 SDK 方法](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/types.ts#L215)

| 取消时的工具状态 | 会话如何结算 |
| --- | --- |
| 工具体已启动且最终返回成功 | 等工具体结束后记录 `ABORTED`，结果继续按声明顺序落盘 |
| 工具体还没进入 | 跳过工具体，补一对 `tool/call` 与 `ABORTED_BEFORE_DISPATCH`，结果引用对应的调用序号 |
| 整批已经排空 | 关闭 step，写入 `turn/end` 的 `aborted` 与 `disposed`，关机回执随后返回 |

正常 `run` 和课程 RPC 保留逐工具顺序执行的教学契约。SDK 的 Go 和 TS 都由一处协调循环负责登记开始和落盘结果，工具体只向协调器交回执行结果。这样，本地的文件 `sync`、模型上下文和 stdout 都不会被多个并发工具同时修改。 [当前工具调度覆盖](../parity.md#第-12-阶段的工具调度验收)

## 8. 从真实模型定位推理流差异

将本机 Magpie 的 `kimi/k3.1-pro` 交给 SDK 的 Messages 路由。真实响应在第一个工具之前发出了 `thinking`、`thinking_delta` 和 `signature_delta`，即使请求里的 `thinking.type` 是 `disabled`。两种实现都在第一个块返回 `provider_stream`，进不了工具循环。用 `npm run lesson -- 13` 复现同一种帧结构。测试中用合成文本和签名。 [Magpie 网关协议](https://github.com/yetone/magpie/blob/main/docs/integrating.md)

1. 在同一个块索引上累加推理内容与签名增量。最终答案从 `text` 块提取，SDK 会话中的推理保留独立的 `reasoning` 块。
2. 将签名写在与内容位置一一对应的 `message.source.replayState.blocks`，同时记录请求模型 ID。成功 revision 保存内容，恢复签名以 SDK 事件为准。先核对版本、来源模型及整组块的位置，再使用签名。
3. 走下一次 Messages 请求时把 `reasoning` 转回 `thinking`，保留写入顺序。同模型续轮带上有效签名。换模型或回放的元数据失效时，保留内容并省略签名。回归命令把同一份成功历史从 Go 转给 TS，也从 TS 转给 Go，再检查换模型和事件元数据损坏后的请求。

[原版流转换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L45) · [原版回放校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/replay.ts#L36) · [Go Messages](../../go/harness/messages.go) · [TS Messages](../../ts/messages.ts)

实际复测中，Go 和 TS 各自执行 `catalog_status` 与 `catalog_total`，第二次请求携带工具结果，最后返回 `catalog:ok | total:21` 并提交会话。固定原版发行包通过同一路由的独立文本验证。重启和换模型的精确签名断言由本地回环用例负责。

## 9. 工作目录从宿主进入下一步

用固定发行包和课程进程分别跑实验。原版命令沿用第 5 节的两个变量。

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" directory
npm run lesson -- 14
```

1. 在临时目录建 `child`，再建指向它的符号链接 `alias`。用根目录初始化 SDK 后，对从未提示过的会话 A 发送 `session/working-directory/get`。返回的绝对路径应与 `realpath` 一致，随后 `session/wait` 可找到会话。将 A 的路径设为 `alias` 后，回执返回规范化的 `child`。再设为 `.` 保持不变。会话 B 仍返回根目录。错误路径及重复设定都不产生目录事件。额外在 POSIX 上把链接指向两层子目录，试 `alias/..` 和 `missing/..`。前者在链接目标上回退一级，后者应报错。先跟 SDK 的 `getWorkingDirectory` 与 `setWorkingDirectory`，再看文件系统按什么顺序解析链接和父级。 [原版 SDK 入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L545) · [原版路径解析](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L163)
2. 停在第一次 `set` 回执，确认 HTTP 请求数仍是零。通知依次是 `workspace-root/change`、`agent/inbox/spliced`。检查后者的 `target` 为 `next-step`，消息来源为 `working-directory`。发第一条提示后，模型请求先收到目录变更通知，再收到原字符串和目录快照。原版的 `commit` 负责追加目录事件并调用 `agent.inject`，`claim` 将待处理通知排在同一步的提示前。 [原版目录提交](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/working-directory/src/index.ts#L233) · [原版认领](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L201)
3. 去掉一端 RPC 分派中的 get/set 分支后重建，第 14 阶段应在第一个 get 上报 `unknown_method`。恢复分支后，跟到 Go 的 `loadDirectory`、`changeDirectoryLocked` 和 TS 的 `loadOrigin`、`Session.changeDirectory`。两端用相同的 `origin.json` 保存不可变创建目录。移动和通知写在同一日志记录里，进程重启从目录事件恢复实际目录。强杀后换语言，给仍有待消费通知的会话发提示，并在回环请求里查到通知。目录名含 Unicode 行与段分隔符时也要互读。同一快照内容需要两端采用一致的路径引用形式。 [Go 目录和快照](../../go/cmd/dsh/sdk_directory.go) · [TS 会话](../../ts/sdk.ts) · [TS 创建目录](../../ts/sdk-directory.ts)
4. 卡住一个模型请求，再发 set。先核对原请求仍在运行，再释放响应。本次 turn 应进入 step 2，并让新请求收到变更通知和新目录快照。删除当前目录后，分别试显式 get 和直接发提示。两条路径都回退到创建目录。显式 get 阶段已加入的通知进入下一条提示对应的步骤。组装请求时才发现目录消失，当前步骤已经认领完输入，因此第一份请求里的快照已经指向创建目录，恢复通知会在同一回合的下一步出现。 [原版 ensure](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/working-directory/src/index.ts#L168) · [原版请求前认领](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L285) · [黑盒契约](../../tests/contract.mjs)

旧课程会话没有 `origin.json` 时，首次恢复使用本次初始化的目录建立起点。工作目录由当前会话持有，进程的 cwd 保持独立。课程 SDK 的目录快照只包含已实现的目录贡献。原版写入权限和终端、文件工具、子代理随目录切换的行为仍待对齐。

原版发行包通过回环流程，固定官方 SDK 客户端通过两端的 get/set。真实模型使用 Magpie 的 `kimi/k3.1-pro`，分别在 Go 与 TS 上将临时创建的 `DSH_DIRECTORY_ALPHA` 切到 `DSH_DIRECTORY_BETA`，模型从运行时上下文返回新的目录名。自动恢复的分步顺序用可控回环验收。

## 10. 斜杠查询和手动压缩

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" query
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" compact
npm run lesson -- 15
```

1. 先跑原版默认 `sdk-minimal`。发送带首尾空格的 `  /compact  ` 和普通的 `/unknown example`。两个响应都是 `kind: prompt`，回环模型收到原始文本。课程旧端会报 `unsupported_command`。跟到 `queryCommand`，看它如何用当前 Agent 的命令目录决定斜杠文本走哪条路径。 [原版查询分派](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L391) · [原版命令识别](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-input.ts#L14)
2. 原版探针给同一 profile 加载官方 commands 和 command-compact。课程两端用 `DSH_SDK_COMMANDS=compact` 挂载。向空会话发带全角空格的 `/压缩`。模型请求数保持为零，`command/run` 和 `command/done` 用同一个 ID，完成通知和命令回执也带这个 ID。再比较 `/compact extra` 和直接发送 `session/prompt` 的 `/compact`，两种输入仍进入普通提示路径。 [官方压缩命令](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/command-compact/src/index.ts#L54) · [原版完成通知](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L103)
3. 给会话一段合成历史，再运行 `/compact`。在回环 HTTP 中停住摘要。摘要输入包含需要替换的历史和摘要指令，使用最近一次已回答的模型和 65,536 token 上限。第二条同会话压缩命令会得到忙碌结果。普通提示先领收据，维护工作释放后再运行。长度超过被压缩内容的摘要会关闭压缩事件并保留原文。 [原版独立维护入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L434) · [原版摘要事务](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L173)
4. 放行一条足够短的摘要。按顺序检查 `compaction/summary`、带 `surfaceOp.op: replace` 的 `user/message` 和 `compaction/end`。摘要记录列出被替换事件的序号，新消息引用压缩开始、摘要和全部被替换节点。以 Go 写入、TS 接管，再反过来做。回环模型续轮应该看到摘要和保留的尾部，原始回合文件仍可读取。目录快照若在被替换范围内，新请求应重新附带当前目录。退出 SDK 后用课程 CLI 向同一目录另写一回合，再恢复 SDK，检查它在模型历史中的相对顺序。 [Go 压缩与重放](../../go/cmd/dsh/sdk_compact.go) · [TS 压缩与重放](../../ts/sdk-compact.ts) · [进程契约](../../tests/contract.mjs)
5. 改在放行摘要前强杀已经收到 `compaction/start` 的进程。换语言恢复后再次发送同一命令，核对模型仍收到未压缩的历史，且第二次尝试成功。恢复时记录的 `session/end-seed` 把旧进程的打开标记留在历史中，新的压缩拥有独立的 ID。 [原版旧压缩锁检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L309)

第 15 阶段使用课程自己的增量回合文件、SDK 时间线和摘要指令。脚本模型没有摘要能力时会保留历史。真实模型使用 Magpie 的 `kimi/k3.1-pro` 跑过历史、摘要和续轮，课程摘要请求有独立的 120 秒期限。压力触发、图片卸载、原版 JSONL 互读及其他原生命令仍待对齐。

## 11. SDK 图片上传与回放

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-text
npm run lesson -- 16
```

1. 用原版的 `session/query` 发三块输入，文字、PNG、文字。SDK 入站图块包含 `type: "image"`、`data`、`mimeType` 和可选 `name`。文件名填 `C:\\synthetic\\marker.png`。在收据和 `user/message` 处分开检查输入 ID、块顺序和规范化文件名。沿 `preparePrompt` 找到图片准入，查看它什么时候用 `attachment` 引用替换 Base64。再按 SHA-256 找到原版 `DSH_HOME/attachments/v1/objects` 中的图片。 [原版 SDK 入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L85) · [原版准入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment/src/admission.ts#L49) · [原版本地对象库](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/store.ts)
2. 让回环服务拒绝 `/v1/files`。原版视觉路由 `deepseek-flash` 尝试上传一次，然后在 Messages 依次送出前置文本、带文件名和哈希的说明、内联图片、后置文本。换成 `deepseek-v4-pro` 后，原版跳过 Files API，用含短哈希的文字占位替换原图位置。比较两次实际 HTTP 请求，并检查两条路径都保存了会话引用。 [原版 provider 适配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L100) · [原版 Messages 序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L65)
3. 在课程端跑单端准入。先把有效 PNG 与错误 Base64 放进同一提示，检查整批失败且没有落对象。再试错报 MIME、超过 20 张、坏引用，以及附图的原生 `/compact`。有效 PNG、JPEG 和 WebP 可以保留原字节，GIF 实验保存首帧。用带大型注释的 PNG 和带 EXIF 方向的 JPEG 检查元数据去除与尺寸更新。重用完全相同的规范引用，然后在临时目录把哈希分桶替换成符号链接，确认引用校验拒绝它。 [Go 图片准入](../../go/cmd/dsh/sdk_images.go) · [Go 对象库](../../go/harness/images.go) · [TypeScript 对象库](../../ts/attachments.ts)
4. 跑跨语言用例。先完成一条图文提示，再发一条只含重复图片的提示，停住第二个模型请求并强杀进程。互换 Go、TypeScript 之后恢复会话，下一次请求应实发两张图片，文件名分别对应两次输入，磁盘只有一个对象。检查事件日志和成功回合中的 `user_content_blocks` 只保存引用。切到纯文本路由后，应在相同历史位置收到两个占位符。最后替换对象字节，视觉路径在发 HTTP 前报告 `attachment_corrupt`。 [Go Messages](../../go/harness/messages.go) · [TypeScript Messages](../../ts/messages.ts) · [跨进程契约](../../tests/contract.mjs)
5. 用固定官方 SDK 客户端分别给 Go 和 TypeScript 发一张合成蓝色图片。为课程进程设置 `DSH_VISION_MODELS=kimi/k3.1-pro` 并指向本机 Magpie。提示模型仅在红、蓝、绿、黄中选出图中主色。两端实际返回 `BLUE`，回合结束状态为 `completed`。SDK 事件中仍可取到附件引用。无外部模型的官方客户端验收可按第 4 节复跑。

课程的对象库位于 `DSH_STORE/.attachments/v1/objects`。Go 和 TypeScript 会对规范化后生成的对象计算哈希，使用的编码器不同，重编码的字节和哈希可能不同。两端都可以读已写入课程对象库的图片。第 16 阶段先跑通视觉内联，第 17 阶段继续验证上传成功和失效回退。

## 12. Files API 上传、复用与失效

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-files
npm run lesson -- 17
```

1. 把回环 Files API 从 404 改成返回文件元数据。截取第一条图片提示的两个 HTTP 请求。上传走同一 API 根下的 `POST /files`，multipart 的 `file` 带 MIME，另有两个字段以创建时间为锚申请七天有效期。响应确认字节长度以后，在真正的 `POST /messages` 里找到原顺序的附件说明和 `source.type: "file"`。两个请求都携带 `anthropic-beta: files-api-2025-04-14`。 [原版上传客户端](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/files-api.ts#L182) · [原版序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L65)
2. 对原版进程正常关机后重启。恢复同一个会话，再发文本，检查第一条续轮请求沿用上一次的文件 ID。让回环服务报告这个 ID 已过期。观察它只重新上传一次，随后再发一次 Messages 并换用新 ID。把上游对象、缓存文件 ID 与会话里的图片引用标在三行，定位重启时各自从哪里读取。 [原版上传索引](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/upload-index.ts#L110) · [原版失效判定](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/request-files.ts#L154)
3. 跑 Go → TypeScript 和 TypeScript → Go。用 PNG、WebP、重复 PNG 形成三块输入，确保首次只有两次上传，三个图块的顺序不变。换进程后让服务端只点名拒绝一个 ID，检查只补传一张。再以新凭据接管同一会话，应上传两张并使用新的一组文件 ID。课程索引保存在 `DSH_STORE/.attachments/v1/deepseek-files`，作用域绑定 provider API 根和凭据，记录键是规范化图像哈希。跟到记录锁和原子替换，检查晚到的过期响应是否会移除新版本。 [Go Files](../../go/harness/messages_files.go) · [TypeScript Files](../../ts/deepseek-files.ts) · [黑盒契约](../../tests/contract.mjs)
4. 挂起第一个进程的上传，从另一种语言发同一张图。第二个进程在记录锁处等待。强杀持有锁的进程，确认挂起的 HTTP 连接断开，等待者随后取得锁、上传并提交模型请求。将两个进程调换再做一次。
5. 把补传响应改成 404。对照失败之前的文件 ID 请求与之后的内联请求，确认所有图块一起切换并移除 Files beta header。再让上传先返回两次 429，检查只允许额外两次上传尝试。让 Messages 连续拒绝两代 ID，原回合应结束并报告 `provider_http`，下一回合才发布第三代。 [原版解析和回退](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L100) · [原版上传重试](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/file-store.ts#L285)
6. 用固定版 SDK 客户端，经 Magpie 的 `kimi/k3.1-pro` 在两端各重复蓝图提示。此次网关对两个 Files 请求均返回 404，两端改走内联，Messages 均返回 200，模型都给出 `BLUE`。文件引用路径用前五步的可控服务验收。

课程给每张图使用已规范化的对象作为请求版本。Files 请求最多 600 个图片出现位置，原始图像总量最多 128 MiB，内联时改用 20 MiB Base64 总量。第 18 阶段接上超限历史的图片卸载。原版模型专用请求变体、配额回收和磁盘索引互读仍待对齐。

## 13. 图片超限后的持久卸载

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-offload
npm run lesson -- 18
```

1. 固定发行包探针将限制设为两处图片，卸载粒度设为一处。在同一条提示发送同字节、不同显示名称的三块图。找到原版的 `user/message` 和 `image/offload`，后者的 `targets` 用当前消息事件序号和从零开始的图块序号指向第一处。回环模型收到第一块的文字占位和后两块的图。重启、恢复再发一条文本，只出现这一次卸载决策。 [原版选择逻辑](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-image-offload/src/image-offload.ts#L18) · [原版占位格式](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts#L111)
2. 跑课程的五图用例。数量上限为四处，数量粒度为两处，所以第一次决策卸载序号 0、1。Files API 返回 404 后，剩下三处又超过两图的 Base64 预算，第二次决策卸载序号 2。观察两个决策都写在首次 Messages 前。放行一次工具调用，下一步仍从两个图块与三个占位继续。把第二条记录改成已卸载的序号 1，恢复应该报告 `session_corrupt`。 [原版预算算法](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/request-images.ts#L43) · [Go 请求循环](../../go/harness/image_offload.go) · [TypeScript 请求循环](../../ts/image-offload.ts)
3. 在两端分别卡住一条已经写入卸载事件的 Messages 请求，再强杀。换另一种语言并恢复默认图片上限。模型依然在原位置收到卸载占位，同一内容的新图块可以再次进入请求。切到纯文本路由时，四处图块都用含短哈希的纯文本占位。切回视觉路由，原位置重新显示卸载占位，其他三处仍以图片发送。固定发行包的换路由探针也保留原卸载决策。 [Go 时间线投影](../../go/cmd/dsh/sdk_image_offload.go) · [TypeScript 时间线投影](../../ts/sdk-image-offload.ts) · [原版事件投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-image-offload/src/projection.ts#L40)
4. 先在高上限下写入图文历史，重新打开进程后降低内联预算，发送原生 `/compact`。观察同一次执行依次写下 `compaction/start`、`image/offload`、`compaction/summary` 和 `compaction/end`。选择范围是本次摘要的原始前缀。模型收到了缩减后的请求，摘要替换流程随后继续。 [原版普通步骤及摘要接入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-image-offload/src/index.ts#L25) · [双语言契约](../../tests/contract.mjs)
5. 真实模型使用本机 Magpie 的 `kimi/k3.1-pro`。用固定版 SDK 发红、绿、蓝三张合成图，要求模型按顺序报告实际可见图片的颜色。两端都记录第一处卸载，经过 Files 404 和 Messages 200，返回 `GREEN BLUE`。

本阶段覆盖 SDK 用户图片、请求重试与摘要重试。卸载通过会话事件投影为模型占位，图片对象仍可供新输入引用。第 19 阶段接上工具结果图片与可读路径，第 20 阶段接上卸载后的请求序列事件。

## 14. 让 read_image 的结果回到模型

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" read-image
npm run lesson -- 19
```

1. 在临时会话的创建目录下准备 `selected/fixture-image`，内容是无文件名扩展的合成 PNG。用 SDK 将当前目录切到 `selected`，再让回环模型同一步调用 `read_image` 读 `fixture-image` 和 `absent.png`。先核对工具的 `file_path` schema，再检查相对路径解析、无扩展名识别和缺失文件的 `FS_NOT_FOUND`。 [原版工具注册及执行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-image.ts#L288) · [原版路径处理](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-target.ts#L16)
2. 等成功工具回执后，找到对象库里的规范化副本。原版 `tool/result` 有原路径 `meta.path`、图像说明和图片引用。请求序列化后，三项依序为内容说明、规范化副本说明、实际图片，全部位于对应调用 ID 的 `tool_result.content` 里。缺失结果使用自己的调用 ID 和 `is_error: true`。 [原版工具结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L258) · [原版 Messages 序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L112)
3. 卡住携带两个结果的下一次模型请求，强杀当前进程并删除临时原文件。换另一种语言恢复，续轮仍从规范化对象读回图片，事件中没有重新派发旧工具。调换 Go、TypeScript 再执行。另起纯文本路由，支持扩展名的路径会在打开文件前得到 `MODEL_DOES_NOT_SUPPORT_IMAGES`，不支持的扩展名得到 `IMAGE_UNSUPPORTED_FORMAT`。 [Go 本地读图](../../go/harness/read_image.go) · [TypeScript 本地读图](../../ts/read-image.ts) · [双语言契约](../../tests/contract.mjs)
4. 将请求图像上限与卸载粒度设为一处。首次工具调用返回两张图，第一张变成对应工具结果内的占位，第二张走 Files API。让模型把第一张的规范化路径作为新工具参数再读一次，即使原文件已删除，新位置仍能走 Files API。检查卸载事件的目标是 `tool/result`。纯文本续轮在两次调用各自的工具结果中都使用含短哈希的纯文本占位。
5. 通过本机 Magpie 连接 `kimi/k3.1-pro`，为两端设置 `DSH_VISION_MODELS=kimi/k3.1-pro`。用固定版 SDK 发纯文本提示，让模型调用 `read_image` 读取临时工作目录中的合成蓝图。两端均产生含引用的工具事件，Files 返回 404 后，经 Messages 内联返回 `BLUE`。

课程沿用本地文件系统和已有对象权限。模型可用 `read_image` 读取说明中的规范化对象路径。原版专用文件系统映射、`fs/observed` 事件、工具结果渲染器和完整工具集仍待对齐。

## 15. 请求头、生成参数与请求序列

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" headers
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-offload
npm run lesson -- 20
```

1. 在固定发行包的 `initialize` 上显式传 `reasoningEffort: "low"` 和 `maxTokens: 1536`。发连续两次提示，检查第一次的 `request/header` 在输入入队并认领、消息写入之后出现，原因是 `initial`，第二次沿用头快照。打开回环 HTTP，核对 `max_tokens`、`thinking.type`、`output_config.effort` 及工具 schema。首次还会写 `request/context`。 [原版请求组装](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L637) · [原版默认参数来源](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/index.ts#L975)
2. 将固定版进程关机，再用同一路由和缺省参数恢复会话。恢复 RPC 完成后发提示，头事件是 `resume`，推理档位仍是 `low`，最大输出重新取 256000，`adapterDefaults` 只标记 `maxTokens`。在同一个新进程开一条全新会话，推理档位取 `high`，两个设置都标记为默认。课内分别从 Go 切到 TypeScript，再反向运行。另换成 `deepseek-flash`，普通请求取新模型默认档位，路由上下文记录 `systemPromptUpdate: "in-history"`。 [原版 SDK 恢复配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L724) · [原版头快照比较](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/request-header.ts#L44)
3. 用限两图的夹具制造同一步的图片卸载。第一次尝试记录 `initial`，持久化选择后，同一步重试记录 `series`，时序中只有一个 `step/start`。继续跑手动压缩，摘要请求走独立的压缩事件，压缩后的普通请求再记录一个 `series`。重启后若先压缩再发本进程首条普通提示，首条头事件为 `resume`，并带 `startsSeries: true`。 [Go 头快照](../../go/cmd/dsh/sdk_request_header.go) · [TypeScript 头快照](../../ts/sdk-request-header.ts) · [双语言验收](../../tests/contract.mjs)
4. 用固定版 SDK 启动两个课程进程，连接本机 Magpie 的 `kimi/k3.1-pro`。初始化传 `reasoningEffort: "low"`、`maxTokens: 512`。让模型回复 `READY`，在两个进程的首条头快照和 HTTP 中检查 `low` 与 `512`。两次真实请求均返回 200。

课程从同一份已解析参数构建头快照和普通请求体。配置或工具 schema 发生变化时，状态机有 `change` 分支。当前 SDK 的路由和工具配置在会话内固定，跨进程切换使用 `resume`。第 21 阶段接上系统提示事件，第 22 阶段核对跨进程的工具增减消息。

## 16. 系统提示、路由投影与压缩重建

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" system-prompt
npm run lesson -- 21
```

1. 用固定发行包启动一个带 `DSH_SYSTEM_PROMPT` 的会话，连续发两次提示。在第一步找到位于 `user/message` 之前的 `system/message`，按 `source.sections[0].contentIndex` 找到指令。两次 Messages 请求都有相同的顶层 `system`，第二步沿用已记录的提示。 [原版步骤装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L441) · [原版提示准入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/admission.ts#L88)
2. 正常退出后换一条部署提示，用 `deepseek-flash` 恢复。同一个变更在会话中先于用户消息，在 Messages 的 `messages` 内紧跟对应 `user` turn。首条提示仍在顶层。再用 `deepseek-v4-pro` 恢复，按原顺序将首条提示、替换通知和新提示合并进顶层 `system`。课程双向交换写入进程，再用空配置清除部署提示，核对清除通知和空的指令块。 [原版 Messages 投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L85) · [双语言契约](../../tests/contract.mjs)
3. 用长回合制造可压缩的历史，改变部署提示后执行原生 `/compact`。摘要请求仍携带原系统首节点，`shadowedSeqs` 从后面的历史开始。课程实验在摘要成功后关闭进程，换另一种语言恢复，再发普通提示。核对 `source.reset` 与 `sourceEventSeqs`，确认新进程从日志恢复待重建状态，用当前部署提示替换首节点。Messages 此时只发送有效指令。 [原版压缩范围](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L110) · [原版提示重建](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/index.ts#L835) · [Go 系统提示](../../go/cmd/dsh/sdk_system_prompt.go) · [TypeScript 系统提示](../../ts/sdk-system-prompt.ts)
4. 用固定版 SDK 启动两个课程进程，经本机 Magpie 请求 `kimi/k3.1-pro`。系统指令指定 `ORCHID`，用户只要求按系统指令回答。对照每个进程的 `system/message` 和进网关的 HTTP `system`。两次请求均返回 200，两个模型回答均为 `ORCHID`。Flash 和 Pro 的历史位置由可控回环请求验证。

目前支持进程启动时配置的单个部署提示。原版的动态提示贡献、完整提示接管和模板仍待对齐。第 22 阶段接上工具目录的变更历史。

## 17. 工具目录变更与路由投影

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" tool-updates
npm run lesson -- 22
```

1. 从固定发行包启动 `sdk-minimal`，以临时 patch 关闭 `read_image`。跑第一轮，记录原有工具目录和 `request/header`。回环 provider 只回复文本。
2. 启用 `read_image` 后用 Flash 恢复。`developer/message` 的 `tool-addition` 通过 `headerSeq` 引用刚落盘的请求头。在线上请求里，`tools` 给 `read_image` 加 `defer_loading: true`，对应的 `tool_addition` 放在触发变更的用户 turn 后。
3. 用 Pro 恢复同一历史，`read_image` 变成直接可用的声明。再关闭它并切回 Flash。日志保留 `tool-removal`，请求重建声明后省去 `read_image` 和旧激活块。 [原版记录变更](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L673) · [原版工具投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts#L366)

4. 在课程端以 `DSH_PROFILE=status-only` 发第一轮，切换到另一端并用 `DSH_PROFILE=default` 恢复。新请求头中的工具定义仍是完整可用目录。对着同一条日志，在 Flash 的 `tools` 内找延迟声明，在 `messages` 内找 `tool_addition`。Pro 直接声明工具。再切回 `status-only`，夹具故意请求已移除的 `catalog_total`，执行层回填带 `is_error` 的同 ID 结果。恢复默认目录后重新激活两项。把第一条新增记录的 `headerSeq` 改成更早的事件号，恢复立即返回 `session_corrupt`。 [Go 日志折叠](../../go/cmd/dsh/sdk_tool_history.go) · [TypeScript 日志折叠](../../ts/sdk-tool-history.ts) · [共享契约](../../tests/contract.mjs)
5. 在新工具刚登记后令回环 provider 失败，保留处于末尾的激活消息。换另一种语言并以 `status-only` 启动，执行 `/compact`。压缩选中的前缀缺少激活消息，摘要请求仍按最近请求头发送三项直接声明。摘要成功后再发普通提示，首条新序列记录 `resume` 和 `startsSeries: true`，按当前权限只声明 `catalog_status`。 [原版摘要请求](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/summarizer.ts#L143) · [Go 模型工具投影](../../go/harness/tool_history.go) · [TypeScript 模型工具投影](../../ts/tool-history.ts)
6. 用固定 SDK 客户端经 Magpie 请求 `kimi/k3.1-pro`。两种语言从 `status-only` 会话恢复到默认目录后，模型都调用了新增的 `catalog_total`，工具返回 `total:28`，模型最终均给出 `28`。六次 Messages 请求均返回 200。Flash 的历史激活与重建使用固定版发行包和回环请求验收。

本阶段覆盖 SDK 工具目录在进程边界的增减、已测 Messages 路由及手动摘要。原版同一进程内动态注册、MCP、其他路由的增减能力及延迟加载配置仍待对齐。

第 24 阶段复核了请求头。Flash 的 `tool_addition` 带 `mid-conversation-tool-changes-2026-07-01`，和 Files ID 同时使用时发送 `files-api-2025-04-14,mid-conversation-tool-changes-2026-07-01`。两种语言均验证移除激活记录后仍能单独使用 Files 标记。 [原版请求头组装](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L144)

## 18. 模型用量和输出上限

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" usage
npm run lesson -- 23
```

1. 在 `message_start` 中给输入、输出、缓存读和缓存写分别填 `10`、`1`、`30`、`12`。先用一个没有结束原因的 `message_delta` 将输出更新为 `2`，再用一帧更新输入为 `11`、输出为 `8`、缓存写为 `13`。漏填的缓存读仍是 `30`。
2. 两条会话分别以 `end_turn` 和 `max_tokens` 结束。两条 `assistant/message` 的最终用量都是 `11 / 8 / 30 / 13`，总计 `62`。在 `turn/end` 分别读到 `completed` 和 `max-tokens`。 [原版 SSE 用量合并](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/translate.ts#L35) · [原版助手结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L555)
3. 给耗尽上限的响应同时附上一个完整工具调用和一个只有部分参数的工具调用。两者都不会进入 `assistant/message` 和回放元数据，也不会下发给工具执行层。课程两端再验证没有正文时仍可记录用量，换另一种语言恢复后只回放保留下来的内容。将 `output_tokens` 改为负数，回合报 `MALFORMED_RESPONSE`。 [原版组装裁剪](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/assembler.ts#L135) · [共享契约](../../tests/contract.mjs)
4. 在第一步的 HTTP 响应挂起时切换会话目录。放行一个 `max_tokens` 响应，下一步仍会消费已排队的目录上下文。即使这一步正常结束，整个回合仍记录 `max-tokens`。 [原版回合循环](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L356)
5. 用相同会话连发两次 `/compact`。第一次让摘要触及上限，只有结束失败事件。第二次正常返回，摘要替换成功，`compaction/summary.usage` 保存这次独立的用量。 [原版摘要结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/summarizer.ts#L160) · [Go 用量解析](../../go/harness/token_usage.go) · [TypeScript 用量解析](../../ts/token-usage.ts)
6. 用固定 SDK 客户端经 Magpie 请求 `kimi/k3.1-pro`。每端各发一个普通请求和一个上限为 32 token 的请求。四次 HTTP 均返回 200，原始 SSE 的用量与 SDK 事件逐项一致。两次限额请求都实际返回 `max_tokens`，SDK 报 `max-tokens`，输出计数为 32。

本阶段记录 Messages 适配器的每次成功响应和成功摘要用量。第 24 阶段接上失败流的逐帧落盘。实时流发布、跨 provider 汇总和费用统计仍待对齐。

## 19. 助手流片段和失败尝试

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" usage
npm run lesson -- 24
```

1. 将一段正文拆成两个 SSE 文本片段，核对 `assistant/message.stream` 中的 `text-chunks.texts`、`time0` 和 `dt`。再发乱序编号的推理块及工具参数。日志用块的到达顺序编号。在 `max-tokens` 响应中，末条 `finish.replayState` 仍含完整块索引，正式回放则只含保留的正文和推理。 [原版流编码](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/assistant-stream.ts#L99) · [Go 流记录](../../go/harness/assistant_stream.go) · [TypeScript 流记录](../../ts/assistant-stream.ts)
2. 在正文之后发送非法用量、`refusal` 或提前关掉 SSE。固定版分别验证格式错误、`CONTENT_REFUSED` 和 `STREAM_CLOSED`，并写下没有表层变更的 `assistant/attempt`。拒答前已报告的用量留在原始流中。用另一种语言恢复课程会话，下一步的模型请求里只有之前正式结算的助手内容。 [原版尝试生命周期](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/assistant-stream.ts#L49) · [双端契约](../../tests/contract.mjs)
3. 送出正文、推理和一个尚未完成的工具调用，再挂住 SSE 并主动 `shutdown`。在磁盘检查 `interrupted: true` 的助手事件和原始工具片段。换另一种语言恢复后，模型看到正文和推理，工具未派发。固定发行包也通过同一主动关机场景。
4. 使用固定 SDK 客户端经 Magpie 请求 `kimi/k3.1-pro`。两端分别完成一次 `catalog_total` 调用和续轮，四次 HTTP 均返回 200。每个请求分别展开 `text-chunks`、`reasoning-chunks` 与 `tool-call-chunks`，实际分片和网关 SSE 一致。

## 20. 请求错误与同一步重试

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" provider-errors
npm run lesson -- 25
```

第一次让回环 provider 返回 HTTP 429 和 `Retry-After: 0.035`。原版在同一步先写失败的 `assistant/attempt`，再写 `llm/retry` 和 `llm/retry-started`。重试的模型输入指纹相同，原版扩展的会话日志游标随新事件前进。换成 HTTP 401，或让 429 返回 30 秒的等待时间，原版都直接结束。探针只记录模型输入指纹和游标。 [原版错误分类](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/transport.ts#L33) · [原版重试](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-retry/src/index.ts#L210)

1. 在同一条输入上连发两次 429，然后放行成功回答。核对两次退避共享同一 `retryId`，原始提示、请求头和 `step/start` 各出现一次。持续返回 503 时，加上第一次请求总共发送六次。带内 `overloaded_error`、连接断开和响应中途断开同样进入退避。中途断开的前缀留在失败记录里。 [Go 重试与恢复](../../go/cmd/dsh/sdk_retry.go) · [TypeScript 重试与恢复](../../ts/sdk-retry.ts) · [双端契约](../../tests/contract.mjs)
2. 分别模拟认证失败、余额不足、上下文超限和 30 秒 `Retry-After`。回合保留结构化终止原因。HTTP 和带内错误本地生成描述，探针确认 provider 回显内容没有写入事件。Go 和 TypeScript 互换恢复已经重试成功的会话。篡改启动事件的 `retryId` 后，恢复返回 `session_corrupt`。 [Go 错误分类](../../go/harness/messages_errors.go) · [TypeScript 错误分类](../../ts/messages-errors.ts)
3. 在 `llm/retry` 写盘后、计时结束前关机。日志只有退避决定，HTTP 总数仍为一。换另一种语言恢复后发新提示，才出现第二次 HTTP 请求。
4. 经回环入口注入一次 429 和 35 毫秒等待，再把重试请求转发给 Magpie 的 `kimi/k3.1-pro`。两端重试的模型输入与首次请求相同，两次真实 Magpie 请求均返回 200，模型均回答 `READY`。此处的 429 由回环入口生成。

本阶段使用原版的默认请求重试策略。可配置及无限重试模式和原版请求扩展字段仍待对齐。上下文超限后的自动压缩见下一节。

## 21. 上下文超限与自动压缩

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" auto-compaction
npm run lesson -- 26
```

固定发行包用临时配置保留 80 token 的近期上下文。先发长历史和短尾部，再让第三轮第一次普通请求收到 `context_length_exceeded`。实际请求依次经过旧历史、短尾部、超限、摘要、恢复。失败尝试发生在 `compaction/start` 前，摘要 HTTP 带 `x-deepseek-harness-compact: 1`。摘要提交后记录新的 `request/header` 序列，第三轮仍只有一次 `step/start`。恢复请求携带检查点，长历史已经移出请求。 [原版超限恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L240)

1. 先追踪同一个 step 的超限错误。在 Go 的 `retryStep` 和 TypeScript 的 `retryModel` 查看 `assistant/attempt` 怎样先落盘。到原版的 `agent/request-error` 监听器查看超限恢复的次数，再和普通退避策略比较。 [Go SDK](../../go/cmd/dsh/sdk_retry.go) · [TypeScript SDK](../../ts/sdk.ts) · [原版恢复入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L240)
2. 对照 `compaction/start`、`compaction/summary`、带 `surfaceOp: replace` 的检查点、`compaction/end`。自动压缩归属正在执行的 turn。摘要和替换提交后，再刷新系统提示和被替换的目录快照。读重发请求，定位旧长文、检查点和当前输入分别出现在哪一轮。 [原版压缩事务](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L205)
3. 重跑拒绝摘要、重发仍超限两个分支。前者保持原表层，后者保留已写入的检查点。读成功回合 journal 的第一条用户消息，再从另一种语言续跑，核对对话表层历史经过压缩、journal 的原始输入仍可对应到准入事件。 [双向黑盒用例](../../tests/contract.mjs)
4. 在摘要请求挂起时强杀运行时，换另一种语言恢复。确认恢复过程没有立即发 HTTP 请求。由新输入触发的下一次超限生成独立检查点，先前未完成的摘要没有进入表层。

固定 SDK 客户端驱动两端，经回环注入超限和摘要，再把重建后的普通请求发给 Magpie 的 `kimi/k3.1-pro`。两次真实请求均返回 200，回复为 `READY`。重发保留当前提示和检查点，旧长文已退出请求。

这一阶段覆盖 provider 已返回超限时的恢复。按令牌压力提前压缩及切换低容量模型见下一节。先裁剪再重测的路径见工具结果裁剪实验。

## 22. 按令牌压力提前压缩

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" pressure-compaction
npm run lesson -- 27
```

固定发行包在临时配置中设置 `thresholdRatio: 0.002` 和 `retainTokens: 1`。先提交短输入，再提交长历史。第三轮已开始但还没接纳该步输入时，原版先生成摘要并提交替换。该轮第一次普通请求携带检查点、保留的助手尾部和本轮输入，旧长文已退出表层。与上一节的超限恢复对照，提前压缩发生在 `step/start` 前，整个过程没有 `assistant/attempt`。 [原版预步骤入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L187)

1. 先走 `measurePressure`。对照估算分支与真实用量分支两组夹具。两组的工具声明都算入信封，第二组的短历史只在上一回复报告较高用量时触发。将摘要前后的表层差额加到原基线上，再判断是否已经跌破阈值。 [Go 测量](../../go/cmd/dsh/sdk_pressure.go) · [TypeScript 测量](../../ts/sdk-pressure.ts) · [原版测量](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/index.ts#L151)
2. 运行第二步压缩用例。先收到一次工具调用和回填，再在下一步前检查 `step/end`、压缩、`step/start` 的顺序。保留量从尾部回算，若切点落进工具对就再往前移。续轮发送检查点和完整工具对，journal 仍记录当次原始输入和工具结果。 [原版范围选择](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L118)
3. 用较小的目标窗口恢复旧会话。比较摘要和正式请求的 `model` 字段。将摘要请求替换为 401，验证同一路由仍可继续，切换模型则停止在输入准入前。换回旧路由再唤醒，观察退回队首的用户消息只进入一次表层。 [原版切换预算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L187)

固定 SDK 客户端通过回环写入两轮合成历史。Go 和 TypeScript 各自通过 Magpie 发送真实的摘要请求和第三轮普通请求，均使用 `kimi/k3.1-pro`。四次 HTTP 都返回 200，两个普通回复均为 `READY`，截获的普通请求已经携带真实摘要生成的检查点。

## 23. 裁剪工具结果

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" tool-prune
npm run lesson -- 28
```

运行结果按 `below pressure`、`pressure`、`overflow` 分组。三个场景各用独立日志和回环服务。只在同一组内比较裁剪前后的请求，并确认写入端退出后另一种语言才恢复。

在固定发行包的 `sdk-minimal` 里临时挂载工具结果裁剪插件和只读文件工具。合成文件的结果超过压力阈值。原版在进入第二步前相邻追加 `compaction/prune` 与替换型 `tool/result`。两条记录均指向原始结果，替换保留工具调用 ID、结果头尾及中间裁剪标记。压力已经降到阈值以下，因此第二步直接使用短结果，整个回合没有发出摘要请求。 [原版结果裁剪](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-tool-result-pruner/src/index.ts#L136) · [原版裁剪后重新计量](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L372)

1. 对照课程使用 `read_image` 的长路径夹具。降低裁剪字符预算，打开裁剪器。相同工具结果在低压力时仍完整送出，压力升高后才会替换。把 Unicode 文件名放到裁剪边界上，确认保留的头尾和图片块都能逐项匹配。 [Go 裁剪](../../go/cmd/dsh/sdk_prune.go) · [TypeScript 裁剪](../../ts/sdk-prune.ts)
2. 检查 `compaction/prune` 中的 `shadowedTokenCount` 和下一条 `tool/result` 的 `sourceEventSeqs`。原结果保留在成功回合文件和事件日志，第二步的普通请求只使用替换后的文本和图片。换语言恢复时关闭裁剪器，确认已提交的结果依然生效。
3. 在第二步注入超限，再拒绝摘要。两端仍从已提交的裁剪重发一次，并保留之前记录的图片卸载位置。强杀发生在正在摘要时，另一端恢复后不会补派工具，首个恢复请求带新的序列标记。篡改替换记录引用则拒绝恢复。 [原版超限时的持久进展](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L248)

固定 SDK 客户端用回环注入首轮工具调用和用量。两端实际执行 `read_image`，裁剪后由 Magpie 的 `kimi/k3.1-pro` 接收第二步。两次续轮都返回 HTTP 200 和 `READY`。捕获的请求含短文本及内联图片，裁剪已使压力降到测试阈值以下。

## 24. 请求图像尺寸与令牌压力

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-pressure-vision
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-pressure-text
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-pressure-offloaded
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-resize
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-offload
npm run lesson -- 29
```

两个探针都以六处合成 PNG 和同一保留策略开局。在 `deepseek-flash` 上，首次普通请求与摘要各携带六处图片，第二轮请求携带检查点。换为 `deepseek-v4-pro` 后，原版只按图片的文字替代计价，第二轮直接执行。固定源码还给出请求投影尺寸和视觉令牌数的配对测试，及已卸载图片仅按占位说明计价的例子。 [原版视觉请求计价](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/request-pricing.ts#L91) · [原版计量折叠](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/route-pricing.ts#L30)

1. 从 `1224×1429` 的源 PNG 开始，先查准入事件里的尺寸和哈希，再解码实际 HTTP 请求里的图片。原版和两端在这组夹具上都发送 `1187×1386`。有透明通道的图用 WebP，不透明图用 JPEG。共享几何夹具验证按发送尺寸计价为 992 token。 [Go 图像投影](../../go/harness/request_image.go) · [TypeScript 图像投影](../../ts/request-image.ts) · [原版投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/image-tokens.ts#L111)
2. 先让 Files API 成功，续轮验证可复用投影上传记录。再换语言并隔离文件缓存，模拟 Files 不可用，检查内联发送的格式、透明通道和尺寸。上传和内联都读取同一来源的请求版本，并按其实际字节数执行预算检查。
3. 用视觉、纯文本和只保留一处视觉图片的夹具核对压力。检查点是否生成取决于路由估价及阈值。用于回放的 `shadowedTokenCount` 仍按固定结构估价。固定版的超限探针在首次请求头后记录带 `IMAGE_OFFLOAD_REQUIRED` 和 `offloadImages` 的 `assistant/attempt`，再记录卸载和同一步的新请求头。用第 31 阶段对照两端的失败和恢复。 [原版摘要收缩判断](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/region.ts#L420) · [第 31 阶段实验](#26-记录图片预算失败尝试)
4. 对有卸载历史的会话切换模型。原版在纯文本请求用同一种占位替代所有图块，切回视觉请求后从原日志恢复卸载占位。课程两端在互相接手会话后复现这一过程，工具结果内的图片位也采用相同的纯文本投影。 [原版纯文本图片投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts#L288)

Go 和 TypeScript 各向 Magpie 的 `kimi/k3.1-pro` 发出一次请求。回环入口使 Files 回退为内联，并解码校验送出的 JPEG 和 WebP 两种图片。两个真实请求都返回 HTTP 200 和 `READY`。

## 25. 跨重启复用请求图像变体

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-resize
npm run lesson -- 30
```

上一步的 Files 记录可以复用上传结果，准备同一张大图时仍要编码。把同一份课程存储交给另一种语言时，编码器产出的字节可能变化，Files 也可能再次上传。先运行第 30 阶段的两个换进程用例，看变体目录如何从空目录变成两份可复用的对象。并发用例在两端各打开一个会话，为同一张大图检查上传次数。

1. 跑固定发行包的探针。它会把两张大图的变体写到 `$DSH_HOME/cache/attachments/request-images` 下。取出两个文件名，按顺序找到描述中的变换版本、原图哈希、目标宽高、软硬字节限制、缩放参数与编码参数。把策略哈希和文件内容哈希分别标出来。重启后对照实际内联字节及文件的索引节点与修改时间，观察两份文件继续复用。 [原版策略键](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/request-image.ts#L67)
2. 在 Go 的 `ImageStore.readRequestImage` 和 TS 的 `readRequestImage` 各追一次加载。先按会话引用校验原对象，再用同一策略描述算变体键。尺寸和字节都满足要求的小图直接发送。冷路径锁定该键，复查后用同目录临时文件发布。用两端并发请求对照解析后的 Files ID 和磁盘实际字节。 [Go 实现](../../go/harness/request_image_cache.go) · [TypeScript 实现](../../ts/request-image.ts)
3. 给一份变体写入坏字节，或写入尺寸有效的 CMYK JPEG，关闭旧进程再续跑。让 Files 返回 405，比较内联块与修复后的缓存。健康文件保持原索引节点和修改时间。最后破坏同一会话的源图对象，检查 SDK 报 `attachment_corrupt`，模型端没有新增请求。 [双端契约](../../tests/contract.mjs)

固定发行包的缓存验证与上传索引分别以策略键定位变体和租约。课程缓存沿用相同策略键，将变体放在课程存储内。同一有效变体可以由 Go 或 TS 首先写入。第 32 阶段让课程的 Files 租约也使用策略键。 [逐模型图像策略](#27-原版的逐模型图像策略)

用固定 SDK 客户端经 Magpie 请求 `kimi/k3.1-pro`。两种语言分别完成真实首轮，再交给另一端恢复会话。回环入口让 Files 改走内联，并逐一核对续轮的两张图与缓存字节一致。两条首轮和两条续轮均返回 HTTP 200，续轮回复均为 `READY`，磁盘缓存文件未重新写入。

## 26. 记录图片预算失败尝试

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-offload-double
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-offload-summary
npm run lesson -- 31
npm run lesson -- 18
```

给 SDK 同一份 PNG 的五个出现位置。把 Files 请求的数量上限设成四、移除粒度设成二，再让回环 Files API 返回不支持。内联 Base64 上限刚好容纳两处。先看固定版的事件，再在课程进程中指定相同参数。

| 到达的位置 | 已记录的失败 | 随后发出的请求 |
| --- | --- | --- |
| 第一次请求头 `initial` | `IMAGE_OFFLOAD_REQUIRED` 说 `raw` 预算需移除 2 处 | 写下索引 0、1，原步开始新请求序列 |
| 第一个 `series` 请求头 | Files 回退后，`base64` 预算还需移除 1 处 | 写下索引 2，原步再次开始新请求序列 |
| 第二个 `series` 请求头 | 两处图片符合预算 | 一个 Messages 请求携带三处文字占位和两张内联图 |

1. 对照两端的 Messages 适配器与原版预算检查。原版和两端将预算错误放进同一形状的 `finish`，用 `offloadImages` 保留这次选择需要的数量。检查两个失败都在 `turn: 1, step: 1`，没有 `llm/retry` 和 `llm/retry-started`。 [原版预算错误](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/request-images.ts#L98) · [Go 适配器](../../go/harness/messages.go) · [TypeScript 适配器](../../ts/messages.ts)
2. 追踪 SDK 故障处理。先在日志写 `assistant/attempt`，再写使用消息序号和图块序号定位的 `image/offload`，用重算后的表层继续原步骤。将真正发出的 Messages 挂起并强杀进程，换语言恢复。同一份日志的两条失败记录仍在，模型续轮收到投影后的历史。 [原版 agent 结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L523) · [Go 故障处理](../../go/cmd/dsh/sdk_retry.go) · [TypeScript 故障处理](../../ts/sdk.ts) · [双向契约](../../tests/contract.mjs)
3. 使用手动 `/compact` 再触发一次内联超限。固定版和两端记录 `compaction/start`、`image/offload`、`compaction/summary`、`compaction/end`。摘要重新投影自己的前缀，只留下一个图块进入摘要请求。 [原版压缩监听器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-image-offload/src/index.ts#L32)

用固定 SDK 客户端将两端通过 Magpie 接到 `kimi/k3.1-pro`。回环入口模拟 Files 不支持，核对普通步骤两条失败记录及最后一个请求的三个占位和两个内联图块，再转发给 Magpie。两端各收到一次 HTTP 200，均回复 `READY`。

## 27. 原版的逐模型图像策略

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-model-policy
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-model-policy-files
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-model-policy-pressure
npm run lesson -- 32
```

对固定发行包配置六个视觉路由，依次重启并恢复同一会话。只提交一次 `1224×1429` 的 PNG。每次都解码内联或 Files 上传的 JPEG，记录尺寸、字节数及磁盘变体数量。

| 路由图像配置 | 实际尺寸 | 累计缓存变体 |
| --- | --- | --- |
| 默认视觉网格 | `1187×1386` | 1 |
| `imagePixelBudget: low` | `474×553` | 2 |
| `imagePixelBudget: 262144` | `474×553` | 2 |
| `imagePixelBudget: 900000` | `878×1025` | 3 |
| `low` 和 `imageTargetBytes: 1` | `474×553` | 4 |
| `low` 和 `imageTargetBytes: 4194304` | `474×553` | 5 |

`low` 与等效数值预算复用同一份发送字节和 Files ID。软字节目标设为 1 时，原版仍发送合法 JPEG，字节数从 3196 降到 2717，尺寸保持 `474×553`。把目标从默认 2 MiB 提到 4 MiB 后，原版生成同样的 3196 字节，给不同策略分别保存变体和 Files ID。六个路由共上传五次。 [原版路由策略](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/request-pricing.ts#L46) · [原版面积取整](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment/src/request-projection.ts#L21) · [原版上传索引](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/upload-index.ts#L151)

1. 用相同的模型目录片段启动两种课程进程，从同一会话交替恢复。下面的 YAML 可以直接作为 `--profile sdk-minimal --patch <file>` 的输入。SDK 初始化中的模型 ID 决定发送尺寸和软字节目标。会话引用继续指向源图。 [Go 配置入口](../../go/cmd/dsh/sdk_model_catalog.go) · [TypeScript 配置入口](../../ts/sdk-model-catalog.ts)

   ```yaml
   - id: llm-deepseek
     config:
       models:
         - id: kimi/k3.1-pro
           inputModalities: [text, image]
           imagePixelBudget: low
           imageTargetBytes: 2097152
   ```

2. 两端逐项对照五个策略哈希、上传文件名与 Files ID。回环服务只拒绝 `low` 的 ID。等效数值路由重新上传并取得新 ID，4 MiB 路由仍复用自己的 ID。升级后，旧课程租约的内容哈希索引会在对应图片首次发送时由新上传建立策略键索引。默认图像变体文件仍可复用。 [Go Files](../../go/harness/messages_files.go) · [TypeScript Files](../../ts/deepseek-files.ts)
3. 给两个模型相同的上下文窗口、截断阈值和四处图片。默认尺寸使第二轮先摘要，再带检查点续跑。`low` 在第二轮直接发送原历史。固定版、Go 和 TypeScript 的摘要判断一致。把图像策略加到纯文本模型，或给它非法面积、非法字节数、重复模型 ID，课程进程在启动时会拒绝配置。 [双端契约](../../tests/contract.mjs)

真实模型验证使用固定 SDK 客户端。Go 通过低像素策略向 Magpie 的 `kimi/k3.1-pro` 发出 `474×553` JPEG。TypeScript 恢复同一会话，按 900000 像素策略发出 `878×1025` JPEG。回环入口模拟 Files 不支持，再把内联请求转发给 Magpie。两次 HTTP 均返回 200，回复都是 `READY`。

## 28. 原版的 Files 配额恢复

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-files-quota
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-files-quota-parallel
npm run lesson -- 33
```

固定发行包的补丁将 `fileQuotaCleanupBatch` 设为 1。回环服务在首次上传返回 Files 配额错误，提供两页合成库存。跟踪五次 Files 请求，依序是上传、列第一页、用游标列第二页、删除最旧的 Harness 文件、重试上传。第二页里更老的普通文件保留，新的文件 ID 随后进入 Messages。关闭进程并恢复会话，原版复用该 ID。探针的库存和删除操作都在回环夹具中。 [原版配额恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/file-store.ts#L285) · [原版分页选择](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/file-store.ts#L383)

1. 给两个课程进程传入同样的 `llm-deepseek.config.fileQuotaCleanupBatch: 1`。在上传的 429 中提供 `file_quota`，让适配器从错误字段识别配额分支。读 Go 的 `reserveQuotaSlot` 和 TypeScript 的 `reserveQuotaSlot`，标出回应上传、翻页、确认删除和重发的位置。先用一种语言获得新租约，再用另一种语言恢复。同一图块发送相同 Files ID，回环库存操作总数保持五次。 [Go 配额分支](../../go/harness/messages_files_quota.go) · [TypeScript Files](../../ts/deepseek-files.ts)
2. 改成两张不同的图，并把批次设为 2。在两笔上传都到达后同时返回配额错误。固定发行包和课程两端都只翻一次库存，两笔上传分别使用一个已回收的名额。对照删除顺序，第二个被删的是曾当作游标的文件，所以分页必须先结束。 [原版重叠恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/file-store.ts#L316)
3. 对照四种回退结果。省略批次设置时，一次上传失败后直接内联。库存只有普通文件时，仅查询库存。第二页无效时，前一页的候选也保留。回收后再次遇到配额错误时，直接内联本轮图片。用 Messages 的图片块确认最终格式。 [双端契约](../../tests/contract.mjs)

课程用显式批次设置启用会产生 Files 删除的行为。固定发行包的默认回收批次为 100。本阶段的并发名额在同一适配器内协调，原版及课程的成功租约均可跨重启复用。 [原版默认值](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/defaults.ts#L24)

真实模型验证使用固定 SDK 客户端。回环夹具模拟回收后仍然配额不足，Files 查询和删除都在夹具内完成。两端成功送给 Magpie 的 `kimi/k3.1-pro` 请求各带一张内联 PNG，均返回 HTTP 200 和 `READY`。TypeScript 首次请求在 HTTP 200 后触发 SDK 重试，单请求探针结束后独立复跑成功。

## 29. 原版的 Files 租约磁盘索引

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-files
npm run lesson -- 34
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" images-files-handoff
```

固定发行包在 `$DSH_HOME/llm-deepseek/files-v3.json` 写入 `formatVersion: 3` 和记录数组。探针核对附件 ID、变体 ID、文件字节数，以及以毫秒记录的创建与到期时间。索引的作用域从 Files API 根路径和按名称排序的认证头生成。探针按合成连接重算该作用域，匹配结果只输出布尔值。 [原版索引字段与作用域](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/upload-index.ts#L13)

1. 在回环夹具中给锁文件写入已退出进程的 PID。续轮先用磁盘中的 Files ID，遇到拒绝后接管锁并重新上传。最终只留一条映射，附件、变体和作用域保持一致，文件 ID 更新，锁文件随写入结束移除。 [原版代际替换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/upload-index.ts#L170) · [原版文件锁](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write/src/index.ts#L258)
2. 保持模型、图像和端点，换一个合成凭据重启。原版在同一索引保留两个作用域下的条目。两条记录的附件 ID 和变体 ID 一致，各自引用独立 Files ID。 [固定版探针](../../tests/official-sdk.mjs)

3. 准备一个空目录作为 `DSH_HOME`。通过固定发行包首次上传合成 PNG，保留索引，退出进程。Go 用独立的 `DSH_STORE` 启动新会话，发送同一张图。查看 Files 请求计数，应保持 1。模拟 Messages 拒绝旧 ID，Go 上传第二次并更新索引。重新启动原版，可直接用 Go 写下的第二代 ID。随后让 TypeScript 替换第三代，再由原版验证。五个进程使用不同会话，避免把租约互读误认为会话磁盘互读。 [固定版接力探针](../../tests/official-sdk.mjs)
4. 在回环中同时完成两种语言的上传，先阻塞原版格式的 PID 写锁。确认两笔上传都已返回但 Messages 仍未发出。释放锁后两个进程各自读取最新快照，再写入各自的租约。核对两条记录都保留。另一个夹具在上传响应前发布同一变体的胜出记录，检查两端只清理自己刚上传的重复文件。 [Go 索引](../../go/harness/messages_upload_index.go) · [TypeScript 索引](../../ts/deepseek-upload-index.ts)
5. 用课程旧格式预放一个有效租约，验证第一次请求使用旧 Files ID，索引转为原版的毫秒时间与变体字段。迁移在写锁内先移除旧缓存条目，再发布新记录。两次操作之间若进程中断，下次可能重传。这样服务端已淘汰的旧 ID 不会从旧缓存重新进入索引。 [双端契约](../../tests/contract.mjs)

原版索引和课程共用 PID 写锁。课程两端保留独立的按变体上传锁，保证同一课程变体在两个进程间仍只上传一次。课程的显式 `DSH_STORE` 可单独运行在隔离目录。路径优先级与回退行为见运行时契约。 [运行时契约](../protocol.md)

固定 SDK 客户端用同一个 `DSH_HOME` 和两个课程目录启动 Go、TypeScript。回环只接受一次 Files 上传，后一进程发给回环的 Messages 使用相同文件 ID。回环将合成 ID 换回内联 PNG，去掉工具声明，再发给 Magpie 的 `kimi/k3.1-pro`，两端均返回 HTTP 200、`end_turn` 和 `READY`。较早的探针曾出现 HTTP 200 后转入工具调用，以及第二次请求收到 HTTP 400。实测通过的范围是共享索引之后的图片模型调用，Files API 仍由本地夹具提供。

## 30. 从持久事件核算整轮用量

```sh
npm run lesson -- 35
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" usage-turns
```

原版浏览器回合尾部调用 `deriveTurnTokenUsage`。它在 `turn/start` 和 `turn/end` 之间按步骤打开模型尝试，用 `assistant/attempt` 或 `assistant/message` 结算。`llm/retry-started` 才打开下一次重试。调度后取消的重试没有新增用量。 [原版回合尾部](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/client/ui-chat/src/client/conversation-nodes/turn-tail.ts#L91) · [原版用量折叠](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/turn-usage.ts#L178)

1. 让固定发行包和两端各执行同一组四轮提示。首轮的工具往返产生两个成功请求，用量 12 加 16，整轮为 28。第二轮先收 HTTP 429，再成功，成功请求的 16 留在 `assistant/message.usage`，整轮的字段省略。第三轮拒答带完整用量，整轮仍为 12。第四轮正常收尾为 16。 [回环场景](../../tests/turn-usage-fixture.mjs)
2. 对照已有用量的失败尝试与重试。夹具写出失败用量 15、成功用量 19 和完整重试边界，整轮应为 34。去掉显式重试边界或任一用量样本，结果应省略。比较 `cacheWriteTokens` 明确为 0、字段缺失、以及已知用量与声称总量相矛盾三种情形。 [Go 整轮投影](../../go/harness/turn_usage.go) · [TypeScript 整轮投影](../../ts/turn-usage.ts)
3. 在第四轮的 HTTP 请求挂起时，用任一语言的 CLI 查询同一个课程 SDK 会话，结果只有前三轮。放行并等待第四轮结束，再用另一端读回，结果新增第四轮。对夹具的末行再试一次，残行保留原样，追加换行后把该损坏行作为错误报告。 [Go 只读入口](../../go/cmd/dsh/sdk_usage.go) · [TypeScript 只读入口](../../ts/sdk-usage.ts)

课程 CLI 的用量结果与原版的客户端投影字段对齐。SDK 通知仍由原有事件组成，已有的单次用量和手动摘要用量可继续从原事件读取。 [运行时契约](../protocol.md)

用固定 SDK 客户端请求 Magpie 的 `kimi/k3.1-pro`，在回环读取上游 SSE 用量。四次真实 Messages 请求均收到 HTTP 200 和 `READY`。无重试的两轮分别记录 217 和 208 个 token，两种读者都与每轮自己的 SSE 逐字段一致。另外两轮各先遇到回环注入的 429 再连接实际模型。重试成功，整轮总量仍省略。探针转发时移除工具声明来单独核对模型请求的用量。

## 31. 会话累计用量与样本替换

```sh
npm run lesson -- 36
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" usage-session
```

原版的 `tokenUsageProjectionDefinition` 保留四个累计计数和最近一次有用量的尝试。收到同一步的更新时，先减去旧样本，再加新样本。`llm/retry` 只表示重试已安排，匹配的 `llm/retry-started` 才清空样本替换位置。原版 Web 会话统计和子代理目录读取这个投影。 [原版投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L111) · [原版会话统计](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/client/ui-chat/src/client/chat/StatsPills.tsx#L299)

1. 在固定发行包的 18 个检查点观察样本变更。先落一笔失败样本，再让最终消息给同一步提供更正。插入 `llm/retry` 和针对其他步骤的 `llm/retry-started`，继续更改原样本，它还是替换。然后为该步骤写匹配的 `llm/retry-started`，下一份样本从此累加。核对最终消息和流中最后一份用量的选择。 [共享事件夹具](../../tests/turn-usage-fixture.mjs)
2. 用回环 provider 挂起工具结果之后的第二次请求。原版和课程的会话累计已能读到第一笔的非缓存输入 7、输出 3、缓存读 2、缓存写 0。课程的 `usage <session>` 此时输出空数组。用 `usage --session <session>` 查四个已知计数，放行工具续步后再查询。 [Go 投影](../../go/harness/session_usage.go) · [TypeScript 投影](../../ts/session-usage.ts)
3. 下一轮先返回不带用量的 429，再成功。验证成功样本仍加入会话累计。再跑一轮带用量的拒答并关闭写者。用另一种语言恢复会话，读取累计应保持原值。发完最后一轮，双方查询的四个计数为 `47 / 21 / 4 / 0`。 [双端契约](../../tests/contract.mjs)

原版将投影状态按检查点持久化。课程每次查询从已写完整的时间线行重算，可在写者仍运行时使用。 [运行时契约](../protocol.md)

用固定 SDK 客户端请求 Magpie 的 `kimi/k3.1-pro`。Go 完成首轮并退出，TypeScript 恢复同一会话，遇到回环生成的 429 后续轮成功。两次真实 Messages 都返回 HTTP 200 和 `READY`。两种 CLI 各读回 `236 / 44 / 177 / 0`，与两条实际 SSE 的累计用量逐字段一致。首次 429 缺少用量，第二轮继续省略整轮总量，已结算的重试用量计入会话。转发时移除了工具声明，单独核对模型用量。

## 32. 上下文压力与压缩后的预测

```sh
npm run lesson -- 37
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" context-pressure
```

原版的 `contextPressure` 独立保留最新的提示用量和请求窗口。在助手消息进入历史前记下它所采用的表层估价。读数时，用最近一次提示用量加上表层相对基准的有符号变化。助手的文本、推理和工具调用会成为下一次请求的输入，因此应在估算中增长。 [原版压力投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/usage-projection.ts#L169)

1. 跟固定发行包和两个课程实现读同一段日志。模型报告提示用量 1050，回复入历史后预测为 1121。再追加一条用户消息，预测增至 1383。一个匹配的压缩替换把预测降到 787，最近报告值仍是 1050。请求事件不再提供窗口时，结果只少一个容量字段。 [共享事件夹具](../../tests/context-pressure-fixture.mjs)
2. 对照摘要或裁剪中记录的 `shadowedRange` 和紧随其后的替换范围。相同范围用替换内容的价格减去声明的旧价格。插入其他事件使声明过期，再读旧替换时预测保持原值。把相邻声明改为另一段范围，查询返回 `session_corrupt`。 [原版表层估价折叠](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/surface-projection.ts#L63) · [Go 投影](../../go/cmd/dsh/sdk_context_pressure.go) · [TypeScript 投影](../../ts/sdk-context-pressure.ts)
3. 用两轮带长历史的 SDK 请求进入 `/compact`，在被移除的历史里加一张带特殊字符文件名的图。核对 `shadowedTokenCount` 对原始附件结构及文本的估价。带卸载标记的原始图片在结构价格中省略该标记。摘要请求报告的独立用量不会改写最近一次普通请求的提示用量。关闭写者，换语言恢复，三项压力读数保持一致。再发一条普通请求，新的样本成为预测基准。 [原版结构估价](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/estimate.ts#L29) · [双端契约](../../tests/contract.mjs)

课程 CLI 查询时从完整日志行重算。这一投影用于观察会话占用。提前压缩对实际请求的路由估价见第 22 节。 [运行时契约](../protocol.md)

Magpie `kimi/k3.1-pro` 验收使用固定 SDK 客户端从 Go 开始，压缩后由 TypeScript 恢复。三次普通请求和一次摘要均返回 HTTP 200 及终止用量。压缩使预测值从 1210 降至 13，最近提示用量保持 1190。TypeScript 续跑后的两项值为 484 和 506。两种读者与固定发行包对同一份课程日志的投影一致。回环转发移除了工具调用字段，并将实际摘要的输出上限设为 4096。

## 33. 把上下文拆成三个计数

```sh
npm run lesson -- 38
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" context-pressure
```

排查时看失败子用例的前缀长度。例如 `repeated compaction 6` 和 `repeated compaction 6 pressure` 都读取前六条事件的副本。前者检查分类，后者检查压力估计。每次 CLI 读取后都核对日志原文，包括末行写到一半的情况。

在相同事件前缀调用 `usage --breakdown <session>`。原版 `contextBreakdown` 给出结构估价，三项分别是当前系统提示、最近一个请求头的工具定义、表层其余消息。更换路由使用的图片价格和模型报告的用量无需参与这三项估价。 [原版分类投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/breakdown-projection.ts#L144)

1. 加入系统提示 `head` 得到 5 个系统 token，追加 `abcd` 得到 9 个消息 token。改写系统首节点后，系统变成 9，消息仍是 9。接着用没有工具的请求头清空工具项。检查第二条请求头只修改工具价格，系统提示留在表层。
2. 追加中段系统提示和一条用户消息，系统与消息各有 18 个 token。让压缩声明覆盖表层顺序中的 `3、6、7`。事件 4 改写了更早的系统首节点，仍在这个范围外。声明写入时三项读数保持原值，摘要替换后变成系统 9、工具 0、消息 10。把紧随声明的替换改成另一段范围或系统节点，读者报告 `session_corrupt`。 [共享事件夹具](../../tests/context-breakdown-fixture.mjs)
3. 连续压缩两次。第一次把事件 6 的摘要插回历史前部。第二次从事件 6 覆盖到仍保留的事件 2，范围端点按表层位置排列。分类估价从 28 降到 21，上下文预测从 99 降到 92。把实现改成要求起点编号小于终点编号，两种 CLI 都会在第二次压缩声明处误报损坏。 [共享事件夹具](../../tests/context-breakdown-fixture.mjs)
4. 在固定发行包用图片与长文本运行一次 `/compact`。系统估价保持 16，工具估价保持 306，消息估价从 1486 降至 129。接着对照课程 CLI 读入事件、分类并累加的位置。 [Go 投影](../../go/cmd/dsh/sdk_context_breakdown.go) · [TypeScript 投影](../../ts/sdk-context-breakdown.ts)

折叠只保存当前活跃系统节点的价格、一个表层总量和最新工具价格。课程 CLI 在读取时重算完整日志。原版 Web 订阅和持久检查点属于独立的接入工作。

另用 Magpie `kimi/k3.1-pro` 运行两轮、摘要和跨语言续跑。四次实际请求均完成并报告用量。两种 CLI 和固定发行包在同一份课程日志上逐步一致。按系统、工具、消息顺序，压缩前为 `16 / 202 / 1562`，压缩后为 `16 / 202 / 376`，TypeScript 续跑后为 `16 / 202 / 485`。工具数字来自日志里的请求头。实际转发以纯文本模式运行，移除了工具调用字段。

另起一个固定发行包进程，直接通过同一 Magpie 路由做两次普通请求和一次摘要。三个请求均为 HTTP 200。原版自己的日志显示预测从 1210 降到 13，消息分类从 1556 降到 359，工具估价为 306。课程日志的工具估价为 202，说明原版与课程实际生成的请求头仍有差异。两次实验都把各自的实际消息发送给 Kimi，工具字段由同一个纯文本回环去除。

## 34. 从原始回复重建压缩基准

```sh
npm run lesson -- 39
(cd go && go test ./cmd/dsh -run '^TestRequestMeasurement$' -v)
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" context-pressure
```

1. 先看助手之前的两条用户消息 `abcd` 和 `late`。后一条在 `step/start` 之后才入表层，基准仍包含两条，共 18 token。原始流中的 `abcd` 估价 9，落盘内容 `abcdefghijklm` 估价 12。当前表层合计 30，比助手原始流计入的表层多 3。请求头一致且报告用量为 50 时，原版的测量结果为 53。把 `maxTokens` 换为 1024，读数回到 30。 [原版请求估价](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/token-meter/src/index.ts#L151)
2. 跟随 `block-end` 和分片组装。首个结束块固定内容，重复结束和迟到分片不会累加。只有分片时，按块编号收集文本、推理和工具参数。`max-tokens` 结算会把工具块排除在估价之外。对照六份夹具，核对正负差值、无结算用量及用量低于估价的情况。 [共享估价夹具](../../tests/request-measurement-fixture.json) · [原版块组装](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/assembler.ts#L43)
3. 运行会话到第一轮落盘后关机。测试只把该轮原始回复的流改短，保留正式助手回复及 provider 用量 2095。阈值是 2097。旧算法算 2095，直接提交下一条输入。新算法算 2098，先请求摘要，在 `compaction/end` 后进入 `step/start`。换另一种语言恢复，仍走同一顺序。未改写的对照组维持 2095，直接请求。 [Go 压缩入口](../../go/cmd/dsh/sdk_pressure.go) · [TypeScript 估价入口](../../ts/sdk-pressure.ts) · [双进程契约](../../tests/contract.mjs)

Magpie `kimi/k3.1-pro` 用真实回复复验。第一轮 SSE 用量为 2731。把测试会话的原始流缩成 `abcd` 后，原版计量服务对同一日志估价 2756，变化量为 25。阈值设为 2732，由 TypeScript 恢复 Go 会话。模型实际接到第一轮、自动摘要和恢复后的普通请求，三次均返回 HTTP 200 及终止用量。回环转发移除工具调用字段，并将摘要输出上限限制为 4096。

## 35. 默认工具目录与持久 Bash

```sh
npm run lesson -- 40
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-limits
```

1. 看第一条真实模型请求的 `tools` 以及 `request/header` 日志。原版默认发送 `bash`、`read_image`，两种 schema 都省略 `additionalProperties`。旧课程进程会发送两个额外的目录工具并且缺少 `bash`，新目录使结构估价从 202 变成 306。需要原目录和总价工具的 SDK 实验显式设 `DSH_PROFILE=default`。 [原版默认装配](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L144)
2. 第一次工具调用在会话自己的 Bash 里进入子目录并导出一个合成变量。第二轮读取同一状态，另一个会话读到独立的工作目录和变量。再执行退出码为 7 的子 shell。模型看到输出和退出码，消息 `is_error` 仍为 `false`。用 `test -t` 核对输入输出的真实 PTY，再让整个 shell 退出，下一次调用应创建新的 PTY。 [共享工具夹具](../../tests/persistent-bash-fixture.mjs)
3. 用 `persistent-bash` patch 把输出上限设为 8 个 UTF-16 代码单元。将一个 emoji 放在剪裁边界，核对输出保留完整代理对。给会超时的命令安排一段已打印的输出，核对超时信息、部分输出和下一次调用的环境重置。补丁省略描述时，原版和两端启用插件自带的短描述，工具估价由 306 变为 194。 [Go PTY](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript PTY](../../ts/sdk-bash.ts) · [原版工具结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L309)

Magpie `kimi/k3.1-pro` 实测覆盖固定发行包、Go 和 TypeScript。三个独立会话都由模型发起 `bash`，工具在本地返回固定合成标记和退出码 0，模型收到真实结果后回复 `READY`。共六次 HTTP 200。回环逐次检查工具名和预定命令，符合合成测试输入的模型调用才交给本地运行时。

## 36. 从终端数据到工具结果

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-output
npm run lesson -- 41
```

先用固定发行包 `0.2.3-alpha.3` 运行五条共享命令。读第二次 Messages 请求末尾的 `tool_result`，避免本地终端对回车和退格的渲染干扰观察。每条命令都确认退出码为 0 且 `is_error` 为 `false`。 [共享命令和预期](../../tests/persistent-bash-fixture.mjs)

| 用例 | 在模型请求里核对 |
| --- | --- |
| 打印 `OLD\rNEW` | `OLD` 和 `NEW` 各占一行。两端修复前得到 `OLDNEW`。 |
| 分两次写入 CR 和 LF | `FIRST` 与 `SECOND` 之间恰好只有一个换行。夹具暂时关闭 PTY 的输出换行转换。 |
| 拆开 CSI 颜色序列写入 | `beforeRED after`，颜色参数和转义字节被滤掉。 |
| 拆开 OSC 终止符，混合短转义、BEL 和退格 | `abc` 保留，`ABX\bC` 中的退格字节也保留。 |
| 写一个包含八万位数字的 OSC 标题 | 模型只收到 `startfinish` 和退出码，文本没有剪裁提示。 |

1. 打开原版 `TerminalSanitizer.push`，找到跨块的转义状态和回车暂存。再到终端会话的 `appendOutput` 看净化结果如何进入缓冲区。最后在 Bash 工具 `renderCaptured` 找到 UTF-16 的剪裁边界。 [原版终端净化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/sanitize.ts#L27) · [原版终端会话](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L500) · [原版工具结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L166)
2. 对照课程实现的命令边界与净化状态。分离命令包络以后，再对中间文本逐块净化。长 OSC 只需记住当前是否看到 ESC，留下的普通文本才会消耗捕获空间。分别用 Go 和 TypeScript 复跑上表，逐字比对整个工具结果。 [Go 捕获](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript 捕获](../../ts/sdk-bash.ts) · [双端契约](../../tests/contract.mjs)
3. 用 Magpie `kimi/k3.1-pro` 从实际 SDK 客户端复跑第一类用例。固定发行包和两端都由模型发起预定的合成 `printf`，随后将两行文本及退出码回传给模型。三个会话均回复 `READY`，共六次真实 HTTP 200。回环校验工具名与完整命令后才放行。

## 37. 长命令输出从哪里开始

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-scrollback
npm run lesson -- 42
```

每条命令有起止标记。先从终端回滚尾部找到结束位置，再向前找起点。如果起点留在较早的页里，就拼回那一页。最后才按 `maxOutputChars` 裁剪模型正文。固定版的回滚上限为 10,000 行和 4 MiB，单页上限为 1,000 行和 256 KiB。 [原版缓冲区](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L54) · [原版读页](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L434) · [原版工具提取](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L94)

| 动手 | 在下一次模型请求中验收 |
| --- | --- |
| 在 `EARLY` 与 `LATE` 间打印 9,990 行，再改成 10,020 行 | 较短的一次仍从 `EARLY` 开始。较长的一次从第 `24` 行开始，之前有开头丢失提示。两条结果正文都在 16,000 个 UTF-16 代码单元处裁剪。 |
| 同一行打印 50,000 个 `A` 和 250,000 个 `B`，再以同一输出执行 `exit 7` | 正常完成时保留的正文有 12,070 个 `A` 开头。直接退出时有 12,135 个 `A`，末尾显示 shell 退出和重置提示。 |
| 让 256 KiB 的页边界落在一个 emoji 的 UTF-8 编码中 | 正文从第一个完整的 `B` 开始，没有残留的损坏字符。 |
| 输出超过 4 MiB，再执行 `printf fresh` 与 `stty size` | 长输出起点丢失。下一条命令能从自己的起点取回 `fresh`。尺寸为 `40 160`。 |
| 打印 10,020 行后直接 `exit 7` | 回滚里的起点被淘汰，临时输出仍能取回 `EARLY`。模型同时看到截断和 shell 重置提示。 |

在 Go 和 TypeScript 分别找到终端读入、净化、缓冲区加入及淘汰的位置。比较字节剪裁如何跳过 UTF-8 续字节，再从尾部走一遍页。命令正常完成时读会话缓冲区。异常退出时先找起点，找不到才读当前命令的临时输出。共享夹具逐字比较短结果，用 SHA-256 比较长结果，并核查 `is_error` 与随后发出的模型请求。 [Go 终端](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript 终端](../../ts/sdk-bash.ts) · [共享夹具](../../tests/persistent-bash-fixture.mjs)

Magpie `kimi/k3.1-pro` 另对原版、Go 和 TypeScript 做实际模型往返。将工具文本上限临时设为 32，让模型执行同一条 10,020 行夹具。三方都从第 `24` 行返回并附上开头丢失提示，模型均回复 `READY`。共六次 HTTP 200。

## 38. 补丁怎样改变子进程

```sh
npm run lesson -- 43
for mode in terminal terminal-order terminal-one-line terminal-small-page terminal-invalid terminal-named terminal-missing; do
  npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" "persistent-bash-$mode"
done
```

先在回环请求中让模型发出 `stty size`，再给启动命令传 `--patch`。`terminal-bash.config` 驱动 PTY 的启动与读取，`persistent-bash.config` 驱动调用工具的后端选择和输出字符上限。沿同一会话的第二个模型请求读 `tool_result`，对照子进程状态、缓冲内容和模型最终收到的文本。 [原版解析与默认值](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L70) · [原版 PTY 启动](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L204) · [双端共享夹具](../../tests/persistent-bash-fixture.mjs)

1. 将 `shellPath` 指向测试目录里的 Bash 链接，在 `shellArgs` 中加入 `--posix`，把尺寸设为 `17 59`。通过 `$0` 和 `shopt -oq posix` 验收启动路径和模式。再检查 `TERM` 为 `dumb`、两个分页器为 `cat`。加第二个只包含 `cols: 71` 的补丁，观察尺寸成为 `40 71`，可执行文件和启动模式也恢复默认。 [Go 配置与启动](../../go/cmd/dsh/sdk_bash.go) · [TypeScript 配置](../../ts/sdk-model-catalog.ts) · [TypeScript 启动](../../ts/sdk-bash.ts)
2. 回滚设为 12 行、1 KiB，读页设为 256 字节。在 `EARLY` 与 `LATE` 间写 18 行，回传从第 `10` 行开始。分别打印长单行和超过 1 KiB 的输出，观察页中字节裁剪与会话起点淘汰如何给出不同提示。最短案例将回滚设为一行，第一次得到 `HELLO`，下一次仍能读到同一个 Bash 环境中的 `AGAIN`。两次都没有完成退出码。再把读页设为 64 字节，验收被裁短的结束标记和提示符片段。夹具只将随机 UUID 替换为固定占位。 [原版正常结束与片段回退](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L351)
3. 将终端后端命名为 `fixture-shell`。同时把 Bash 工具的 `backendType` 设成这个名字，实际 PTY 返回 `19 72`。省略工具补丁时，模型收到 `shell` 后端缺失和 `is_error: true`。再将读页上限设得大于缓冲上限，SDK 仍能完成 `initialize`，调用该工具才回填类似的后端错误。 [原版后端查找](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal/src/index.ts#L141) · [双端契约](../../tests/contract.mjs)

固定发行包、Go 和 TypeScript 另使用 Magpie `kimi/k3.1-pro` 复跑命名后端。真实模型发出 `stty size`，三方都向模型回填 `19 72` 及退出码 0。三个会话均回复 `READY`，共六次 HTTP 200。回环解析模型给出的调用并只放行夹具命令。

## 39. 终端怎样把查询回给程序

```sh
npm run lesson -- 44
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-protocol
```

在 `bash` 里启动一个读取原始标准输入的前台 Node 进程。它将查询代码的最后一个字节延后写出，再从同一个 PTY 逐字比较预期回包。先在旧实现看 `PROBE_MISSING`，再接入每个 PTY 独有的无界面终端。原版将原始输出交给模拟器，并在回包时调用终端的 `write`。净化器同时从原始输出生成工具正文。 [原版查询回送](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L280) · [原版输出分流](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L479) · [共享夹具](../../tests/persistent-bash-fixture.mjs)

1. 把光标设到第 3 行第 5 列，分别发标准与私有光标查询。前台程序接收 `ESC[3;5R` 与 `ESC[?3;5R`。再看设备状态、主设备属性和次设备属性三个回包。第二次模型请求只收到用例的 `PROBE_MATCH` 和退出码。
2. 把光标移到第 3 行第 160 列，写 `xy` 后查询，核对第 4 行第 2 列。写一个宽字符 `界` 后应移动两列，写 `xx` 再退格应退回一列。前台程序的回包验证使用屏幕坐标，工具正文仍保留相应文本及退格字节。 [Go 终端](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript 终端](../../ts/sdk-bash.ts)
3. 在一个会话开启 DEC 光标原点模式。下一次命令查询得到已开启，再在另一个会话查询得到默认关闭。Go 在读取循环解析原始数据，并将回包交给 PTY 写入队列。TypeScript 使用原版相同的 `@xterm/headless` 6.0.0，在解析缓冲数据并排队写回后完成捕获。Go 使用原生 xterm 移植版，该版本的模块最低要求为 Go 1.25。 [回包写入队列](#41-回包积压与-sdk-关闭) · [TypeScript 终端库版本](https://github.com/xtermjs/xterm.js/releases/tag/6.0.0) · [Go 模块要求](https://github.com/gitpod-io/xterm-go/blob/dae5128cb6b377a559b07d4a2d9eb1321f05e390/go.mod)

用 Magpie `kimi/k3.1-pro` 在固定原版、Go 和 TypeScript 分别跑设备状态查询。模型实际发起 Bash 调用，前台程序读回 `ESC[0n` 后才报告 `PROBE_MATCH`。三个会话的模型均在收到这段工具文本和退出码 0 后回复 `READY`。共六次 HTTP 200。

## 40. 超时后什么时候重置

```sh
npm run lesson -- 45
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-interrupt
```

先把 `persistent-bash` 的工具时限设为 1,200 毫秒。旧实现到期后从缓冲立即取出 `STARTED`，随后关闭 PTY。原版先通过终端向前台进程组送 `SIGINT`，活跃读取接着收进 `INTERRUPTED`、退出状态为 23 的命令结束标记和提示符。工具仍按超时回传，下一条命令会建立新 shell。 [原版中断](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L753) · [原版超时回传](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L352)

1. 在普通模式和原始模式各启动一次同样的前台程序。原始模式也应输出 `RAW_INTERRUPTED`，结束标记为 24。找到两端读取 PTY 前台组 ID 和发送 `SIGINT` 的位置。对照原版的 `signalForeground`，确认信号仍由 PTY 所属的前台组接收。 [原版发送位置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L196) · [Go 终端](../../go/cmd/dsh/sdk_bash_unix.go) · [TypeScript 终端](../../ts/sdk-bash.ts)
2. 分别让程序使用默认中断行为和在处理器返回后继续等待。前一种结果有状态 130，后一种先返回处理器写出的 `WAIT_INTERRUPTED`，输出静默后结束采集。再中断 Bash 自己的 `read`，应看到 `BUILTIN_STARTED` 和新的 `dsh> ` 提示符。将超时前设置的环境变量在下一条命令读回来，确认重置后的会话返回 `empty`。 [共享夹具](../../tests/persistent-bash-fixture.mjs)
3. 比较三方的完整工具文本。只规范化每次运行随机生成的命令 UUID，逐字检查中断输出、退出状态、提示符与超时说明。区分正常收尾的退出码与超时工具文本里采集到的退出标记，再对照 `is_error` 和第二次模型请求。 [双端契约](../../tests/contract.mjs)

用 Magpie `kimi/k3.1-pro` 在固定原版、Go 和 TypeScript 各触发真实的超时 Bash 调用。模型实际收到 `STARTED`、`INTERRUPTED`、状态为 23 的结束标记及超时说明，再回复 `READY`。共六次 HTTP 200。

## 41. 回包积压与 SDK 关闭

```sh
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-backpressure
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-shutdown
npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" persistent-bash-eof
npm run lesson -- 46
```

1. 让原始模式的前台程序打印 `PROTOCOL_BEFORE` 后写出 4,000 次 `ESC[5n`，等待且不读回包。工具时限为 1,200 毫秒。固定原版与 TypeScript 在超时正文中仍能读到状态 130 的命令结束标记及真实提示符 `dsh> `。修复前，Go 的 PTY 读取循环在同步写入回复时等输入缓冲，漏掉两行尾部。打开原版 `LocalShellSession` 的 `responseWrites` 和 `onTerminalData`，跟踪回包写入与输出采集使用的两条路径。 [原版回包队列](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L280) · [原版输出采集](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L479)
2. Go 用每个 PTY 的 FIFO 队列写入初始化指令、命令和模拟器回包。队列写入由单独的 goroutine 执行，读取循环继续净化输出并保存结束标记。关掉可轮询的 PTY 后等写入退出，再等子进程。TypeScript 的 `node-pty` 已有异步写入，继续沿用无界面终端的解析回调。三方从第二条模型请求比较原文，只替换随机 UUID。随后运行 `printf FRESH`，确认重置后可再次执行。 [Go 读写与关闭](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript PTY](../../ts/sdk-bash.ts)
3. 换成安装了 `SIGINT` 处理器的原始模式夹具。一见到 `synthetic-ready` 就发 SDK `shutdown`，再用独立进程重复 EOF 路径。关闭应答返回时，或 EOF 后进程退出时，检查 `synthetic-signal` 已写入。磁盘中应恰好有一次 `tool/result`，错误为 `ABORTED` 和 `AbortError`，关联原工具调用 ID 与事件序号。`turn/end` 为 `aborted`，模型只收到发起工具调用的第一次请求。比较 `server.shutdown` 如何在应答前等待 agent 释放，以及两端如何让取消后的尾部采集继续到提示符、静默或时限。 [原版 SDK 关闭](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L578) · [共享夹具](../../tests/persistent-bash-fixture.mjs) · [双端契约](../../tests/contract.mjs)

Magpie 的 `kimi/k3.1-pro` 在三个运行时各发起一次积压夹具。三方把 `PROTOCOL_BEFORE`、状态 130 的结束标记和超时正文逐字回填，模型均回复 `READY`，共六次 HTTP 200。另用同一路由分别跑三方的主动关闭，每个成功会话都在第一条模型请求后中断前台并验证磁盘事件。关闭实验的 EOF 路径使用回环夹具验证。

## 42. Bash 何时接收第一条命令

```sh
for scenario in exit silent prompt deadline output; do
  npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" "persistent-bash-startup-$scenario"
done
npm run lesson -- 47
```

固定版先运行 `LocalShellSession.initialize`。它创建一次空发送操作，用终端自己的时限等待就绪。`persistent-bash` 从调用开始计总时限，启动占用其中一部分。旧版 Go 和 TypeScript 刚打开 PTY 就写命令，此时遇到的退出和超时会按普通命令结算。 [原版 Bash 初始化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L313) · [原版工具总时限](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L303)

| 第一次启动的夹具 | 在第二次 Messages 请求中核对 |
| --- | --- |
| 直接 `exit 7` | `Error: PTY shell exited during startup`，`is_error: true`。SDK 事件的错误为 `TerminalError` 和 `STARTUP_EXITED`。 |
| 保持静默，终端启动时限先到 | `Error: PTY shell did not reach readiness before startup timeout`，事件错误为 `STARTUP_TIMEOUT`。 |
| 只写普通 `dsh> ` 后停住 | 仍为 `STARTUP_TIMEOUT`。正文里的提示符缺少 Bash 提示符函数生成的控制标记。 |
| 静默启动，工具总时限先到 | `Error: PERSISTENT_BASH_TIMEOUT after 1600ms`，`is_error: true`。SDK 工具消息没有结构化错误码。 |
| 写出 `BOOT`，等 2.8 秒才转为交互 Bash | 终端配置 250 毫秒静默窗口和 2 秒启动上限，经静默判定接受命令，最后回填 `SYNTHETIC_EXECUTED` 及退出码 0。 |

1. 找到 `OSC 133;D;` 控制标记的识别，以及之后的可见 `dsh> `。Go 和 TypeScript 的净化器保存跨块的控制标记与提示符进度。提示符到齐后，检查 PTY 的前台组属于启动的 shell。输出达到静默窗口也可就绪，无可见输出时继续等待。 [原版净化与标记](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/sanitize.ts#L38) · [原版就绪轮询](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L571)
2. 从 `waitForStartup` 跟到命令写入，比较两个时限谁先到。启动失败后关闭未就绪的 PTY，下一个调用使用同一会话重新启动。让每个夹具再执行 `printf SYNTHETIC_FRESH`，检验模型读到退出码 0。 [Go 启动](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript 启动](../../ts/sdk-bash.ts) · [夹具与断言](../../tests/persistent-bash-fixture.mjs)
3. 在工具结算中比较错误标志和错误码。终端自己的失败带 `TerminalError` 及代码。工具总时限在启动期间耗尽时仍回填 `is_error: true`，原版事件省略结构化错误。逐条对照两端 SDK 通知及模型请求。 [双端契约](../../tests/contract.mjs)

Magpie `kimi/k3.1-pro` 通过固定原版、Go 和 TypeScript 实际触发了第一次启动退出。三方模型均收到 `Error: PTY shell exited during startup` 和 `is_error: true`，随后回复 `STARTUP_MATCH`，共六次 HTTP 200。

### 排障实作　同一条退出命令为什么偶尔超时

先写下三个时刻。Go 在 `sdkBash.run` 创建工具的总截止时间，在 `sendDeadline` 取终端限时与总截止时间的较早值，在 `waitForPrompt` 观察进程退出、终端就绪或计时器到期。这三者谁先发生，决定了下一次模型请求里看到哪种错误。TypeScript 的入口是 `SDKPersistentBash.run` 和 `BashTerminal.waitForPrompt`。

拿一张纸把首次运行分成三段。第一段创建 PTY，第二段等待脚本真正运行并退出，第三段回收进程。仅仅测整条 `go test` 或 `node --test` 的耗时，分不出延迟出在哪里。

本机实验中，刚创建的脚本直接作为程序启动，比交给 `/bin/sh` 读取多花了几百毫秒。两种方式最后都运行同一条 `exit 7`。因此夹具改为传递脚本的绝对路径，脚本不需要执行权限。可以在仓库根目录单独复做检查。

```sh
node --test --test-name-pattern='chapter 47 (startup measures|.*startup-exit|.*does not rescan)' tests/contract.mjs
```

先确认进程退出 7、已经留下首次运行标记、甚至含空格的脚本路径也作为一个参数传递。接着检查两个 SDK 进程观察到 `STARTUP_EXITED`，用同一会话再发下一条命令能拿到 `SYNTHETIC_FRESH`。最后检查已退出且没有后代时，清理阶段不再为它重新扫描进程表。启动前的固定开销和退出后的多余扫描能影响不同的截止时间。[对照实验与证据边界](../IMPLEMENTATION.md#持久终端的启动退出)

## 43. Bash 何时完成进程清理

```sh
for scenario in grace kill shutdown orphan; do
  npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" "persistent-bash-dispose-$scenario"
done
npm run lesson -- 48
```

让自定义 shell 启动一个主动脱离终端的进程。两个程序收到 `SIGTERM` 时各自写入一份记录，并在 260 毫秒后写入完成标记。原版在清理时先处理子进程，再处理 shell，并在 shell 退出后检查已追踪的子进程。修复前，Go 关闭 PTY 后强制结束 shell，TypeScript 先发 `SIGHUP`，两个课程版本都没有向脱离终端的子进程发 `SIGTERM`。 [原版后代追踪](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L273) · [原版结束顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subprocess/subprocess-local/src/terminal.ts#L406)

| 夹具 | 可核对的结果 |
| --- | --- |
| 启动超时，宽限 650 毫秒 | 两个程序都收到 `SIGTERM`、完成处理并退出。模型收到 `STARTUP_TIMEOUT` 对应的错误文本。 |
| 启动超时，宽限 90 毫秒 | 两个程序都写出收到 `SIGTERM` 的记录。处理器尚未写出完成标记，两个进程在工具结果发给模型前均已退出。 |
| 正常启动，留一个带子进程的后台任务 | 工具成功返回 `SYNTHETIC_BACKGROUND`，随后 SDK `shutdown` 清理后台任务及其子进程。应答抵达时两者均已退出。 |
| shell 先以代码 7 自行退出 | 已被记录的脱离终端子进程收到 `SIGTERM` 并完成清理。模型看到 `STARTUP_EXITED` 对应的错误文本。 |

1. 从 PTY 启动的 shell 记录进程标识和启动时间。活动期间观察它的后代，清理前重新验证身份。Go 在 macOS 读取内核进程表，在 Linux 读取 `/proc`，Linux 支持 `pidfd` 时通过该描述符发信号。TypeScript 通过 macOS 的 `ps` 或 Linux 的 `/proc` 获取同类证据。 [Go 进程树](../../go/cmd/dsh/sdk_bash_processes_unix.go) · [TypeScript 进程树](../../ts/sdk-bash-processes.ts)
2. 跟踪 `disposeGraceMs` 的默认值 3,000 毫秒及补丁覆盖。对后代和 shell 依次发送 `SIGTERM`，仍在运行的进程在宽限后接收 `SIGKILL`。已经取得的进程身份在父进程退出后仍可用于核对退出。 [原版宽限配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L109) · [Go 终端关闭](../../go/cmd/dsh/sdk_bash_unix.go) · [TypeScript 终端关闭](../../ts/sdk-bash.ts)
3. 在回环服务收到工具结果时读取两份记录并核对进程状态。关闭用例在 SDK 返回应答时验收。三项启动用例再在原会话调用 `printf SYNTHETIC_FRESH`，核对新的 Bash 可以正常执行。 [共用夹具](../../tests/persistent-bash-fixture.mjs)

固定原版、Go 和 TypeScript 经 Magpie `kimi/k3.1-pro` 发起长宽限用例。每次都在转发工具结果给模型前确认父子进程已完成退出，模型均回复 `CLEANUP_MATCH`，共六次 HTTP 200。

## 44. 半截提示符如何影响就绪

```sh
for scenario in zero extended invalidated init-hold init-timeout invalid-handoff invalid-tail active-zero active-extended; do
  npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" "persistent-bash-readiness-$scenario"
done
npm run lesson -- 49
```

提示符的控制标记和可见文本可能分几次到达。原版先识别 `OSC 133;D;`，再检查随后收到的可见字节。只有仍然能补成 `dsh> ` 的前缀会延长等待。每次写入重建提示符证据。原版先等待 shell 启动，再把 `stty -echo; set +H` 当成单独一次发送，等这一步就绪后才写首条工具命令。 [原版提示符判定](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L571) · [原版初始化指令](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L271)

| 夹具 | 在下一次 Messages 请求中核对 |
| --- | --- |
| 分块写控制标记和 `ds`，尾部宽限为 0 | 夹具先收到 `stty -echo; set +H`，随后退出。工具结果为 `INIT_REJECTED`，本轮首条工具命令未执行。 |
| 同一前缀，尾部宽限为 1,000 毫秒 | 不提前写入，夹具转入交互 Bash 后执行工具命令。 |
| 改写为 `dsX`，尾部宽限仍为 1,000 毫秒 | 前缀失效，仍按普通静默上限发送初始化指令。夹具收到初始化后退出，回填 `INIT_REJECTED`。 |
| shell 到达提示符后接受初始化，再发出半截提示符 | 首条工具命令等初始化的提示符收尾。另让初始化一直等不到就绪，返回 `INIT_REJECTED`。 |
| 前台切换宽限，或非零尾部宽限，小于轮询间隔 | `NO_BACKEND`，没有启动夹具。 |
| 已执行的命令在自己的结束标记后输出半截提示符 | 两种宽限下工具正文一致。设为 1,000 毫秒时，模型收到工具结果前即可读取提示符函数的完成文件。 |

1. 在双端从原始 PTY 字节跟到净化和提示符证据。`pollIntervalMs` 决定轮询间隔。检测到控制标记时把 `handoffGraceMs` 加到静默上限，尾部仍是有效前缀时再加 `promptTailGraceMs`。完整提示符可走前台组精确判定。 [Go 终端](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript 终端](../../ts/sdk-bash.ts)
2. 核对工具总时限和每次终端发送的时限。shell 退出或初始化发送超时时回填 `INIT_REJECTED`，关闭该终端并允许同会话重新启动。用后续的 `printf SYNTHETIC_FRESH` 验证恢复。 [共用夹具](../../tests/persistent-bash-fixture.mjs) · [原版可用性配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L119)
3. 在回环服务收到工具结果时读取夹具记录。确认首次写入的是初始化指令，核对首条工具命令没有提前发出。运行中命令用完成文件证明宽限是否生效，SDK 事件和实际模型请求也要一起比对。 [双端契约](../../tests/contract.mjs) · [原版运行器](../../tests/official-sdk.mjs)

固定原版、Go 和 TypeScript 经 Magpie `kimi/k3.1-pro` 执行运行中命令的长宽限用例。三方均在完成文件写入后向模型转发工具结果，模型均回复 `PROMPT_MATCH`，共六次 HTTP 200。

## 45. 没有结束标记时如何回填

```sh
for scenario in exec interrupt repoll foreground scrollback; do
  npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" "persistent-bash-partial-$scenario"
done
npm run lesson -- 50
```

交互 shell 可以在没有命令结束标记的情况下重新等待输入。原版每次都先检查末页的结束标记，再看终端是否已经退出，最后看是否判定为 `stdin_read`。两端在第 49 阶段仍先等结束标记。这会把 `exec` 和 shell 自身收到 `SIGINT` 后重现的提示符漏掉，工具超时后重置会话。 [原版回填顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L340) · [原版提示符与前台组](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L574)

| 夹具 | 在下一次 Messages 请求中核对 |
| --- | --- |
| 打印 `BEFORE_EXEC` 后用 `exec` 替换 Bash | 回填 `BEFORE_EXEC\ndsh> `。下一次命令能读取此前导出的 `continued`。 |
| 打印 `BEFORE_SELF_INT`，向当前 Bash 发送 `SIGINT` | 回填 `BEFORE_SELF_INT\n\ndsh> `。下一次命令能读取此前导出的 `alive`。 |
| 显示普通 `dsh> ` 后静默 650 毫秒，最后用 `exec` 替换 Bash | 单次终端发送的时限为 350 毫秒。工具经过多轮重查后返回 `LATE` 和真正的提示符。 |
| 持有终端前台的子进程打印完整仿真提示符 | 子进程随后输出的 `CONTINUED` 和末页退出信息都在工具结果中。 |
| 把回滚缩到 12 行，输出 60 行后用 `exec` 替换 Bash | 当前命令的临时捕获取回 `EARLIEST` 和 60 行，结果保留剪裁提示。 |

1. 在 Go 和 TypeScript 的 `waitForPrompt` 返回处暂时记录 `stdin_read` 和 `inferred_idle`，把工具总时限和单次发送时限并列记录。命令开始后即可观察提示符。前台组确实属于 shell 且提示符完整时，可回填部分输出并保留 PTY。只有静默或单次发送超时，就先暂停 25 毫秒再用空发送重查。 [Go 命令轮询](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript 命令轮询](../../ts/sdk-bash.ts) · [原版空发送](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L322)
2. 对比正常完成和部分输出。末页有完整结束标记时按退出码回填。终端已退出时带上退出提示并清理。`stdin_read` 的部分输出沿用捕获缓冲和剪裁规则。用前台子进程的 `CONTINUED` 确认仿真提示符没有抢先结算。 [共用夹具](../../tests/persistent-bash-fixture.mjs) · [原版部分输出回退](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L111)

固定原版、Go 和 TypeScript 各通过 Magpie `kimi/k3.1-pro` 在同一会话执行两条命令。模型先确认 `BEFORE_EXEC` 的部分输出，随后再读取 `continued`。三方依次回复 `PARTIAL_MATCH` 和 `STATE_MATCH`，共十二次 HTTP 200。

## 46. 空发送怎样改变回填

```sh
for scenario in productive empty truncated output-limit; do
  npm run compare:official -- "$dsh_release_bin" "$dsh_release_node" "persistent-bash-send-buffer-$scenario"
done
npm run lesson -- 51
```

只提交一次 Bash 命令，中途静默时继续发空字符串观察。把终端回滚限制为 4 行，读取上限设为 256 字节。命令在几段输出后替换为一个以状态 7 退出的子进程，原命令的结束标记不会写出，开始标记也已从回滚淘汰。第 50 阶段的单一尾部缓冲会把前几轮的正文挤掉。原版为每次发送各建一个临时缓冲，再由工具组装回退文本。 [共用夹具](../../tests/persistent-bash-fixture.mjs) · [原版发送缓冲](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L158)

| 夹具 | 在模型收到的 `tool_result` 中核对 |
| --- | --- |
| 静默窗口 360 毫秒，输出间隔 570 毫秒 | 保留 `EARLIEST`、`MIDDLE` 和 `LATEST` 三段，包括每段的 100 位数字。 |
| 静默窗口 400 毫秒，两段输出间隔 1,100 毫秒 | 中间有无新增字节的发送，最终只保留 `LATEST` 和它的 100 位数字。 |
| 首段放入 300 位数字 | 首段只剩 255 个 `0` 加一个换行，下一段仍完整。 |
| 三段连续追加，`maxOutputChars` 设为 12 | 正文只剩 `EARLIEST\n000`。 |

1. 从 `appendOutput` 追踪净化文本。全局回滚持续写入；每次发送打开自己的字节缓冲。结算后和下一次发送前，仍读 PTY、更新回滚并解析结束标记。把发送编号和每轮保留字节数并排记录，就能区分这段空档与已经开始、却没有新输出的一轮。 [原版终端入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L538) · [Go 终端](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript 终端](../../ts/sdk-bash.ts)
2. 在 `settleSend` 核对回退文本和截断标记。非空结果追加，空结果用空视图替换。只要某轮或全局回滚发生过截断，这条命令的回退就保留截断状态。可以临时把追加改成覆盖再跑第一行夹具，验收它确实能够检出 `EARLIEST` 丢失。 [原版回退分支](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L338)
3. 在渲染入口先找回滚里的最后一个开始标记。找不到才读取组装后的回退，再移除匹配的结束标记、裁尾部换行并应用最终字符上限。单轮字节上限保留尾部，最终正文上限保留开头。对照剪裁说明和单独的 shell 状态行，确认工具结果能交代实际发生的退出。 [原版部分输出和渲染](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L111)

固定原版、Go 和 TypeScript 通过 Magpie `kimi/k3.1-pro` 重做三段均有新增输出的用例。先用 `exec` 换回交互 Bash，再复测表中的状态 7 退出。两轮三方发送给模型的结果都逐字一致，模型均回复 `BUFFER_MATCH`，共十二次 HTTP 200。

## 47. 模型提问怎样交给 SDK 宿主

```sh
DSH_TEST_HOST_QUESTIONS_BIN="$dsh_release_bin" DSH_TEST_HOST_QUESTIONS_NODE="$dsh_release_node" \
  node --test --test-name-pattern='^chapter 52 Original ' tests/contract.mjs
npm run lesson -- 52
```

第 51 阶段的 SDK 只读客户端发起的请求。固定原版支持同一条 stdio 连接反向调用客户端。这里用 `sdk-minimal` 加入两项原版插件，保留其他默认工具。工具是否注册由 profile 决定，宿主是否接答由初始化的 `capabilities.userQuestions` 决定。缺少宿主且已经注册工具时，模型会收到 `NO_PROVIDER`。 [原版 SDK 能力](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/types.ts#L17) · [共用契约](../../tests/contract.mjs)

```yaml
- insert:
    - id: user-questions
      name: '@deepseek-ai/dsh-user-questions'
    - id: tool-ask-user
      name: '@deepseek-ai/dsh-tool-ask-user'
```

1. 让模型调用 `ask_user_question`，为问题指定稳定的 `id: format` 并带上选项。宿主收到 `user-question/ask` 后依次检查帧 ID、参数中的 `requestId` 以及 `sessionId`。帧 ID 只用于找等待中的 RPC，`requestId` 对应取消通知，`format` 对应答案条目。模型的 `multi_select` 在宿主请求中写成 `multiSelect`。 [原版工具入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/tool-ask-user/src/index.ts#L99) · [Go 宿主提问](../../go/cmd/dsh/sdk_host_questions.go) · [TypeScript 宿主提问](../../ts/sdk-host-questions.ts)
2. 同时提交四个会话，再等待每个 `session/wait`。先回复最后一个问题，并故意发送一次未知 ID 和一次重复答复。对照请求的 `tool_use_id`，确认每次响应只结算一个对应的等待。读原版帧分发，找出没有 `method` 的回复如何交给等待表，等待会话期间输入循环为何仍然能读帧。 [原版帧分发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L207)
3. 对比四种宿主答复。选择 CSV 并提供自由文本时，模型收到 `{"answers":[{"id":"format","selected":["CSV"],"custom":"…"}]}`。明确拒答、问题 ID 不匹配及宿主响应错误分别得到 `ASK_CANCELLED`、`BAD_ANSWER`、`PROVIDER_ERROR`。再省略 `questions` 或把选项 `label` 改为数字。两次都在调宿主前回填 `INVALID_ARGS`，正文指出缺失字段或 `questions[0].options[0].label`。检查下一次模型请求的正文和 `is_error`，再检查 SDK 事件的错误类和代码。 [原版答复校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/user-questions.ts#L61) · [原版入参校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/json-schema.ts#L554)
4. 保持最后一个问题未回答后关闭 SDK。从输出读取 `user-question.cancelled`，用原先的 `requestId` 和 `sessionId` 找到它。确认模型端没有收到这个已取消问题的后续请求。再重启进程，省略宿主能力，观察工具回填 `NO_PROVIDER`。 [原版取消和关闭](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/user-questions.ts#L28)

用官方 TypeScript SDK 的 `onUserQuestion` 回调连接三种运行时，再通过 Magpie `kimi/k3.1-pro` 发起工具调用。回调给出合成的 CSV 选择和自定义文本，三方均把完整结果送回模型，最终回复 `HOST_MATCH`，共六次 HTTP 200。

## 48. 一次审批怎样放行工具

```sh
DSH_TEST_APPROVAL_BIN="$dsh_release_bin" DSH_TEST_APPROVAL_NODE="$dsh_release_node" \
  DSH_TEST_APPROVAL_HOOK="$dsh_claude_hook_module" \
  node --test --test-name-pattern='^chapter 53 Original ' tests/contract.mjs
npm run lesson -- 53
```

`dsh_claude_hook_module` 指向同版本 `@deepseek-ai/dsh-hooks-claude-code` 包的 `lib/index.js`。夹具在 `sdk-minimal` 中插入 `approval`、`bash-local` 和 `hooks-claude-code`，其中 `bash-local` 用来运行命令 hook。工具清单仍为 `bash` 和 `read_image`。原版通过 `tools/pre-execute` 接收 hook 决策。两端从 SDK 调度器已登记、参数已解码的调用进入对应的预执行检查。 [原版工具管线](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L264) · [共用夹具](../../tests/contract.mjs)

1. 在本地 hook 的 stdin 读出 `tool_use_id`、`tool_name`、`tool_input` 和 `cwd`。输出带有 `hookEventName: PreToolUse` 的询问决策。检查同一个 handler ID 出现在 `hook/invoked` 和 `hook/result`，并比较 hook 的工作目录与当前会话目录。 [原版 hook 分发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/experimental/hooks-claude-code/src/index.ts#L144)
2. 宿主收到 `approval/request` 后，先尝试用未知 RPC ID 批准，再用正确的 ID 作答。核对等待期间夹具文件还不存在。对照独立的审批 ID、RPC 帧 ID 和工具调用 ID，确认审计事件是 `tool/call → hook/invoked → hook/result → approval/asked → approval/decided → tool/result`。 [原版 SDK 转发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L180) · [Go 实现](../../go/cmd/dsh/sdk_approval.go) · [TypeScript 实现](../../ts/sdk-approval.ts)
3. 在同会话依次审批、拒绝、取消、送入非法许可值，再让 hook 直接拒绝。只有第一次调用写出文件。逐条检查 `APPROVAL_REJECTED`、`APPROVAL_CANCELLED`、`APPROVAL_UNAVAILABLE` 和 `HOOK_DENIED` 的文本、错误类和代码。最后分别关闭宿主能力和设置策略 `never`，检查无宿主帧时仍有本地结算与审计。 [原版审批服务](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-approval/src/index.ts#L243)
4. 保持最后一次审批未应答，关闭 SDK 并确认工具没有写入文件。逐份读取三种运行时的日志，比较 `unavailable` 与 `APPROVAL_UNAVAILABLE`。双端重开同一会话，确认宿主不会再次收到该审批。 [共用契约](../../tests/contract.mjs)

官方 SDK 经 Magpie `kimi/k3.1-pro` 连接三方，每种运行时执行一次批准和一次拒绝。批准后工具写入夹具文件，拒绝时模型收到原版的拒绝文本。六次均回复 `APPROVAL_MATCH`，合计十二次 HTTP 200。

## 49. 批准之后怎样验证参数

```sh
DSH_TEST_APPROVAL_BIN="$dsh_release_bin" DSH_TEST_APPROVAL_NODE="$dsh_release_node" \
  DSH_TEST_APPROVAL_HOOK="$dsh_claude_hook_module" \
  node --test --test-name-pattern='^chapter 54 Original ' tests/contract.mjs
npm run lesson -- 54
```

沿用第 53 阶段的真实 SDK 进程和 hook 夹具，依次给 Bash 传空对象、数字类型的 `command`、空命令、只有 U+FEFF 的命令，以及附带额外字段的正常命令。宿主每次都回复 `allowed-once`。检查参数原样到达 hook，随后比较原版和双端的回填。 [原版工具管线](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L258) · [原版持久 Bash 参数](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash-persistent/src/index.ts#L417)

| 输入 | 在模型侧和文件系统检查 |
| --- | --- |
| `{}` | 正文指出缺少 `command`，无工具副作用 |
| `{"command":7}` | 正文指出 `command` 必须为字符串，无工具副作用 |
| 空字符串或只有 U+FEFF | 正文指出命令必须非空，无工具副作用 |
| 有效命令和额外字段 | 只执行命令，测试文件出现，结果带退出码 0 |

原版先检查预执行决策，再进 Bash 的参数检查。把宿主应答改成 `rejected`，同样的输入会先回填审批拒绝。获批时，再核对前三类无效入参的 `tool/result` 元数据均只有 `name: ToolArgsError`、`code: INVALID_ARGS`，正文仍有可供模型修正的诊断。 [共用契约](../../tests/contract.mjs) · [Go Bash](../../go/cmd/dsh/sdk_bash.go) · [TypeScript Bash](../../ts/sdk-bash.ts)

为了让 Kimi 稳定发出额外字段，回环测试代理只在发给 Magpie 的测试 schema 中把 `lessonNote` 声明为必填。三种运行时自己的工具定义保持原版形状。 `kimi/k3.1-pro` 发出带额外字段的调用，三方均完成审批、执行和回填，模型回复 `ARGUMENT_MATCH`，共六次 HTTP 200。

## 50. 提问超时后怎样继续

```sh
DSH_TEST_HOST_QUESTIONS_BIN="$dsh_release_bin" DSH_TEST_HOST_QUESTIONS_NODE="$dsh_release_node" \
  node --test --test-name-pattern='^chapter 55 Original ' tests/contract.mjs
npm run lesson -- 55
```

沿用第 52 阶段的插件补丁，在 `tool-ask-user` 下增添 `config: { mode: timed, timeout: 1 }`。先用固定发行包跑同一份 stdio 夹具，再切换 Go 和 TypeScript。模型工具 schema 增加整数 `timeout`，描述中的默认秒数随配置变化。 [原版限时工具](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/tool-ask-user/src/timed.ts#L187) · [共用契约](../../tests/contract.mjs)

1. 给宿主同一份合成问题，立即回复 CSV。跟着 `tool/call` 中的模型调用 ID，在下一次 HTTP Messages 请求里找到对应的 `tool_result`，核对答案正文和 `is_error`。再让宿主等过一秒，核对 `user-question.cancelled` 与原 `requestId`、`sessionId` 一致。把答案发给已关闭的 RPC 等待，模型仍取得一次正常的 `pending` 结果，其中 `callId` 沿用模型最初的 ID。 [原版宿主转发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/user-questions.ts#L34) · [Go](../../go/cmd/dsh/sdk_host_questions.go) · [TypeScript](../../ts/sdk-host-questions.ts)
2. 把调用里的 `timeout` 改为 2，在过了一秒之后答复，仍能得到答案。把它改为 `-1`，同样在过了一秒之后答复。关掉宿主能力后再对照默认一秒和 `-1`，前者等到时限并回填 `pending`，后者立即回填 `NO_PROVIDER`。零秒、字符串秒数和重复问题 ID 均在发给宿主前回填 `INVALID_ARGS`。 [原版时限解析](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/tool-ask-user/src/timed.ts) · [原版等待](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-questions/src/index.ts#L260)
3. 将时限设为 20 秒，在工具已开始、答复尚未到达时关闭 SDK。对照有宿主与没有宿主的取消通知和错误正文。两条路径的磁盘记录都以 `UserQuestionError / ASK_ABORTED` 结束工具，`turn/end` 原因为 `aborted`。关机前模型尚未收到工具回填。 [原版关机取消](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/user-questions.ts#L29)

官方 TypeScript SDK 经本机 Magpie `kimi/k3.1-pro` 各跑一次及时答复和超时，三种运行时合计完成 6 个回合及 12 次 HTTP 200。模型分别校验了答案和 `pending` 回填。

另用回环模型在三种运行时各做一次重启。恢复不会主动请求模型或问宿主。随后发新提示，首个 Messages 请求带回重启前的原 `tool_result`，正文、错误标记和调用 ID 保持一致。

原版 GUI 还有两条入口。`attachWait` 允许当前回答界面接管前台等待，`UserQuestionService.answer` 在模型继续之后把答案作为带原调用 ID 的用户消息送入会话。这两条待对齐。SDK 已超时的 RPC 帧保持关闭。 [原版继续回答和接管等待](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-questions/src/index.ts#L182)

## 51. 恢复前怎样检查权限参数

```sh
DSH_TEST_RESUME_BIN="$dsh_release_bin" DSH_TEST_RESUME_NODE="$dsh_release_node" \
  node --test --test-name-pattern='^chapter 56 Original ' tests/contract.mjs
npm run lesson -- 56
```

1. 在默认 `sdk-minimal` 写一个合成会话，等待本轮结束，然后重启 SDK。初始化前分别发空对象和合法的 `sessionId`，原版先校验参数，在参数合法后才报未初始化。双端改用同一个顺序。 [原版路由入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L651)
2. 初始化后，同时发送拼错的 `permission_mode` 和类型错误的 `permissionMode`，原版先指出未知字段。去掉拼错的字段后，分别给 `permissionMode` 传空字符串、数字、布尔值、对象和 `null`。确认错误均指向非空字符串要求。 [Go 路由](../../go/cmd/dsh/sdk.go) · [TypeScript 路由](../../ts/sdk.ts)
3. 显式指定非空预设，分别指向有历史和没有历史的会话。默认组合都先报缺少权限预设服务。去掉权限参数，原会话可以恢复，模型请求仍只有创建历史时的那一次。再试在同一进程重复恢复，核对已打开错误。 [原版会话恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L441) · [共用契约](../../tests/contract.mjs)

原版在启用预设服务后还会先解析预设，再打开历史。用两个临时预设对照时，它会把预设名与两项执行设置分别落盘。切换时只补写发生变化的执行设置。原版实测切换了审批策略并保留已有的只读沙箱模式。双端本阶段已核对默认 SDK 的恢复参数，预设应用和沙箱执行待对齐。 [原版预设应用](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/permission-presets/src/index.ts#L470)

官方 SDK 经 Magpie `kimi/k3.1-pro` 跑过三种运行时。首次把一段合成文本写入会话。重启后先提交三个非法请求，再正常恢复并询问上一轮的文本。模型均能从历史读取，六次请求都是 HTTP 200。

## 52. 权限预设怎样约束 Bash 写入

```sh
DSH_TEST_PERMISSION_BIN="$dsh_release_bin" DSH_TEST_PERMISSION_NODE="$dsh_release_node" \
  DSH_TEST_PERMISSION_PLUGIN="$dsh_permission_presets_module" DSH_TEST_PERMISSION_BASH="$dsh_bash_sandbox_module" \
  node --test --test-name-pattern='^chapter 57 Original ' tests/contract.mjs
npm run lesson -- 57
```

将后两个环境变量指向固定发行包中 `dsh-permission-presets` 和 `dsh-bash-sandbox` 的 `lib/index.js`。实验使用 macOS，通过 SDK 插入 `bash-sandbox`、`approval` 和 `permission`。
**先判断相邻目录能不能作为对照。** 原版在 [`writableRoots`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/roots.ts#L94-L106) 里为 `workspace-write` 追加 `/tmp` 和系统临时目录，再由 [`seatbeltProfileArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox-local/src/profiles.ts#L53-L58) 写入 macOS 规则。沿[课程 Go](../../go/cmd/dsh/sdk_permissions.go) 和 [TypeScript](../../ts/sdk-permissions.ts) 找到两处临时目录授权。假如把整个测试家目录放在 `/tmp`，即便文件在工作区外，它还在允许写入的临时目录里。这种输入无法证明越界写入会被拦截。

[契约](../../tests/contract.mjs)先解析物理路径，再在用户主目录和构建目录之间选一个不属于上述临时目录的父目录。它在父目录中建立一次性工作区和相邻的写入目标。若手工隔离环境，请确保 `HOME` 或仓库至少有一处位于这两个临时目录之外。运行后检查文件是否真的出现。

1. 将默认预设设为 `fixture-read`，组合为 `read-only` 与 `ask`。新会话发一条 Bash 调用，尝试写工作区文件以及通过符号链接写相邻目录。两次写入都被拒绝，模型收到原样的命令输出及退出状态 1。关机后，从会话事件查出按顺序写入的 `permission/preset`、`sandbox/mode` 和 `approval/policy`。旧双端接到同一补丁会在 SDK 握手前退出。 [原版默认预设](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/permission-presets/src/index.ts#L501)
2. 重启并先请求不存在的预设，检查错误列出的可用项。随后用 `session/resume` 指定 `fixture-workspace`。在提示模型之前，检查两项设置已随预设写入。再次发相同形状的工具调用，工作区文件能写入，相邻目录的文件仍不存在。同一进程内打开另一个新会话，它仍使用只读预设。 [原版恢复时应用预设](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L708) · [Go](../../go/cmd/dsh/sdk_permissions.go) · [TypeScript](../../ts/sdk-permissions.ts)
3. 再重启一次，省略 `permissionMode` 恢复原会话。核对仍能写工作区且没有重复的预设事件。沿双端的 Bash 启动路径看文件约束何时生效。PTY 创建前把 shell 放到 `sandbox-exec` 内，文件写入由 macOS 判定，因此同一约束也作用于 Bash 内建命令及子进程。 [原版 PTY 启动](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L204) · [Go PTY](../../go/cmd/dsh/sdk_terminal.go) · [TypeScript PTY](../../ts/sdk-bash.ts)
4. 在没有权限插件的旧组合中只修改工作目录，然后启动新组合并显式恢复一个可写预设。三方都在首个模型请求前应用新设置。另对照只查过工作目录的会话。原版在重启后返回会话不存在。课程先前已经将这种会话的目录头持久化，两端继续支持恢复，并按显式预设执行。 [会话恢复契约](../../tests/contract.mjs)

本阶段验证恢复入口和 macOS 持久 Bash。原版 Linux、Windows 进程沙箱、活会话切换及其它沙箱执行入口继续对照。

官方 SDK 经 Magpie `kimi/k3.1-pro` 在三种运行时各执行一次只读写入和一次切换后的写入。模型读取 Bash 返回的标记，复述工作区内外的结果，共 12 次 HTTP 200。另在回环模型下把新预设的审批策略改为 `never`，保持沙箱模式不变。在两种跨语言恢复方向逐次核对宿主请求以及工具是否执行。

## 53. 活会话怎样切换权限预设

**先确认原版的依赖。** 固定的 DSH 快照在 [Cordis 清单](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/cordis/package.json)中使用 `4.2.0-alpha.2`。[emit](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/cordis/src/events.ts#L207-L210) 直接调用回调。用同版 DSH 发行包和 Cordis 4.2.1 重做第二步，错误号仍为 `-32603`，但消息变成了 `one or more listeners of event "internal/dispatch" failed`。换回固定依赖，具体拒绝原因重新出现。

如果本机原版安装解析到其他版本，可以临时指定固定的依赖。只做课程双端测试时跳过这一步。以下命令从 npm 安装到新目录，请在可信环境中执行。使用 Node.js 24.22.3 运行原版，课程测试仍可使用 Node.js 22.23.2。

```sh
cordis_test_dir="$(mktemp -d)"
npm install --prefix "$cordis_test_dir" --ignore-scripts --no-audit --no-fund --save-exact \
  @deepseek-ai/cordis@4.2.0-alpha.2 @deepseek-ai/cosmokit@1.10.0-alpha.2
export DSH_TEST_PERMISSION_CORDIS_ROOT="$cordis_test_dir/node_modules"
```

[预加载器](../../tests/official-cordis.mjs)只在下面两个权限阶段的原版子进程中替换 `@deepseek-ai/cordis` 的解析位置。它不改已安装的 CLI，不改变 Go 和 TS 的运行路径。复跑第 57 阶段时沿用上节命令。用完可执行 `unset DSH_TEST_PERMISSION_CORDIS_ROOT`。

```sh
DSH_TEST_PERMISSION_BIN="$dsh_release_bin" DSH_TEST_PERMISSION_NODE="$dsh_release_node" \
  DSH_TEST_PERMISSION_PLUGIN="$dsh_permission_presets_module" DSH_TEST_PERMISSION_BASH="$dsh_bash_sandbox_module" \
  DSH_TEST_PERMISSION_COMMANDS="$dsh_commands_module" \
  node --test --test-name-pattern='^chapter 58 Original ' tests/contract.mjs
npm run lesson -- 58
```

沿用第 57 阶段的 macOS 夹具。在补丁里再插入 `commands`，原版环境变量指向对应固定包的 `lib/index.js`。这次在同一个 SDK 进程内依次切换只读、工作区可写和关闭审批的预设。 [共享契约](../../tests/contract.mjs)

1. 把单独的 `/permission` 交给 `session/query`，再通过 `session/prompt` 发一条带预设名的文本。回环模型会看到两条原始输入。接下来用 `session/query` 发送未知预设与带图片的命令。两条都产生带命令 ID 的错误回执，在回执前发出同 ID 的 `session.query.completed`，模型请求数保持不变。 [原版命令分派](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-input.ts#L14) · [Go SDK 入口](../../go/cmd/dsh/sdk_session.go) · [TypeScript SDK 入口](../../ts/sdk.ts)
2. 让首个模型请求停在返回 Bash 调用之前。此时通过 `/权限` 和全角空格切到工作区可写，再放行模型。Bash 创建时读取刚生效的模式，夹具文件确实写出。PTY 仍在时尝试切回只读，原版先记录预设身份，再返回 `-32603`。这次只有 `command/done` 日志，没有查询完成通知，原沙箱模式保持生效。 [原版 PTY 的模式检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L37) · [Go 权限命令](../../go/cmd/dsh/sdk_permissions.go) · [TypeScript 权限命令](../../ts/sdk.ts)
3. 保持沙箱不变，把审批切到 `never`，再重复同一个命令。按同一个消息 ID 追踪 `agent/inbox/spliced` 与 `user/message`，确认 `source.kind` 为 `user-approval`，并且审批提示在下一次模型请求中只出现一次。让 Bash 退出后再次切回只读，直接关机。重启后的 Bash 写入仍被拒绝，关机前尚未入模的提示不会补发。 [原版审批变更通知](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-approval/src/index.ts#L207)

官方 SDK 经本机 Magpie `kimi/k3.1-pro` 在三方实测。第一轮在切换沙箱后让模型调用 Bash 写夹具，第二轮切换审批后核对模型收到一条新提示。共完成 6 个模型回合和 9 次 HTTP 200。

将正常关机换成强杀时，先等尚未入模的提示写入队列日志。强杀并恢复会话后发一条新提示，三方的下一笔请求都读取一次原提示。原版收到命令回执时，追加日志可能尚未写完。

## 54. 目标怎样自动推进及恢复

同一条 SDK 查询可以先返回命令回执，再经过多个自动回合给出最终答复。上一阶段的权限命令在变更后即可结束。目标命令还要记录目标、让调度器从该目标派生回合，并把后续模型回复关联回最初的查询。固定原版及双端共用一组进程和 HTTP 断言。 [共享契约](../../tests/contract.mjs)

```sh
npm run lesson -- 59
```

1. 在补丁中启用 `commands`、`goal`、`command-goal` 和 `tool-goal`，把 `defaultMaxGoalRounds` 设为 2。暂时不装 `goal-round-driver`。发 `/goal Finish the restored fixture.` 再暂停、编辑和恢复。每个成功变更追加一条 `goal/change`，目标 ID 保持一致且修订号递增。最后的命令回执显示 `armed`，没有 HTTP 请求，因为调度器尚未启用。对照原版 `executeGoalCommand` 与双端各自的命令入口。 [原版命令](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/command-goal/src/index.ts#L126) · [Go 目标状态和命令](../../go/cmd/dsh/sdk_goal.go) · [TypeScript 目标状态和命令](../../ts/sdk-goal.ts)
2. 关闭进程，加上 `goal-round-driver`，再用 `session/resume` 打开旧会话。用 `/goal` 查询，应读到 `active` 与 `disarmed` 并且模型请求仍为零。原版 `drive` 在等待持久化后再次检查当前授权。课程双端从各自的持久化队列执行同一检查，恢复时默认收回进程内授权。 [原版驱动](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/goal-round-driver/src/index.ts#L144) · [Go 恢复](../../go/cmd/dsh/sdk_recover.go) · [TypeScript 恢复](../../ts/sdk-recover.ts)
3. 发送 `/goal resume`。先看 SDK 回执，再按 `turn/start`、`user/message`、`request/header` 和 HTTP 请求的顺序读日志。以 `user/message.source.round` 统计实际进入首步骤的回合，工具续轮不增加该值。首个目标回合的请求头是 `initial` 并带 `startsSeries: true`，第二个回合用 `reason: series`。另用 `/目标 Verify the two-round fixture.` 开一个会话。两个会话均只发两次模型请求，达到上限后追加 `round-limit` 变更，查询以 `error` 结算并带回最后一轮正文。 [原版请求序列](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L647) · [Go 调度入口](../../go/cmd/dsh/sdk_session.go) · [TypeScript 调度入口](../../ts/sdk.ts)
4. 新建完成夹具，让模型先调用 `get_goal`，拿到目标 ID、修订号 1 和轮次 1。第一次 `update_goal` 传修订号 2，下一份 HTTP 请求必须携带 `is_error: true` 和 `stale goal ref`。第二次传原引用，返回 `complete`、修订号 2 和 `disarmed`。查看工具结果之后的 `<goal_complete>`，以及 SDK 查询最终收到的 `COMPLETED_4`。全程一轮、四次模型请求。最后执行 `/goal clear`，再读状态。 [原版工具执行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/tool-goal/src/index.ts#L236) · [Go 目标工具](../../go/cmd/dsh/sdk_goal_tools.go) · [TypeScript 目标工具](../../ts/sdk-goal.ts)
5. 将已经完成和到达上限的两个会话交给另一种语言。通过 `session/resume` 取回 `complete / 1` 和 `blocked / 2`，恢复与只读查询期间 HTTP 请求数保持不变。固定发行包使用自己的持久格式自重启，再做同样的状态检查和清除。

| 观察点 | 固定原版、Go 和 TypeScript 的实测结果 |
| --- | --- |
| 重启后只打开旧会话 | `active / disarmed`，0 次 HTTP |
| 显式恢复或新建两轮目标 | 两条带同一目标 ID 的 `user/message`，最后为 `blocked / round-limit` |
| 过期修订号后重试 | 首次拒绝，正确修订号提交后才进入完成 |
| Magpie `kimi/k3.1-pro` 实测 | 三方各在一个自动回合用真实模型读取引用、更新目标和生成算术收尾，合计 9 次 HTTP 200 |

课程将目标事件折叠到自己的持久化时间线，原版使用插件事件与 agent 生命周期。该实验使用独立进程并通过 SDK 及回环模型比对可见行为。运行中的多方抢占、目标附件、工具权限细节、系统提示片段和派生会话继承仍需独立对照。

## 55. 目标被清除或暂停时怎样结算查询

第 59 阶段用一个会话运行一个目标到底。在同一个会话里清除旧目标并立即新建时，命令回执、已发出的模型请求和自动调度各有自己的结束时间。先把模型请求挂起，再分别观察它们。 [共享契约](../../tests/contract.mjs)

```sh
npm run lesson -- 60
```

1. 用 `/goal Old fixture` 获得查询 ID，等回环服务收到第一轮请求。保持该请求挂起，依次发送 `/goal clear` 和 `/goal Replacement fixture`。清除回执返回后，旧 HTTP 连接仍打开。此时新旧命令都有独立的 `commandId`，目标变更也已有两个不同的 ID。 [原版命令分发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L390)
2. 给旧请求返回 `OLD_FINAL`。在释放新目标的模型回复前就要收到旧查询的完成通知。该通知是 `aborted`，正文为 `OLD_FINAL`，并引用旧 `commandId`。改成每个会话只记一个当前状态，会把旧查询误归给替换后的目标。按查询保存首次观察到的终态，等已在运行的回合收尾后再结算。 [原版 QueryActivity](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L46) · [Go 目标查询](../../go/cmd/dsh/sdk_goal.go) · [TypeScript 目标查询](../../ts/sdk-goal.ts)
3. 新请求发出 `NEW_PARTIAL` 并以 `max_tokens` 停止。新查询自己的通知返回 `error` 和这段正文。再读目标，仍是 `active / disarmed`，轮次为 1/2。旧查询的 `aborted` 与新查询的输出上限分别来自两个目标生命周期。 [原版输出上限与撤权](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/goal-round-driver/src/index.ts#L345)
4. 换独立会话，用 `/goal pause` 停掉挂起的请求。原版和双端都检测到 HTTP 连接被取消。目标状态落为 `paused`，`turn/end` 给出 `aborted` 且原因为 `user`，原查询返回空正文。对照调度器给运行中的回合传递取消的位置。 [原版主动暂停](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/goal-round-driver/src/index.ts#L289) · [Go 回合循环](../../go/cmd/dsh/sdk_session.go) · [TypeScript 回合循环](../../ts/sdk.ts)

两端先前在 `clear` 后提前取消旧连接，导致第一步失败。该实验验证命令接收、模型连接状态、目标快照和完成通知的实际顺序。下一阶段单独从模型工具进入，检查调用者权限与阻塞门槛。图片附件、fork 和子代理仍需各自的原版证据。 [目标工具权限](#56-目标工具怎样区分人的指令与自动回合)

用固定版 SDK 客户端把目标请求送到 Magpie `kimi/k3.1-pro`，设置 16 个输出 token。三方各收到一次 HTTP 200 与 `max_tokens`，查询均以 `error` 结束，目标保持 `active / disarmed` 和 1/2 轮。这个模型实测覆盖输出上限，暂停与替换沿用回环服务控制时序。

## 56. 目标工具怎样区分人的指令与自动回合

第 60 阶段的暂停由 SDK 宿主发起。自动回合也能调用 `update_goal`，但它携带的是入模时记录的目标身份。先检查该调用是否有权执行变更，再判断它提交的引用是否过期。 [原版权限](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/tool-goal/src/authority.ts#L62)

```sh
npm run lesson -- 61
```

1. 将目标上限设为三轮，阻塞门槛设为两轮。打开 SDK 查询并在第一轮调用 `get_goal`。从返回值取得真实 ID 和当前修订号。用 `user/message.source` 自查此轮来源，记录实际入模的轮次。
2. 保留目标 ID，把修订号加 1，再请求 `update_goal action=pause`。三方都优先回填 `GOAL_TOOL_AUTHORITY_REQUIRED`，正文指出需要顶层直接人类操作。先按请求的修订号看状态会得到 `GOAL_STALE_REVISION`。回到第 59 阶段比较，同样加 1，但请求的是已获授权的 `complete`，这时才返回过期引用错误。 [原版工具执行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/tool-goal/src/index.ts#L253)
3. 第一轮用正确引用请求 `blocked` 并提供固定理由，读取 `GOAL_TOOL_BLOCK_THRESHOLD`。该回合仍能正常结束，目标没有新修订。第二轮重试相同操作，原因以 `model-reported` 写入，返回的状态变为 `blocked / disarmed`，修订号只增加一次。 [Go 权限与门槛](../../go/cmd/dsh/sdk_goal_tools.go) · [TypeScript 权限与门槛](../../ts/sdk-goal.ts)
4. 读取第二轮最后一次请求。工具结果旁出现 `<goal_blocked>` 提示，模型返回 `BLOCKED_AT_SECOND`，旧查询以 `error` 和该正文结算。对照第 59 阶段的自动回合上限，模型主动报告具体阻塞发生在 2/3 轮，调度器发出的上限事件则需要耗尽轮次。 [共享契约](../../tests/contract.mjs)

原版还在系统提示中注册带门槛的 `tool:goal` 片段。第 62 阶段单独验它的记录、更新和压缩重建。父子 agent 调用方和 fork 会话需要独立验收。 [目标提示实验](#57-目标提示怎样跨重启更新)

## 57. 目标提示怎样跨重启更新

第 61 阶段的工具已按轮次拒绝过早申报，模型却收不到部署设置的门槛。把 `blockedAfterConsecutiveRounds` 设为 2，先让 Flash 接收规则，再把同一个会话交给另一端，以门槛 4 续跑。对照模型实际收到的请求和已经落盘的指令。 [共享契约](../../tests/contract.mjs)

```sh
npm run lesson -- 62
```

固定发行包运行同一契约时，用 `DSH_TEST_GOAL_BIN` 指定原版 CLI，`DSH_TEST_GOAL_NODE` 指定运行它的 Node。`DSH_TEST_GOAL_PLUGINS` 是目标插件到已安装入口文件的 JSON 映射，此实验还用到 `command-compact`。设置后运行 `node --test --test-name-pattern='^chapter 62 Original ' tests/contract.mjs`。

1. 原版在 `tool-goal.apply` 注册 `tool:goal`，系统提示组装按顺序排在部署提示之后。第一次模型请求前，检查 `system/message.source.sections`。两个片段的 `contentIndex` 分别指向部署正文与目标正文，目标片段的 `order` 是 2400。课程 Go 与 TypeScript 的准入函数遍历当次配置，并在用户输入同批次提交系统事件。 [原版工具注册](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/tool-goal/src/index.ts#L186) · [Go 片段准入](../../go/cmd/dsh/sdk_system_prompt.go) · [TypeScript 片段准入](../../ts/sdk-system-prompt.ts)
2. 关闭并恢复会话，比较新旧门槛。打开会话时模型请求数不变，下一条提示才把替换说明及门槛 4 写进时间线。查 `noticeIndex: [0]` 和 `contentIndex: 1` 对应的正文。用 Flash 确认顶层仍带门槛 2，替换说明和门槛 4 随历史送出。改用 V4 Pro，顶层依次出现初始提示和替换片段。 [原版消息序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts)
3. 在新进程省略目标工具插件。发送下一条提示，验证工具声明已移除，历史提示仍可见，事件流没有新增系统记录。以门槛 4 装回，系统提示也不追加重复事件。再以门槛 2 回到 Flash，检查三个目标工具在基础目录后带 `defer_loading`，并由历史中的 `tool_addition` 在新替换片段之前激活。任一端定义 `get_goal` 时若多写 `required: []`，换进程会识别成 schema 变更并重新声明工具。 [原版工具声明投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts#L309)
4. 在有长输入的同一会话执行 `/compact`，核对摘要请求仍带初始系统提示。重启时省略目标工具，发新提示后检查 `source.reset: true` 与只保留部署片段的请求。对比第三步的普通恢复，找出压缩重建怎样替换原首节点并清除旧更新。课程交替使用 Go 和 TypeScript 恢复同一日志，固定发行包使用自身存储重启。
5. 经固定版 SDK 接到 Magpie 的 `kimi/k3.1-pro`。用一个只询问当前门槛的合成提示分别跑首次与换进程后两次。三方都先回答 `2`、再回答 `4`，实际收到六次 HTTP 200。Flash 的历史位置与压缩使用可控回环服务验证。

原版通过注册来源处理活进程卸载，还支持配置工具排序。这里复现了 SDK 固定组合的默认排序、跨进程配置改变和压缩重建。活进程卸载与 `toolOrder` 仍待对照。

## 58. 目标附件怎样影响查询结算

目标编辑可以同时变更目标文本和安排一条待模型处理的输入。原版通过命令调用期间发生的入队事件追踪这条输入。课程双端将该输入的消息 ID 留在查询观察器内，等它结算后使用模型回合的结果。 [原版输入观察](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L96)

```sh
npm run lesson -- 63
```

1. 用 `/goal Initial fixture objective` 建一个目标，保持自动回合驱动未启用。对同一会话发送 `/goal edit Revised fixture objective` 和一张合成 PNG。命令先返回 `Goal updated`。按返回的 `commandId` 查完成通知，同时在回环服务挂起模型请求。此时没有这条查询的完成通知。 [共享契约](../../tests/contract.mjs)
2. 查 `user/message` 中的持久输入。先看到图片附件引用，再看到固定引用说明，`source.kind` 为 `user`。回环 HTTP 请求中也能找到这条引用说明。目标文本持久化在目标事件中，附件由会话输入管理。 [原版附件提交](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/goal/command-goal/src/index.ts#L115)
3. 放行回环回复 `ATTACHMENT_SETTLED`。用原命令 ID 获取 `completed` 状态和这段正文。对照双端的 `turn/end`，检查在哪个位置标记输入已结算。然后换一个会话，对同样的附件请求返回 HTTP 400。完成通知变为 `error`，正文为空，再用 `/goal` 仍能读到已保存的新目标。 [Go 命令与观察器](../../go/cmd/dsh/sdk_goal.go) · [TypeScript 命令入口](../../ts/sdk.ts) · [TypeScript 查询观察器](../../ts/sdk-goal.ts)
4. 最后试 `/goal pause` 并附同一图片。回执给出附件只允许用于目标正文的错误。两组编辑各发了一次回环模型请求，暂停附件没有追加请求。

原版和课程都将修改目标与模型执行分开提交。该实验覆盖先回执再结算、正常回复、模型错误和控制命令拒收附件。

Magpie 实测给三方配置同一个收图确认提示。回环代理核对 Messages 请求中含内联图片，再转发至 `kimi/k3.1-pro`。三方各收到一次 HTTP 200，模型答复 `IMAGE_RECEIVED` 与原查询完成通知的正文一致。Files 路由由回环服务返回 404，实际图片发送走 Messages 内联。

## 59. 计划模式何时进入下一步

第 58 阶段的权限预设能改变终端约束和审批规则。本次把 `/计划` 发给空闲会话，再把同一个命令插进挂起的模型请求。分开记录命令回执、持久模式和下一次请求的系统提示，确定各自在哪一步变化。 [共享契约](../../tests/contract.mjs)

```sh
npm run lesson -- 64
```

1. 以 `--profile sdk-minimal` 启动进程，在补丁中装入 `commands`、`plan-mode`。在 `plan-mode.config.section` 填入合成规则 `Outline the synthetic change before editing.`。先发普通提示，确认回环请求不带 `exit_plan_mode` 或计划片段。然后查询 `/计划`，找到早于回执的 `plan/mode {active: true}`，HTTP 请求总数仍是 1。原版的 `PlanModeController.set` 先查 `hasOpenTurn`，空闲才直接追加。两端在各自会话的串行区作同样判断。 [原版即时提交](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L479) · [Go 模式状态](../../go/cmd/dsh/sdk_plan.go) · [TypeScript 模式状态](../../ts/sdk-plan.ts)
2. 发下一条普通输入，在 `system/message.source.sections` 找 `plan:policy` 和 `plan:status`，按 `contentIndex` 到内容里找部署规则和活动状态。再到 HTTP 请求确认两段文字、用户切换提示与工具声明。换语言恢复会话，发一条新输入，核对活动状态继续生效且没有再追加 `plan/mode`。恢复同时折叠当前的 `active` 和曾经进入过的状态。 [原版系统片段与工具作用域](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L201) · [Go 步骤组装](../../go/cmd/dsh/sdk_directory.go) · [TypeScript 步骤组装](../../ts/sdk.ts)
3. 用 `/plan off` 提交 `false`，随后发一条新提示。请求仍能看到部署规则和退出工具，`plan:status` 更新为 `Plan mode is inactive. The plan-mode instructions no longer apply.`，历史中没有通用替换说明。接着把 PNG 附到 `/plan off`，应收到命令错误，模式事件数和请求数不变。 [原版模式命令](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L276)
4. 新开会话，挂起第一条模型请求。此时发裸 `/plan`，回执表示从下一步生效。放行 HTTP 响应后检查此回合只有原请求，日志尚无新的模式事件。发后续普通提示，才看到 `true` 及活动提示。再新开会话重复挂起，改发 `/plan inspect the synthetic attachment` 加合成图片。释放第一条响应后，检查第 1 回合第 2 步已经出现普通用户消息，内容顺序是图片、文本。第二份回环请求看到新计划文本和模式，命令关联的查询到这时才结算。 [原版步骤监听](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L237)
5. 固定发行包运行时，`DSH_TEST_GOAL_BIN` 和 `DSH_TEST_GOAL_NODE` 指向原版 CLI 和 Node，`DSH_TEST_GOAL_PLUGINS` 需包含 `commands`、`user-questions`、`plan-mode` 的入口映射。用 `node --test --test-name-pattern='^chapter 64 Original ' tests/contract.mjs` 复跑。本阶段从忙时同一回合继续和重启后的模式入手。空闲命令的队列和认领顺序在第 68 阶段单独对照。 [空闲计划输入实验](#63-空闲计划怎样唤醒并认领输入)

## 60. 计划评审怎样决定回合走向

第 64 阶段可以用命令打开计划模式。本次从模型调用 `exit_plan_mode` 开始，暂停在 SDK 宿主等答复的位置。对照批准、带反馈拒绝、关闭评审这三条路径，从模型输入、宿主交互回到会话日志。 [原版工具执行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L330)

```sh
npm run lesson -- 65
```

1. 在第 64 阶段的补丁中再装入 `user-questions`。初始化 SDK 时声明 `capabilities.userQuestions`。用 `/plan Review fixture approve` 启动一轮，从回环模型返回 `exit_plan_mode` 和以 `# Synthetic plan` 开头的 Markdown。宿主收到 `user-question/ask` 后检查 `detail`、批准标签、两条选项和 `intent.callId`。暂不回答，确认工具还没结算，原命令的 `commandId` 也找不到完成通知。 [原版 SDK 宿主转发](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/user-questions.ts#L23) · [Go 评审工具](../../go/cmd/dsh/sdk_plan.go) · [TypeScript 评审工具](../../ts/sdk-plan.ts)
2. 用原问题 ID 回 `selected: ["Approve"]`，不加自由文本。记录 `tool/result`、下一步的 `plan/mode {active: false}` 和下一条 HTTP 请求的顺序。后续报文有批准结果和非活动状态，未追加人工切换提示。给下一次请求返回 `AFTER_REVIEW`，原查询再以 `completed` 结算。选项只改变计划模式，本实验没有沙箱或审批模式事件。 [原版批准选择](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L389)
3. 换一个会话，回 `Keep planning` 并在 `custom` 填 `Review the second step.`。检查工具事件报 `PLAN_REVISION_REQUESTED`、下一请求带原反馈、已持久化的模式仍是 `true`。工具失败已写入历史，模型返回正文后查询正常完成。 [共享契约](../../tests/contract.mjs)
4. 再换会话，宿主回 `{cancelled: true}`。成功的工具结果说明关闭评审，随后结束回合，最终答复为空，没有第三条模型请求。两端旧日志校验要求成功回合以助手消息收尾，因而把这条路径报成 `session_corrupt`。修复后工具轮可用有序、关联调用 ID 的结果批次收尾。交由另一端恢复后发一条普通提示，仍处于计划模式，已完成的评审不会再向宿主弹出。 [原版关闭评审](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L375) · [Go 日志校验](../../go/harness/store.go) · [TypeScript 日志校验](../../ts/store.ts)
5. 用固定版 SDK 客户端分别启动原版、Go 和 TypeScript，将请求经 Magpie 转给 `kimi/k3.1-pro`。三方的第一条请求都由模型发出唯一的评审工具调用，宿主验证 Markdown 后批准。第二条请求带批准结果与退出指令，三方都返回 `PLAN_REVIEWED` 且查询结算为 `completed`，共收到 6 次 HTTP 200。修改与关闭分支由回环夹具控制答复时序。

课程复用了宿主提问通道和已入模工具批次。原版还提供客户端的评审卡片和插件热重载期间的评审中断，当前阶段的证据覆盖 SDK 消息、模型请求和持久状态。

## 61. 关闭评审后怎样处理已排队的输入

上一阶段关闭计划评审时，下一步队列为空。现在保持评审请求打开，再发一条带正文的 `/plan`，检查工具请求停止生成时，有哪些输入已经被宿主接纳。 [原版回合循环](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L314)

```sh
npm run lesson -- 66
```

1. 复用第 65 阶段的评审补丁和宿主能力。先发一条种子消息，再发 `/plan Start the review.`。收到 `user-question/ask` 时暂不答，发第二条 `/plan Continue with a different synthetic plan.`。第二条命令已经回执，事件中多了一条 `next-step` 输入，HTTP 请求仍只有种子和第一次评审两份。 [原版入队](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L181) · [共享契约](../../tests/contract.mjs)
2. 把评审回复设为 `{cancelled: true}`。原版先提交同样的成功工具结果，再检查 `inbox.nextStep`，因此会在第 2 回合第 2 步消费新的用户输入。回环服务收到第三份请求，带原关闭评审结果与新文字。计划模式仍为活动，整个过程中只有一次 `plan/mode`。 [原版结束检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L377)
3. 旧双端见到工具的结束信号就退出，第二条命令的查询收不到结算。让有序工具批次提交后复用普通回复的下一步检查。用两个命令 ID 分别查询完成通知，两条都应为 `completed`，正文同为 `HANDLED_STEER`。回到第 65 阶段重跑无排队输入的关闭，那里仍只收到原评审请求。 [Go 回合循环](../../go/harness/runtime.go) · [TypeScript 回合循环](../../ts/runtime.ts)
4. 用固定版 SDK 客户端和 Magpie `kimi/k3.1-pro` 复跑。真实模型发起评审后，先发新的用户输入，再由宿主关闭评审。三方都在第 1 回合第 2 步发出下一条模型请求，保留活动模式和关闭评审结果，两条查询都收到 `STEER_HANDLED`。每方两次 HTTP 200。

## 62. 评审请求在哪一层被拒绝

计划评审工具的声明会在退出模式后继续出现在请求目录。模型调用仍要经过参数、已提交模式和宿主提问通道的检查。以固定版和双端运行相同工具请求，观察每次失败是否有宿主可见副作用。 [原版执行检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L330)

```sh
npm run lesson -- 67
```

1. 打开模式，分别发没有 `plan` 的参数和只有普通段落的参数，读取两条 `INVALID_ARGS`。错误正文分别指出缺失字段和缺失标题，宿主不会收到提问。接着启用再退出，发一份合法计划。目录仍含工具，已经提交的模式让调用返回 `PLAN_NOT_ACTIVE`。 [共享契约](../../tests/contract.mjs)
2. 将好标题的分隔符换成不换行空格 U+00A0。在固定版和 TypeScript，宿主能收到原样的 `# 标题`。Go 原来按正则的 ASCII 空白规则判定，直接返回了参数错误。改为读取首个 Unicode 字符，沿用 SDK 与原版一致的空白规则。宿主收到的 `detail` 仍带原分隔符。 [Go 标题判断](../../go/cmd/dsh/sdk_plan.go) · [TypeScript 标题判断](../../ts/sdk-plan.ts)
3. 将同一份合法计划发给两个进程。一个补丁省去 `user-questions`，另一个保留插件但 SDK 宿主声明没有提问能力。两者都不产生宿主提问，工具错误依次是 `TOOL_CONTEXT_UNAVAILABLE` 和 `NO_PROVIDER`。两种错误都在下一个模型请求中出现，模式保持活动。 [原版无答复者](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-questions/src/index.ts#L359)
4. 用固定 SDK 客户端经 Magpie `kimi/k3.1-pro` 发送含不换行空格的合成计划。原版和 TypeScript 首轮收到预期原文。Go 首轮收到评审，但正文与目标文本不同。复跑时同时核对模型返回的工具参数和 SDK 宿主收到的 `detail`，二者逐字一致，并保留 U+00A0。三方通过关闭评审结算空答复。四个请求均为 HTTP 200。

## 63. 空闲计划怎样唤醒并认领输入

第 64 阶段已覆盖忙时插入计划文本。这里把计划 A 发给空闲会话，紧接着普通提示 B。等第一份模型请求已经挂起，再发计划 C。三方收到同样的 SDK 消息，逐个对照入队位置、回合归属和查询所返回的答复。 [原版命令入队](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L171)

```sh
npm run lesson -- 68
```

1. 同一 SDK 连接先发 `session/query` 的 `/plan Inspect plan alpha`，再发 `session/prompt` 的 `Ordinary request bravo`，两者之间不等待回执。挂起第一份模型请求以后，再提交 `/plan Steer plan charlie`。按消息 ID 匹配三条 `agent/inbox/spliced` 和相应的 `user/message`。旧 Go 把 A 放进 `next-turn`，旧 TypeScript 还让 B 抢先进入模型。 [共享契约](../../tests/contract.mjs)
2. 从原版 `Agent.steer`、`wakeDriver` 和 `Inbox.claim` 追到首步准备。A 在空闲时已唤醒该步，即使 B 在 `step/start` 之前进入 `next-turn`，也归到下一轮。课程在空闲唤醒时保留该批 `next-step` 的范围，在首步同一批持久记录中接纳它，并使用 A 的 ID 关联课程会话记录。TypeScript 的计划命令先把输入及命令回执发布完，再接下一个 SDK 请求。 [原版认领](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/inbox.ts#L201) · [Go 唤醒与认领](../../go/cmd/dsh/sdk_session.go) · [TypeScript 准入与认领](../../ts/sdk.ts)
3. 放行 A。逐份读取 HTTP 历史，依次看到 A、A 加 C、A 加 C 加 B。它们对应第 1 回合第 1 步、第 1 回合第 2 步和第 2 回合第 1 步。两条计划查询按各自的命令 ID 返回完成通知，最终正文都是 B 的 `SETTLED_B`。换语言恢复，用 D 确认历史里每条输入只出现一次。 [原版查询结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-activity.ts#L96)
4. 新开会话，挂起 A，让 C 留在 `next-step`。固定发行包的回执可能早于 JSONL 写入，先确认 C 已落盘，再强杀子进程。恢复不发请求。此时发送普通提示 B，首份请求同时带既有历史 A、恢复输入 C 和新输入 B，C 与 B 属于同一步。核对 C 的消息 ID 与强杀前一致。 [Go 恢复](../../go/cmd/dsh/sdk_recover.go) · [TypeScript 恢复](../../ts/sdk-recover.ts) · [原版关闭中断步骤](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L53)
5. 用固定版 SDK 客户端经 Magpie 的 `kimi/k3.1-pro` 复跑三条合成输入。三方各发三份请求，均获 HTTP 200。模型的三条答复是 A、C、B，两条计划查询最终都收到 B。强杀恢复由回环夹具控制时序。

## 64. 普通提示回执后的计划怎样影响首步

把第 68 阶段的普通提示 B 提到最前，收到它的回执后才发计划 A。模型服务尚未开始回复时再发计划 C。沿原版 `Agent.preStep` 查认领队列、捕获工具目录、组装系统提示，以及预步骤监听提交计划模式的先后顺序。 [原版预步骤](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L282)

```sh
npm run lesson -- 69
```

1. 先发 `session/prompt` 的 `Ordinary input has a receipt`，等到收据中的 `messageId` 后立即发 `/plan Plan sent after the receipt`。挂起第一份回环请求，再发 `/plan Plan sent while the request is held`。第一份请求的普通输入只有 B。旧双端会把后到的 A 放在 B 前，一起送入首步。 [共享契约](../../tests/contract.mjs)
2. 读取首份请求的 `system` 和工具目录，找不到活动模式指令与 `exit_plan_mode`。再读 `plan/mode` 和两个 `step/start`。模式先于首步落盘时，第一份请求的 B 后面已有切换说明。先挂起第一份请求再发 A 时，切换说明进入第二份请求。原版在组装时捕获系统提示和工具，之后的 `agent/pre-step` 监听提交模式，再追加带独立 ID 的说明。 [原版计划监听](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/plan/plan-mode/src/index.ts#L237)
3. 在两端首步认领时同时保存 `next-step` 的范围和计划工具视图。放行 B 的响应，第二份请求才同时带 A、C、活动模式指令和退出工具。第二次 `step/start` 仍属于同一回合，两条计划查询均返回后续的 `CONTINUED`。 [Go 首步认领](../../go/cmd/dsh/sdk_session.go) · [Go 步骤组装](../../go/cmd/dsh/sdk_directory.go) · [TypeScript 步骤组装](../../ts/sdk.ts)
4. 关闭后从另一端恢复。检查恢复过程没有发请求。提交新提示后，历史仅有一条模式切换说明，活动模式和退出工具仍在。恢复逻辑根据正在准备的步骤及已提交的 `plan/mode` 接纳这条直接追加的说明，也保留早期日志中经队列入模的说明。 [Go 恢复](../../go/cmd/dsh/sdk_recover.go) · [TypeScript 恢复](../../ts/sdk-recover.ts)
5. 通过固定版 SDK 客户端和 Magpie 的 `kimi/k3.1-pro` 复跑。三方首请求仅有 B 和切换说明，第二份请求加入 A、C、规则和退出工具。模型依次回答 B、C，两条计划查询都返回 C，合计 6 次 HTTP 200。

## 65. 同批 SDK 请求怎样完成准入

第 69 阶段在收到普通提示 B 的回执后才发计划 A。这里把两条 JSON-RPC 行放进一次标准输入写入，仍先写 B。原版 `JsonRpcLineTransport.drainLines` 启动两条请求，普通提示经 `durablePromptContent` 之后才交给 `Agent.followup`。无需附件准备的计划可以先唤醒会话。 [原版传输分派](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L188) · [原版提示准入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L362)

```sh
npm run lesson -- 70
```

第 70–85 阶段可以让固定发行包运行同一批契约。沿用第 64 阶段的原版 CLI、Node 和插件入口设置，保留 `DSH_TEST_GOAL_BIN`、`DSH_TEST_GOAL_NODE` 与 `DSH_TEST_GOAL_PLUGINS`，然后从课程目录运行下列命令。第 83 阶段会让原版和课程进程互读附件，需要先构建双端。原版和课程门禁都使用回环模型，下面列出的 Magpie 验收另跑。 [第 64 阶段设置](#59-计划模式何时进入下一步)

```sh
npm run build
node --test --test-name-pattern='^chapter (7[0-9]|8[0-5]) Original ' tests/contract.mjs
```

1. 在新会话里同批写入 `session/prompt` 的 B 和 `session/query` 的 `/plan A`。等第一份回环请求被挂起，再发 `/plan C`。旧 Go 与 TypeScript 都先接纳 B，首步输入由 B 占据。固定原版先处理 A，再在同一回合接纳 C，B 留给下一回合。 [共享契约](../../tests/contract.mjs)
2. Go 在同一批可读帧内启动就绪命令，并在该批完成后推进提示准备。图片准备的工作可以和后续请求并行，提交继续复用会话锁。TypeScript 从同一次读取启动提示和查询，两个请求共享同一个会话打开操作，待内容就绪后再串行提交入队变更。两端都按请求 ID 发回执，普通提示的回执含原入队的消息 ID。 [Go 分派](../../go/cmd/dsh/sdk.go) · [Go 准入](../../go/cmd/dsh/sdk_session.go) · [TypeScript 分帧](../../ts/rpc.ts) · [TypeScript 准入](../../ts/sdk.ts)
3. 读取三份实际模型请求，依次是 A、A 加 C、A 加 C 加 B。队列顺序为 A 的 `next-step`、B 的 `next-turn`、C 的 `next-step`。第二步和首步同属回合 1，第三次请求才开启回合 2。用两个计划命令 ID 检查空闲时返回的正文，均为 B 的 `ORDINARY_DONE`。
4. 在已打开的空闲会话里用普通 `session/query` 替换 B，核对 `kind: "prompt"` 和同样的入队顺序。再给 B 附一张合成 PNG，核对 B 的 `user/message` 保留文本和图片。最后复跑第 69 阶段，等 B 回执后再送 A，确保 B 已认领的首步仍先发送。 [首步认领实验](#64-普通提示回执后的计划怎样影响首步)
5. 通过原生 SDK 的标准输入边界将同批合成输入送到 Magpie 的 `kimi/k3.1-pro`。三方均按 A、C、B 发请求并得到对应的文字答复，两条计划查询最终都返回 B，合计 9 次 HTTP 200。

## 66. 带图命令何时开始和结算

把第 70 阶段的图片改为附在计划 A 上。仍用一次写入提交两条请求，这次先写 A，再写普通提示 B。沿原版 `Commands.execute` 看命令 ID 如何在访问附件存储前分配，以及真正变更状态的处理函数何时运行。 [原版命令执行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L361)

```sh
npm run lesson -- 71
```

1. 用 `session/query` 发 `/plan Plan input with the prepared image` 和一张合成 PNG，紧接着发 `session/prompt` 的 B。挂起 B 的第一份模型请求。按同一命令 ID 读序号，原版先写 `command/run`，B 随后入 `next-turn`，准备完成的 A 再入 `next-step`，最后才写 `command/done`。旧双端先接纳 B，等图片准备完才补写命令开始。 [共享契约](../../tests/contract.mjs)
2. 两端把 `command/run` 移到附件处理前，再释放会话锁。Go 同一批次中的文本输入可以先推进，再启动图片准备。TypeScript 让两条请求在附件等待期间各自推进。放行 B，核对第二份请求才带 A，A 的会话事件顺序为图片、文字，两份请求仍在回合 1。计划查询在第二步完成后返回 `PLAN_WITH_IMAGE_DONE`。 [Go 准入](../../go/cmd/dsh/sdk_session.go) · [Go 命令执行](../../go/cmd/dsh/sdk_plan.go) · [TypeScript 准入与结算](../../ts/sdk.ts)
3. 以同样顺序发坏 Base64 及 B。命令按原 ID 正常返回 `kind: "error"`，正文为 `Image upload is not canonical base64.`。没有计划模式事件或 A 的输入，B 仍只产生一次模型请求。再将坏图附到 `/plan off`，确认仍先报图像校验错误。若图片合法，才会到达拒绝附件的计划处理分支。 [原版附件准备和错误结算](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L397)
4. 用 Magpie 的 `kimi/k3.1-pro` 复跑合法图片，回环代理让 Files 上传走内联回退，再把 Messages 请求转给实际模型。三方首请求都只有 B，第二份请求才有 A 和内联合成图。模型依次回答 B、A，计划查询返回 A，合计 6 次 HTTP 200。坏图错误由回环夹具验证。

## 67. 同批关闭怎样影响未准入命令

第 71 阶段的命令可以先记录开始，再等待附件。本阶段在命令还没获得会话准入时关闭 SDK。对照原版 `SdkServer.query` 在等待会话后检查服务生命周期的分支，以及 `performShutdown` 何时触发取消。 [原版命令准入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L391) · [原版关闭次序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L578)

```sh
npm run lesson -- 72
```

1. 完成 SDK 初始化。在一次标准输入写入中发 `/plan Check a synthetic sample` 和 `shutdown`，使用不同的 JSON-RPC ID。先在冷会话跑，再用 `/plan off` 提前打开一个空闲会话后复跑。旧 Go 在读到关闭前先写了 `command/run` 和 `plan/mode`，命令回执为成功。原版和 TypeScript 都在准入前取消。 [共享契约](../../tests/contract.mjs)
2. Go 把同批请求的会话准入放到该批控制帧被解析之后。已收到关闭时，取消准备队列中的请求。三方都以计划的 JSON-RPC 请求 ID 返回 `-32603` 和 `SDK server is shutting down`，关闭请求返回空对象，进程成功退出。检查命令生命周期、模式、入队通知均无新增，回环服务也没有收到请求。 [Go 读循环和生命周期](../../go/cmd/dsh/sdk.go) · [TypeScript 生命周期](../../ts/sdk.ts)
3. 用另一组会话先完成裸 `/plan` 的回执，再单独发 `shutdown`。重启后分别恢复未经准入的空闲会话和已回执的会话。首次普通提示核对活动片段与 `exit_plan_mode` 是否出现，确认只恢复了已提交的切换。Go 与 TypeScript 互换进程验证。

## 68. 初始化何时开放会话请求

第 72 阶段在运行时关闭之前拦截还没准入的请求。本阶段把会话请求移到生命周期的另一端。读原版 `initialize`，沿 `llm.resolveCallConfig`、`awaitStartup` 和 `initialized = true` 找到路由何时可用。再读 `prompt` 和 `query`，确认接收会话请求时就检查该条件。 [原版初始化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L286) · [原版提示与查询](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L362)

```sh
npm run lesson -- 73
```

1. 在空进程发将 `approvalRequests` 写成字符串的初始化。检查字段错误，再提交裸 `/plan`。原版以 `-32603` 与 `SDK server is not initialized` 拒绝查询，此时不该出现 `command/run`。
2. 使用同一次标准输入写入发七行 JSON-RPC。第一行是合法 `initialize`，余下六行分别是 `/plan` 查询、普通提示、恢复、等待、工作目录读取和设置。旧双端在首行处理中就开放会话，固定发行包先拒绝六条会话请求。检查初始化终于成功，且拒绝期间没有会话事件或 HTTP 请求。 [共享契约](../../tests/contract.mjs)
3. Go 在读循环中延迟到批次提交初始化，并把已经读到的冷会话请求送入现有校验。TypeScript 在当前批次分派后才处理缓存的初始化帧。收到初始化回执后，用相同会话 ID 查询工作目录并重新发送普通提示。对照三方只有第二次提示触发一个模型请求，消息没有夹入此前的提示或计划状态。 [Go 初始化和读循环](../../go/cmd/dsh/sdk.go) · [TypeScript 初始化和读循环](../../ts/sdk.ts)
4. 通过 Magpie `kimi/k3.1-pro` 设置合成提示 `Reply with exactly READY and make zero tool calls.`。在同批 `/plan` 被拒绝以后发送该提示。原版和双端各只触发一次 HTTP 200，SSE 均以 `message_stop` 结束并返回 `READY`。

## 69. 等待怎样查找当前进程的会话

上一阶段用了合法的请求参数来隔离路由就绪检查。这一阶段先切换参数类型，观察校验发生在分派还是会话查找。读原版 `handleRequest` 中的 `session/wait` 和工作目录分支，再到 `wait` 查看会话表的读取位置。 [原版分派](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L665) · [原版等待](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L475)

```sh
npm run lesson -- 74
```

1. 在未初始化的进程发 `session/wait`，分别缺省 `sessionId`、给数字。用空会话 ID 读工作目录，用 `null` 设置 `path`，再提交一个未注册的方法。三方按照分派层的规则以 `-32603` 返回具体错误。正常初始化后重发这五条，核对错误保持一致。 [共享契约](../../tests/contract.mjs)
2. 初始化后给 `wait` 传空字符串，类型检查通过，当前进程的会话表查无此项。有合法 ID 但还未打开的会话也报 `unknown SDK session: <sessionId>`。修复时让 Go 验证原始 JSON 类型，TypeScript 在 `requireRoute` 前验证类型，两个实现随后直接查询会话表。 [Go 等待](../../go/cmd/dsh/sdk.go) · [Go 目录校验](../../go/cmd/dsh/sdk_directory.go) · [TypeScript 分派](../../ts/sdk.ts)
3. 发一条合成提示并等它完成。用同一 store 开新进程，先 `wait` 得到未知会话，确认没有新会话事件，再 `resume`、再 `wait` 成功。回环模型只收到创建历史时的一条提示。观察磁盘上存在的数据是怎样经恢复进入活会话表的。

## 70. 提示何时采样并保留时区

在第 74 阶段的有效提示后继续读原版 `promptTimeZone`。省略字段时它查询 `Intl` 看到的进程时区，再调用 `canonicalClientTimeZone`。显式字段先检查类型；字符串通过就绪和名称校验后，规范化的名字进入普通用户消息来源。 [原版时区入口和写入位置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L109) · [原版名称规范化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/time/src/instant.ts#L275)

```sh
npm run lesson -- 75
```

1. 用 `TZ=America/Toronto` 启动子进程。先省略 `timeZone`，再分别给普通 `query` 传 `Asia/Chongqing`、`us/pacific`、`Europe/Kyiv` 和 `UTC`。按回执 ID 查 `user/message.source`，预期依次为 `America/Toronto`、`Asia/Shanghai`、`America/Los_Angeles`、`Europe/Kiev` 和 `UTC`。旧双端省略了第一项，旧 Go 还保留了别名。 [共享契约](../../tests/contract.mjs)
2. 有效 SDK 下对 `/plan` 传 `null`、空字符串和无效名称。检查分派或名称校验的确切错误，没有命令事件或模型请求。再用无效的进程 `TZ`、`GMT` 和 `Japan` 开三个进程，比较省略字段后的结果。前两者来源中没有时区，第三个记录 `Asia/Tokyo`。
3. TypeScript 继续用进程的 `Intl` 查名。Go 使用固定 Node `24.22.3`、ICU `78.3` 的名称表，运行时独立查表。无 `TZ` 时从系统发现时区，Unix 使用本地配置，Windows 的实现查询系统 ICU。名称表可用固定 Node 运行生成器，输入是 `tzdata.zi`，输出是嵌入的数据文件。 [Go 系统时区](../../go/cmd/dsh/sdk_time_zone.go) · [共享名称表](../../go/internal/civiltime/zone.go) · [生成器](../../tests/generate-sdk-time-zones.mjs) · [TypeScript 时区](../../ts/civiltime.ts) · [Windows ICU](https://learn.microsoft.com/en-us/windows/win32/intl/international-components-for-unicode--icu-)
4. 用 `TZ=Asia/Chongqing` 接纳排队提示，等它落盘后强杀。换另一语言与 `TZ=America/Toronto` 恢复，再加新提示。原版同版本自恢复，课程 Go 和 TypeScript 互相恢复。按 ID 观察旧提示保留 `Asia/Shanghai`，新提示记录 `America/Toronto`。通过 Magpie `kimi/k3.1-pro` 复跑合成提示时，三方各一次 HTTP 200，来源均为 `Asia/Shanghai`。

## 71. 查询在哪一层检查内容

第 75 阶段用合法的文本结构验证时区。本阶段给 `session/query` 同时放入多个错误，观察哪些在会话查找之前就被拦下。原版先验证参数，再用 `queryContent` 读路由需要的内容；只有识别出命令之后，`queryCommandImages` 才限制其余附件类型。 [原版分派](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L638) · [原版内容检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-content.ts#L12)

```sh
npm run lesson -- 76
```

1. 在初始化前后各发一组查询。依次改变未注册字段、`timeZone` 类型、数组、块类型、文本字段以及编码图类型。用 `U+FEFF` 组成空白文本，再提交缺少编码和引用的图片。旧双端在初始化前先返回未就绪；修复后原版与双端按外围字段和内容结构分别返回错误。 [共享契约](../../tests/contract.mjs)
2. 给 `/plan` 追加第二文本块、图片引用对象或扩展块类型。这些形状可以通过分派校验。就绪前返回未初始化，就绪后由命令路径拒绝。Go 让解析结果携带待处理的普通提示输入错误，TypeScript 先读查询块，再按实际路由检查普通提示或命令附件。 [Go 分派](../../go/cmd/dsh/sdk_session.go) · [Go 内容检查](../../go/cmd/dsh/sdk_images.go) · [TypeScript 内容检查](../../ts/attachments.ts)
3. 改回单段普通文本，检查 `kind: 'prompt'` 的回执和一次回环模型请求。再用裸 `/plan`，观察 `command/run` 和模式切换。回查此前的错误请求，确认它们都没有留下命令或入队事件。
4. 用 Magpie `kimi/k3.1-pro` 复跑。在初始化前后各发送一次数字 `text`，再给 `/plan` 追加一个持久图片引用对象。三方都在模型调用前拒绝这三条请求，之后的合法查询各获一次 HTTP 200。

## 72. 普通提示怎样保存原始内容

第 76 阶段的 `session/query` 在打开会话前检查路由字段。继续读原版 `SdkServer.prompt` 和 `durablePromptContent`，跟到真正打开会话、改写编码图、接纳输入的三个位置。随后读 Messages 的 `serialize`，比较它读取的字段和 SDK 事件保留的数据。 [原版接纳](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L361) · [原版投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L66)

```sh
npm run lesson -- 77
```

1. 给几个新会话省略数组、传 `null`、对象和 `[null]`。各个请求报错后立即 `session/wait`。三方均能等待已打开的空闲会话，且未记录输入或发送模型请求。旧双端在打开会话前就返回输入错误。 [Go 会话入口](../../go/cmd/dsh/sdk_session.go) · [TypeScript 会话入口](../../ts/sdk.ts)
2. 分别发送 `[]`、空格，以及带 `annotation` 的文本与空字符串。用回执 ID 查 `user/message.content`，原来的数组、空格、附加字段都在。对比 Messages 请求，空块消失，空格保留，文本只发送 `type` 与 `text`。两端保留普通 SDK 内容的源数据，调用模型时投影现有的文本和图片类型。 [Go 输入和投影](../../go/cmd/dsh/sdk_images.go) · [TypeScript 内容和投影](../../ts/sdk-recover.ts)
3. 用普通查询附上 `reasoning`、`tool-call` 或 `document`。事件保留块，前两种在模型请求里被省略。`document` 得到回执，随后 `turn/end` 返回 `UNSUPPORTED_CONTENT`，期间没有 Messages HTTP。 [Go Messages](../../go/harness/messages.go) · [TypeScript Messages](../../ts/messages.ts) · [共享契约](../../tests/contract.mjs)
4. 正常关闭并用另一语言恢复。空输入和带附加字段的历史均可继续，旧文本在新请求中按同一方式投影。恢复带 `document` 的会话后，新的普通提示仍在历史投影阶段失败。原版也用相同夹具重启自恢复。
5. 用 Magpie `kimi/k3.1-pro` 发送带附加字段的文本和一个空文本块。三方都保留 SDK 事件里的附加字段，只向模型发送文本，共得到 3 次 HTTP 200。用另一个会话发送 `document`，核对先回来的是回执，随后结算为 `UNSUPPORTED_CONTENT`，无新增 HTTP。

## 73. 编码图批次按什么顺序校验

在第 77 阶段的普通提示里换成两张编码图。沿原版 `admitEncodedImages` 查看如何从 wire 输入构造已解码批次，再看 `validateImageBatch` 和本地 `saveImages` 什么时候检查限制、规范化栅格和提交对象。 [原版解码](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment/src/admission.ts#L26) · [原版批次检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment/src/index.ts#L99) · [原版本地存储](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/index.ts#L232)

```sh
npm run lesson -- 78
```

1. 第一张声明成 `image/bmp`，第二张传坏 Base64。普通提示在三方都先报 Base64。同样的字段经 `session/query` 时，查询路由先拒绝不支持的媒体类型。再发送 21 张图，末张 Base64 坏时先报解码错误，末张只有声明类型错误时先报数量。留下旧双端提前报数量的结果作对照。 [共享契约](../../tests/contract.mjs)
2. 分别输入缺失媒体类型、`null` 名称、数字名称和 `null` 数据，观察失败来自解码、整批校验或单图准备。每次检查会话事件、临时对象目录和回环模型，均无输入入队、写入或 Messages 请求。 [Go 批次实现](../../go/cmd/dsh/sdk_images.go) · [TypeScript 批次实现](../../ts/attachments.ts)
3. 给有效 PNG 附加字段和带路径的文件名。普通提示成功回执后，事件只保留 `{type, attachment}`，名称为 `sample.png`。拿此持久引用与 20 个编码图混合发送，检查已有引用不占编码图名额，同样的内容只需一个存储对象。

## 74. 图片限额怎样通过配置生效

第 78 阶段使用默认的批次限制。这一阶段沿原版 `attachment-local` 加载配置的路径，用一张合成 PNG 的大小定义限额，分别定位数量、总字节和单图字节的判断。 [原版配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/index.ts#L162) · [单图检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/store.ts#L98)

```sh
npm run lesson -- 79
```

1. 设置 `maxImagesPerMessage: 2`、`maxMessageImageBytes: 2 × PNG 字节数 - 1` 和 `maxImageBytes: PNG 字节数`。一张原图正好通过，多一个字节报单图超限，两张原图报总字节超限，三张原图报数量超限。将末张改成非规范 Base64，仍先得到解码错误。 [共享契约](../../tests/contract.mjs)
2. 给 `/plan` 添加两张图。会话先记录命令开始，查询回执中的执行结果报告总字节超限，模型没有收到计划输入。普通提示和计划命令沿用同一份已经解析的配置。 [Go 配置](../../go/cmd/dsh/sdk_model_catalog.go) · [TypeScript 配置](../../ts/sdk-model-catalog.ts)
3. 在新进程叠加第二份补丁，只配置总字节为两张图的大小。两张图正好通过，三张图现在报总字节超限。这个错误证明先前的数量限制没有保留。再叠加空配置，三张图可按默认限额提交。
4. 用 Magpie `kimi/k3.1-pro` 复跑一张图和两张图，将总量设为一张图的字节数。超量批次在模型前被拒绝；三方各向模型内联一张 PNG，得到 HTTP 200 和 `IMAGE_OK`。

## 75. 持久图片何时读取

第 79 阶段在回执前准备编码图。给普通提示换成已有的 `{type: "image", attachment}` 后，沿原版 `durablePromptContent` 查看它如何保留该引用。回执代表输入已入队。之后，模型适配器按路由能力决定使用占位文字还是读取对象。课堂旧实现入队前就读取对象，因此丢掉了文本模型本可接纳的输入。 [原版提示接纳](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L85) · [原版模型投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/images.ts#L44)

```sh
npm run lesson -- 80
```

1. 在临时存储上传一张合成 JPEG，从 `user/message` 取得实际引用，再用等长零字节替换对象。另用合成 PNG 的哈希、长度和尺寸构造合法引用，存储中不创建对象。分别经 `session/query` 和 `session/prompt` 送到回环文本路由。按回执的 `messageId` 找事件，核对原引用完整保留。到 Messages 请求里核对两份短哈希占位文字、零图片块和各自成功的回合末尾。 [原版短哈希占位](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts#L80) · [共享契约](../../tests/contract.mjs)
2. Go 让 `prepareSDKInput` 只准备编码图，`sdk_session.go` 也只为这一类输入调度异步图像准备。TypeScript 在 `ImageStore.prepare` 中跳过引用读取，两端在各自的 wire 解析阶段校验引用结构。给同一组输入切换到视觉路由。在 Go 的 `prepareImages` 或 TypeScript 的 `prepareRequestImages` 取对象失败后，适配器把缺失、损坏和读取错误交给传输重试。 [Go 准备](../../go/cmd/dsh/sdk_images.go) · [Go 适配器](../../go/harness/messages.go) · [TypeScript 准备](../../ts/attachments.ts) · [TypeScript 适配器](../../ts/messages.ts) · [原版异常归类](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L85)
3. 等待两个视觉回合，检查各自五次 `llm/retry` 及对应的 `llm/retry-started`，然后核对 `turn/end` 的 `TRANSPORT` 与 `DeepSeek Messages transport failed`。回环服务的 Files 和 Messages 计数均未增加。课程两端还在临时存储加入指向合成图的符号链接，视觉路由同样在发请求前失败。
4. 关闭视觉进程，用另一种语言在同一存储上打开文本路由。恢复缺失对象的会话并发新提示，查看同一份请求中的历史占位符与新消息。用固定发行包复跑时由原版自身重启恢复，复核同一条行为。
5. 用模型补丁将 Magpie `kimi/k3.1-pro` 声明为 `inputModalities: [text]`，向三方各送一份缺失引用和文字指令。三次请求都包含占位文本，均获 HTTP 200、`REFERENCE_OK` 和流结束事件，三个回合都正常完成。视觉失败由本地回环契约复验。

## 76. read_image 何时拒绝超限文件

前两个阶段分别从 SDK 上传和持久引用进入附件存储。现在从模型请求的 `read_image` 进入。原版先根据扩展名与模型能力做准入，再将单图和单条消息的较小限额传给 `readBytes`。原版会在读取前检查文件大小，也通过已打开的文件检查实际读取量。课程此前只遵守固定的 50 MiB。 [原版工具](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-image.ts#L339) · [原版有界读取](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L413)

```sh
npm run lesson -- 81
```

1. 建两个合法的合成 PNG 文件，原图 70 字节，添加注释后的图 91 字节。设 `maxImageBytes: 70` 和 `maxMessageImageBytes: 91`。让回环模型在一步内调用两次 `read_image`，分别传入相对路径。确认第一条工具结果有附件引用，第二条是 `FS_TOO_LARGE` 并带实际字节数和上限。 [共享契约](../../tests/contract.mjs)
2. Go 在会话创建工具时传入两个配置的较小值，用同一个值核对文件大小并限制打开后的读取。TypeScript 从已加载的附件存储取同样的限额，用于大小检查、流式读取和图片准备。用新进程交换配置值，验证只有单消息限额变小时仍能拦住 91 字节文件。 [Go 会话装配](../../go/cmd/dsh/sdk_session.go) · [Go 读取](../../go/harness/read_image.go) · [TypeScript 附件配置](../../ts/attachments.ts) · [TypeScript 读取](../../ts/read-image.ts)
3. 核对附件目录只保存等于限额的对象。模型的第二份 Messages 请求有两个关联原工具调用 ID 的工具结果，其中只有成功结果携带图片。整个回合在模型确认后正常结束。
4. 用固定的回环响应指定这两个工具调用，将结果对应的第二份请求转发到 Magpie `kimi/k3.1-pro`。三个进程各发一张合成图片及另一条纯文本错误，各获 HTTP 200、`IMAGE_LIMIT_OK` 和流结束事件。

## 77. 源图准入和保存尺寸如何配置

第 81 阶段限制工具读取的原始字节。继续沿原版的 `LocalAttachmentStore.Config`、`prepareImageFile` 和 `detectImage` 追踪同一份图片。字节检查之后，代码从图头取得可见尺寸，判断像素数和单边，再解码实际栅格。整个批次通过准备后才发布对象。 [原版配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/index.ts#L162) · [原版准备](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/store.ts#L93) · [原版解码检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/image.ts#L116)

```sh
npm run lesson -- 82
```

1. 用 `maxImagePixels: 6` 先发一张 3 × 2 图和一张 3 × 3 图。第二张声明成合法的 JPEG 类型，实际仍为 PNG，确认先得到像素超限。此时模型、事件和图片目录都还没有接收首张图。给 `/plan` 加同一张大图，命令结果返回同一句错误。再把配置改成 `maxImageDimension: 3`，用 4 × 2 图复现单边超限。单独发送 3 × 2 图时，两次都成功并原样保留哈希。
2. 让回环模型用 `read_image` 读取同一张大图。工具收到文件后再走同一套尺寸检查，产生 `IMAGE_TOO_MANY_PIXELS` 或 `IMAGE_DIMENSION_TOO_LARGE`，下一份请求只携带这一工具结果的错误文字。Go 的 `PrepareImage` 由 SDK 和工具传入同一配置。TypeScript 的工具和批量上传都调用 `ImageStore.prepareImage`。 [共享契约](../../tests/contract.mjs) · [Go 准备](../../go/harness/images.go) · [TypeScript 准备](../../ts/attachments.ts)
3. 放宽源图限制，设 `normalizedImageMaxPixels: 26`，把 10 × 7 的图保存为 6 × 4，事件的 `originalDimensions` 保留 10 × 7。再设 40 像素、最长边 5，读取一张 7 × 11 透明图。像素数先把目标变成 4 × 7，单边限制再把矩形边界变成 2 × 5，按原比例缩进后保存为 2 × 3 的 WebP。检查存储对象的尺寸、透明通道、内容哈希和模型实际收到的预览。 [原版保存尺寸和编码](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/normalization.ts#L84)
4. 把 `normalizedImageMaxBytes` 设成 1，送一张 6 × 4 的合成图。按 85、75、60 尝试 JPEG 编码，三种结果均超目标时仍保存最小版本，且不再改动 6 × 4 的尺寸。工具和普通图片投影继续用模型路由的预览预算处理该附件。 [原版编码顺序与回退](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/encoding.ts#L33)
5. 将保存单边配置提高至 10000，用一张 9000 × 2 合成图保存原字节。关闭进程，用默认配置恢复后重发引用。Go 和 TypeScript 交叉恢复，固定原版自恢复。日志中的两份引用仍保留 9000 × 2，适配器在请求准备阶段再投影视觉预览。 [原版引用读取](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/store.ts#L430)
6. 连接 Magpie `kimi/k3.1-pro`，设置源图上限为 24 像素、保存单边上限为 3。7 × 4 的合成图在请求前被三方拦下，6 × 4 的图各发送一张 3 × 2 的透明 WebP。三次 Messages 请求均获 HTTP 200、`IMAGE_GEOMETRY_OK` 和流结束事件。

## 78. 附件源图和预览放在哪里

第 82 阶段从一张上传图追到磁盘副本与模型预览。本阶段从各自不同的三个路径启动 SDK。沿原版 `resolveDshHome` 看相对配置如何基于进程工作目录变成绝对路径，再到 `LocalAttachmentStore` 核对源对象根和缓存根。 [原版路径解析](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/home-paths/src/index.ts#L101) · [原版附件根](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/index.ts#L190)

```sh
npm run lesson -- 83
```

1. 以 `startup` 启动进程，在补丁中配置 `attachment-local.config.dshHome: custom/pictures`，把 `initialize.cwd` 指到旁边的 `working`。在 `working` 写一张合成 PNG，再给普通提示提交另一张 4500 × 20 合成图。回环模型收到第一张图的预览后，用 `read_image` 读取 `working/fixture.png`。SDK 回执、工具结果和下一份请求应先后出现。
2. 按两个回执中的对象哈希，检查两个源对象均落在 `startup/custom/pictures/attachments/v1/objects`。高宽比很大的图产生一份较小的预览，字节与第一次 Files 上传一致，保存在同一根的 `cache/attachments/request-images`。一张合规小图直接用源字节。查看模型的路径提示，确认指向第一张图的源对象。Files 租约在环境指定的 Harness home，SDK 会话仍从自己的存储恢复。
3. Go 在 SDK 启动时构造一次 `ImageStore`，将它传给上传、工具、模型适配器及估价。TypeScript 的 `ImageStore` 同时持有会话根和解析后的附件配置，路径提示与估价复用同一来源。省略 `dshHome` 的路径选择见第 84 阶段。 [Go SDK 装配](../../go/cmd/dsh/sdk_images.go) · [Go 文件路径](../../go/harness/images.go) · [TypeScript 文件路径](../../ts/attachments.ts)
4. 记录预览修改时间和 Files 索引字节。换一种语言，从 `working` 重新启动，以绝对路径配置同一个附件根，恢复原会话并复用第一张图的引用。新请求继续携带原 Files ID，上传数、预览字节和索引没有变化。
5. 固定版对照还会让课程进程用各自的新会话读原版写的引用，再让原版在新会话读取课程写的图片。共享附件与租约的复跑使用各自的会话历史。 [共享契约](../../tests/contract.mjs)
6. 用回环回复建立一份带图的会话，再从绝对附件路径恢复。恢复后的请求转发给 Magpie `kimi/k3.1-pro`。三方各从自定义目录复用一张 48 × 32 的内联预览，原请求提示指向该目录中的源对象。网关返回三次 HTTP 200 和 `IMAGE_HOME_OK`，预览修改时间保持原值。

## 79. 默认附件目录如何兼容旧会话

第 83 阶段显式配置了附件根。本阶段同时设置环境变量 `DSH_HOME` 和 `DSH_STORE`，在插件补丁中只调整 `maxImageBytes`。跟到原版的 `resolveRoot`，检查看不到显式路径时怎样选择环境目录。默认配置的图片对象和请求变体由同一个根派生。 [原版根目录规则](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/home-paths/src/index.ts#L101) · [原版附件路径](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/index.ts#L190)

```sh
npm run lesson -- 84
```

1. 固定发行包写入一张 96 × 64 的合成透明图，同时检查 `DSH_HOME/attachments/v1/objects` 的源文件与 `DSH_HOME/cache/attachments/request-images` 的预览。回环请求实际携带该预览。用旧课程二进制执行时，在默认目录读文件会遇到 `ENOENT`，因为它把新对象写入了会话存储。
2. 先用仅设置 `DSH_STORE` 的课程进程写入一张图。关闭该进程，再加上独立的 `DSH_HOME` 并换语言恢复，上传第二张图。检查同一次请求里的两张图片及提示路径。历史图从旧目录读取，旧预览的字节和修改时间保持不变。新图从默认目录读取，不在旧目录新增副本。 [共享契约](../../tests/contract.mjs)
3. Go 的 `readSource` 和 TypeScript 的 `readSource` 仅在主目录返回对象缺失时查询旧目录。读取结果带着已选的存储继续派生预览路径，说明文字使用该对象的实际位置。路径选择与内容校验仍在模型需要图片时执行。 [Go 源对象读取](../../go/harness/images.go) · [Go 请求预览](../../go/harness/request_image_cache.go) · [TypeScript 源对象读取](../../ts/attachments.ts) · [TypeScript 请求预览](../../ts/request-image.ts)
4. 在测试目录的主路径写入同长度的损坏字节。旧目录还有一份完整源图，这是用来查找错误回退的对照。重新提交引用后，最长五次普通重试仍在发出网络请求前结束，终态为 `TRANSPORT`。移除测试写入的坏对象，再上传原图字节，确认新对象进主目录，旧文件和预览继续可读。
5. 让回环模型完成第一轮，换语言恢复后把第二轮转发到 Magpie `kimi/k3.1-pro`。Go 与 TypeScript 各发送一张 48 × 32 的旧目录预览和一张同尺寸的新目录透明预览。固定原版在自己的默认目录恢复同一组输入。三次请求均获 HTTP 200、`DEFAULT_HOME_OK` 和流结束事件。

## 80. 怎样对齐图片编码字节

第 82 阶段对齐了图像尺寸和格式。缩放实现或编码器版本变化后，尺寸相同的文件仍可能拥有不同的内容哈希。沿原版 `normalizeImage` 与 `encodingLadder` 跟一张图到持久化对象，再到 `readImageRequest` 看预览怎样单独计算。 [原版归一化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/normalization.ts#L106) · [原版质量序列](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/encoding.ts#L33) · [原版请求预览](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/request-image.ts#L125)

```sh
npm ci
npm run lesson -- 85
```

用已安装的 `@deepseek-ai/dsh@0.2.3-alpha.3` 与 Node `24.22.3` 跑原版。`dsh_release_modules` 指向这份固定发行包的 `node_modules`，上面的阶段门禁运行课程的 Go 与 TypeScript。

```sh
dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 85 Original ' tests/contract.mjs
```

1. 用原版跑共享契约。将 96 × 64 的输入缩至最长边 48，预览再按 384 像素预算投影。试 PNG、透明 PNG、JPEG、带 EXIF 旋转的 JPEG、WebP、透明 WebP、GIF 和 16 位 PNG。对照 SDK 回执对应的附件哈希、磁盘完整文件、Messages 内联 Base64 解码后的字节。旧 Go 首张图的落盘哈希就会与原版不同。 [共享契约](../../tests/contract.mjs)
2. Go 在使用锁定依赖构建的 CLI 中，直接加载 libvips 8.18.7。通过 GObject 属性绑定 JPEG 缩小解码、WebP 比例解码与 Lanczos 缩放。带透明通道时在缩放前乘以透明度，缩放后恢复分量。按图片方向旋转后转换到 sRGB。TypeScript 继续通过 Sharp 运行。 [Go 对应编码](../../go/internal/vips/render.go) · [TypeScript 持久化编码](../../ts/attachments.ts) · [TypeScript 请求投影](../../ts/request-image.ts)
3. 将两项字节目标改为 1，分别跟踪一张不透明图和透明图。原版与双端依次尝试质量 85、75、60，输出最小的文件，尺寸维持原定目标。Go 在质量序列前将目标大小的栅格物化到内存，使每档编码都能重新读取同一组像素。 [原版选取函数](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/encoding.ts#L56)
4. 用新目录复跑得到的源对象与预览逐字节一致。已有有效预览可以继续从缓存命中，独立 Go 二进制找不到匹配版本的库时走课程编码器。对比这些运行条件时，将新生成文件的证据和已有对象复用证据分别落实到实际请求。
5. 把带 EXIF 旋转的 JPEG 与透明 PNG 一起送到 Magpie `kimi/k3.1-pro`。在本地代理先校验两份预览字节，再转发。固定原版与两端都得到 HTTP 200、`CODEC_PARITY_OK` 和正常回合结束。

## 81. 动画首帧和内嵌色彩如何保存

第 85 阶段已经共用原生编码器。把同一张透明 PNG 换成两帧 WebP，旧 Go 会在 `decodeImageRaster` 处拒绝有效动画。再提交嵌入了 ICC 的 CMYK JPEG，旧 Go 能成功回执，但落盘哈希和原版不同。原版 `detectImage` 先检查尺寸，再强制解码选中的帧。`prepareImageFile` 接到经过验证的源图后才进入 `normalizeImage`。 [原版探测与完整解码](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/image.ts#L116) · [原版附件准备](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/store.ts#L98) · [原版归一化管线](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/normalization.ts#L73)

```sh
npm run lesson -- 86

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 86 Original ' tests/contract.mjs
```

1. 构造 96 × 64 的两帧 WebP，将保存副本的最长边设为 48、请求预算设为 384 像素。损坏首帧的数据块，再分别试损坏第二帧及截断容器。三端在同一条提示的回执前拒绝输入，无用户消息、附件对象或模型请求。另试超出 8192 像素的画布及声明为 PNG 的有效动画，核对尺寸检查、完整解码和媒体类型检查的顺序。坏图错误文案在课程中为 `invalid_image`，固定发行包返回 `Unsupported or malformed image data.`。 [共享契约](../../tests/contract.mjs)
2. 在 Go 的 `PrepareImage` 找到 VP8X 动画位及源尺寸上限。`ValidateWebP` 用 libvips 解析容器并在原画布尺寸解码第 0 帧。TypeScript 先读 Sharp 元数据，再用 `stats()` 触发解码。正常输入分别用 SDK 上传和 `read_image` 提交。两条路径都持久化同一组首帧字节，后续 Messages 的用户块与工具结果块携带同一份 24 × 16 预览。 [Go 准入](../../go/harness/images.go) · [Go 解码](../../go/internal/vips/render.go) · [TypeScript 准入](../../ts/attachments.ts)
3. 对照有、无 ICC 配置的 CMYK JPEG，以及带 Display P3 的透明 WebP、8 位 PNG 和 16 位 PNG。沿 `applyInputProfile` 查看嵌入配置、默认 CMYK 输入和 RGB16 的 16 位 P3 工作色域。色彩转换先于缩放，最终再转换为 8 位 sRGB 并去除配置。读落盘字节和实际内联字节，五种材质在固定发行包和两端都匹配。 [Go 色彩转换](../../go/internal/vips/render.go) · [TypeScript Sharp 管线](../../ts/attachments.ts)
4. 用红色首帧、蓝色第二帧的动画和绿色 P3 PNG 调用 Magpie `kimi/k3.1-pro`。本地代理先核对两张预览字节，固定原版及两端随后都返回 HTTP 200 和 `RED GREEN`。Go 独立部署时，动画准入和逐字节编码使用固定的 libvips；课程编码器覆盖已支持的静态输入。

## 82. 原版会话文件怎样跨进程交接

第 86 阶段的交接探针发现，原版自恢复与 Go 到 TypeScript 的课程恢复都能带回历史，但换用另一种磁盘布局就会遇到 `unknown_session`。原版的 `resume` 先查会话持久化层。固定 `sdk-minimal` 用纯文本 V4 日志，格式为 `type: session` header 后接零起始事件。 [原版恢复入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L447) · [原版配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L172) · [原版物理行](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/format.ts#L301)

```sh
npm run lesson -- 87

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 87 Original ' tests/contract.mjs
```

1. 固定原版在新的 `DSH_HOME` 写入一轮合成提示后退出。准备第二个启动目录，给接手进程另设 `DSH_STORE`。发送 `session/resume`，再检查 `session/working-directory/get`。回执复用文件 header 的 `cwd`，恢复本身不发 HTTP 请求。原版模式使用原版真实文件，课程门禁也能用结构相同的合成 V4 文件复做。 [三端契约](../../tests/contract.mjs)
2. Go 的 `findNativeSDKLog` 和 TypeScript 的同名入口在同一 home 下选中既有会话的最高代际。先获取原版写入锁才读正文。拿着 Go 句柄时启动固定原版尝试恢复，第二个进程拒绝写入。关闭当前句柄后，下一端正常接手。macOS 上共用日志旁的 `session.lock` 和非阻塞 `flock`。 [Go 打开路径](../../go/cmd/dsh/sdk_native_timeline.go) · [TypeScript 打开路径](../../ts/sdk-native-timeline.ts) · [原版写锁](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/lease.ts#L70)
3. 原版逐行记录用户消息，课程旧事务行把首步和用户事件放在一起。恢复原版文件时用 Inbox 中被认领的消息 ID 关联首步。投影用自己的内部序号，写回和通知转换为原版坐标。让 Go 或 TypeScript 执行 `read_image`，比较工具结果的 `sourceEventSeqs` 与原版文件中的工具调用序号。每次关闭后确认原始字节前缀、标题、消息 ID 仍在，后续 HTTP 请求中的每条用户历史只出现一次。 [Go 恢复](../../go/cmd/dsh/sdk_recover.go) · [TypeScript 恢复](../../ts/sdk-recover.ts)
4. 在夹具文件尾加不完整行，下一次提交前仅修剪这个未提交尾部。再加完整的坏行，新进程拒绝恢复，文件字节保留。放入更高代际文件后，低版本也不会被选中。最后切回固定原版，从同一 V4 日志读工具历史并完成续轮。下一节从空目录开始，追踪两端首次写入原版布局的过程。
5. 让课程进程对同一会话执行 `/compact`。逐项核对命令回执、通知和磁盘中的摘要引用。读取原版物理行时，把摘要、替换消息和结束事件组合起来验证。换进程恢复后实际请求携带摘要。原版、Go、TypeScript 三个方向还做了挂起模型请求后强杀的补测，接手进程记下 `interrupted`，续轮只投影一次旧输入。
6. 用 Magpie `kimi/k3.1-pro` 做原版 → Go → TypeScript → 原版的文本交接。第一轮保存合成代号，接下来的三个请求先经本地代理确认原提示及此前输入都各出现一次，再交给模型。四次均获 HTTP 200，三个恢复回合均返回已保存的代号。

## 83. 新会话何时发布原版日志

上一节从已有的 V4 文件恢复。本节从空目录启动。原版的 `create` 先在进程内登记 header，`persistContiguous` 才取得写锁。首批事件和 header 写进同目录的临时文件，POSIX 侧用不可覆盖的 `link` 发布。 [原版 `create`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L440) · [拿锁与提交](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L322) · [原版发布](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L1400)

```sh
npm run lesson -- 88

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 88 Original ' tests/contract.mjs
```

1. 在启动目录外准备一个含中文的工作目录，再用 `working-directory/get` 在两个进程都准备 `sealed.é~v4`。遍历磁盘预期范围，确认还没有日志。Go 从 `sdkSessionStorage.open` 进入，TypeScript 从 `SDKTimeline.open` 进入。清空 `DSH_STORE` 后使用独立 `DSH_HOME`，再以 `sessions.config.root` 重跑。相对配置应出现在进程启动目录下，工作目录应出现在日志 header 里。 [Go 存储选择](../../go/cmd/dsh/sdk_native_create.go) · [TypeScript 存储选择](../../ts/sdk-native-timeline.ts) · [共享夹具](../../tests/contract.mjs)
2. 向第一个进程提交提示，等待它完成，再让第二个进程提交。磁盘只发布一个 `session.v4.jsonl`，header 保留 `sealed.é~v4`，目录段是 `sealed.~00E9~007Ev4`，事件从 0 连续编号。课程先发布首个事件再给胜者回执，原版通过 live buffer 批写。落败进程拿到 `messageId`，随后收到 `turn/end:error`。检查 loopback 只收到一份请求。自定义根用例在 ID 首尾加入 CR/LF。header 保留它们，目录名将其转义，实际请求头去掉首尾 CR/LF。 [路径编码](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/format.ts#L201) · [Go 持久化](../../go/cmd/dsh/sdk_native_timeline.go) · [TypeScript 持久化](../../ts/sdk-timeline.ts)
3. 落败后先关闭落败进程，观察 `shutdown` 返回持锁错误。再用新目录复做，这次先关闭胜者，落败进程重试时返回日志已存在。打开唯一的文件，检查落败提示从未写进去。启动另一端 `session/resume`，发下一条提示。原前缀应逐字节保留，模型只看见一次胜者的旧提示。固定原版模式交换写入和恢复的方向。 [原版 `close` 排空](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L218)
4. 把 ID 换成 `研.讨🧪`。文件目录使用 UTF-16 编码单元，header 保留原字符串。原版的 Messages adapter 把同一值写入 `x-deepseek-harness-session-id`，Node 拒绝超出 Latin-1 的请求头值。两端按同样的错误路径发出六次 `assistant/attempt`，最终返回 `TRANSPORT`，loopback 收到零请求。换端恢复时，核对整个失败前缀仍在。 [原版请求头](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L158) · [Go 请求头](../../go/harness/messages.go) · [TypeScript 请求头](../../ts/messages.ts)
5. 分别用 Go 的 `$DSH_HOME/sessions` 和 TypeScript 的自定义相对根创建带 Latin-1 ID 的会话。通过 Magpie `kimi/k3.1-pro` 让模型保存一个合成代号，退出后让固定原版接手同一路径。四次请求均返回 HTTP 200，两次原版续轮都答对代号。回环代理核对了会话请求头、旧提示出现次数和当前轮输入。

## 84. 怎样从压缩日志恢复完整事件

上一节的每条物理记录都能在纯文本文件里找到换行。本节用 Zstandard 保存相同的 V4 记录。原版 `encodeMaterialization` 把 header 与第一批事件各放一帧，`readZstdPrefix` 先定位可独立解码的完整帧，再尝试从撕裂的最后一帧读取事件。恢复写入顺序依次是截断、补写、追加。 [原版首写](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L1489) · [原版恢复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L1076) · [原版提交顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L322)

```sh
npm run lesson -- 89

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 89 Original ' tests/contract.mjs
```

1. 在空的隔离目录给 SDK 配置 `sessions.config.root` 和 `compression: zstd`。发出一轮合成提示后关闭进程，按物理偏移找首帧与后续帧。逐帧解码，确认第一帧只有 header、每个已写帧都有校验和，拼起来的事件序号从 0 连续递增。
2. 附加一个含完整 `session/title` 和半条 JSON 的 raw block 帧，故意截断块尾。Node 的 flush 模式可以得到块内的前缀；Go 的解码器按块返回，结构扫描器补入已收到的 raw 字节。两端都按换行裁掉半条记录。以相反编码配置打开同一个根，并试一个其他会话 ID，检查两次操作都拒绝，回环服务无新增请求。 [原版压缩结构](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/zstd.ts) · [Go 解码](../../go/cmd/dsh/sdk_native_zstd.go) · [TypeScript 解码](../../ts/sdk-native-zstd.ts)
3. 用相同编码换端执行 `session/resume`，再提交新提示。第 89 阶段的课程在下一次持久写入时才修复。当前第 90 阶段与原版都在恢复中写入 `session/end-seed`，撕裂尾帧由这次写入触发修复。确认完整物理帧的旧前缀逐字节保留，补写后的第一条事件仍是原先的完整标题，模型只收到一次旧提示。 [Go 追加](../../go/cmd/dsh/sdk_native_timeline.go) · [TypeScript 追加](../../ts/sdk-timeline.ts)
4. 从同一有效前缀重放两次失败。第一次追加结构完整但校验和错误的帧，第二次追加校验和有效但只有半条 JSON 的帧。三端拒绝恢复，保留原始字节，且没有请求模型。 [跨端契约](../../tests/contract.mjs)
5. 用 Magpie `kimi/k3.1-pro` 分别跑 Go → 原版和 TypeScript → 原版。课程端先写压缩档，原版从同一压缩文件续轮并答出合成代号。四次 HTTP 200，代理检查了会话 ID、提示次数与实际路由。

## 85. 恢复时怎样保存待生效的模型

第 89 阶段确认原版会在恢复时提交一条只进日志的标记。同一个会话的最新请求头记录已用路由，`model/selection` 记录下一步的选择。两者可能跨越一次退出。原版先补齐被中断回合，然后登记恢复边界。`AgentModel` 从历史折叠出待生效选择或上一次实际请求的模型，再和本次初始化比较。 [原版恢复边界](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L409) · [原版选择投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts#L73)

```sh
npm run lesson -- 90

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 90 Original ' tests/contract.mjs
```

1. 用 V4 存储保存一轮 `deepseek-flash` 历史，并显式设置推理参数。换一个 SDK 进程，只执行 `session/resume`。查磁盘末行是否为 `session/end-seed {}`，检查宿主没有收到这条通知、HTTP 请求数保持不变。
2. 关闭后按相同路由再恢复一次。末行已经是恢复标记，磁盘字节不增长。再退出，把初始化路由换成 `deepseek-v4-pro`，显式关闭推理。恢复会写入并通知 `model/selection`。核对通知序号与磁盘序号相同，再次确认没有发 HTTP。 [Go 恢复与修复](../../go/cmd/dsh/sdk_recover.go) · [TypeScript 恢复](../../ts/sdk.ts)
3. 再启动另一端，只配置新模型并省略推理参数。待生效选择优先于前一个已用请求头。下一条提示实际发给新模型，`thinking.type` 为 `disabled`，老历史只投影一次。新的请求头确认同一个选择后，未使用选择从投影退场。 [Go 请求投影](../../go/cmd/dsh/sdk_request_header.go) · [TypeScript 请求投影](../../ts/sdk-request-header.ts)
4. 在一个已关闭的纯文本会话后写出 `turn/start` 和 `step/start`，模拟进程在步骤中退出。恢复后检查磁盘先出现 `step/end`、`turn/end {interrupted}`，两条沿用尾事件的时间，随后才出现 `session/end-seed`。恢复过程无模型请求与事件通知。 [原版中断回合修复](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/index.ts#L804)
5. 重跑撕裂压缩帧用例。`session/end-seed` 成为恢复时的第一次持久写入，触发截断和补写。此前完整压缩帧和恢复出来的标题序号保持原样。
6. 用 Magpie `kimi/k3.1-pro` 跑 Go → 原版 → TypeScript 的压缩日志和 TypeScript → Go → 原版的纯文本日志。中间进程只恢复并关闭推理，确认收到选择通知且模型调用为零。最后一个进程省略推理档位，检查请求的 `thinking.type` 为 `disabled`，并从旧历史答出合成代号。两条链路合计四次 HTTP 200。

## 86. 旧 V3 会话怎样发布为 V4

上一节在已有 V4 文件末尾补写恢复标记。本节把仍须保留的 V3 源档和即将发布的 V4 分开。原版发现历史代际后先准备迁移，在打开写入时发布。迁移中的 `observeRestart` 识别旧回合边界，`remapV3References` 更新引用，`liftToolResult` 提升旧工具结果的角色。 [原版发布入口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L831) · [回合边界](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/migration.ts#L117) · [引用转换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/references.ts#L18) · [旧工具包装](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/tool-role.ts#L36)

```sh
npm run lesson -- 91

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 91 Original ' tests/contract.mjs
```

1. 在独立存储根准备 `session.v3.jsonl`。夹具第 1 轮结束了 step，下一轮的提示已入队，随后直接出现连续编号的第 2 轮。保存源文件字节供事后比较，再调用 `session/resume`。这一调用只恢复历史，回环模型请求数保持为零。 [V3 夹具](../../tests/contract.mjs)
2. Go 从 `openNativeSDKTimeline` 取得会话写锁，TypeScript 从 `SDKTimeline.open` 取得同一个锁。两端在内存生成 V4，把中断终态插在第 2 轮之前，时间取自第 2 轮的开始事件。由此第一处标题引用从 V3 的序号 7 移到 V4 的 8。按新序号确认标题仍指向同一个用户消息 ID。检查所有 V4 序号连续，并再次比较 V3 字节。 [Go 迁移](../../go/cmd/dsh/sdk_native_migrate.go) · [TypeScript 迁移](../../ts/sdk-native-migrate.ts)
3. 删掉旧 step 的结束事件，在新目录重跑。此时两个 turn 之间还有打开的 step，投影拒绝恢复，V4 路径不存在。保留完整夹具再用 `compression: zstd` 跑一遍。检查 V4 的 header 帧和正文帧，旧压缩帧的原始字节保留在 V3 文件里。
4. 对照一条旧 `tool/result`。旧消息的 role 为 `user`，内容只有一块 `tool-result`。新消息 role 为 `tool`，其 ID、`toolCallId`、结果内容和错误位可直接从消息读取。消息包装上的额外字段放到 `plugin:message:…`，结果包装的字段放到 `plugin:result:…`。把包装里的调用 ID 改错，检查失败时 V4 仍未发布。 [Go 工具提升](../../go/cmd/dsh/sdk_native_v3_message.go) · [TypeScript 工具提升](../../ts/sdk-native-v3-message.ts)
5. 课程端在 V4 中继续一轮，再交给固定原版恢复。用实际请求核对旧提示只出现一次。夹具的第一条历史消息是 user，两端续写时保留原先的消息面。固定原版自身续写这个夹具会追加系统片段，随后再次恢复会触发受保护首条记录的校验错误。 [原版校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/relationships.ts#L124)
6. 用 Magpie `kimi/k3.1-pro` 让固定原版分别接手 Go 迁移的压缩档、TypeScript 迁移的纯文本档。让原版做 V4 的首次模型续轮，核对会话 ID、旧提示次数与回复中的合成代号。两条链路各收到一次 HTTP 200。当前实验限于无继承根会话，子会话目录和更早代际另行验证。

## 87. 旧扩展事件怎样保留自己的含义

第 91 阶段按新序号更新标题与工具引用。有些 V3 事件只供旧插件读取，事件正文和引用属于各自的插件。原版先按冻结的 V3 词表判断事件，再用 `namespaceV3OpaqueEvent` 给未知可忽略事件加前缀。迁移器只为它更新事件序号。V4 的开发者消息是后来加入的类型，历史上同名的扩展依然需要加前缀。 [V3 词表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/extension-identities.ts#L8) · [原版迁移顺序](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/migration.ts#L91) · [V4 词表](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/known-event-types.ts#L22)

```sh
npm run lesson -- 92

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 92 Original ' tests/contract.mjs
```

1. 在上一节的中断夹具上为首步留一个空的系统首条记录，并在已结束的回合后放入两种扩展。一种叫 `plugin:example-note`，正文是 `null`，携带物理区间引用 `[6,7]` 和插件自己的替换操作。另一种占用后来才有的 `developer/message`，正文里写一段独特文本。两条都标记 `ignorable: true`。 [共享夹具](../../tests/contract.mjs)
2. 恢复后检查两条记录分别成为 `plugin:plugin:example-note` 和 `plugin:developer/message`。由于前面补入回合终态，它们在 V4 的事件序号都加一。物理区间展开后，扩展的引用坐标仍是 4、6、7。同时检查原来的标题引用从 8 移到 9，仍指向同一个用户消息。 [Go 物理入口](../../go/cmd/dsh/sdk_native_timeline.go) · [TypeScript 物理入口](../../ts/sdk-native-timeline.ts)
3. 展开持久层边界上的扩展数据。Go 在编解码时保留原始 JSON 正文，TypeScript 保留解析出的 JSON 值。两端只把空事件正文送进已有运行时投影，发布迁移结果时再带回不透明数据。再次恢复或构建模型消息时，扩展信封没有普通消息的替换权限。 [Go 迁移](../../go/cmd/dsh/sdk_native_migrate.go) · [TypeScript 迁移](../../ts/sdk-native-migrate.ts)
4. 替换扩展夹具后重复打开。未知且未标为可忽略的类型直接拒绝。把扩展改成已知的 `session/title` 并保留 `ignorable: true`，用 `null` 正文确认它仍触发标题校验。两份 V3 源文件不变，对应 V4 路径均不存在。 [原版 V4 校验](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/validation.ts#L52)
5. 让另一端从 V4 继续一轮，确认回环请求携带一次旧用户正文，没有插件探针。经 Magpie 的 `kimi/k3.1-pro` 复做纯文本和压缩两条交接时，原版均能接手迁移后的日志，模型读回正常历史的合成代号，代理只在迁移后的实际提示见到 HTTP 请求。

## 88. 旧消息块何时能进入模型请求

上一节给整条旧扩展事件改名，本节只转换已知消息正文中声明的块。V3 发布时还没有 V4 的原生工具变更块。迁移阶段根据冻结的 V3 块类型区分语义，Messages 序列化阶段再决定哪些消息能够入模。 [原版正文转换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/content.ts#L21) · [原版 Messages 序列化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L61)

```sh
npm run lesson -- 93

dsh_release_modules=/path/to/fixed-release/node_modules
DSH_TEST_GOAL_BIN="$dsh_release_modules/@deepseek-ai/dsh/lib/bin.js" \
DSH_TEST_GOAL_NODE="$dsh_release_modules/.bin/node" \
node --test --test-name-pattern '^chapter 93 Original ' tests/contract.mjs
```

1. 先用回环模型写入一条用户提示。从文件找出同一消息的入队副本及 `user/message`。复制成 V3 合成档时在这两处附加 `{ type: 'tool-addition', toolName: 'not_a_tool_definition' }`，带一个嵌套元数据字段和自有的 `__proto__`。
2. 执行 `session/resume`，确认无新增模型请求。两端对消息的正文数组逐项检查，保持已知块，把额外块的类型转为 `plugin:tool-addition`。在两处查同一个结构，确认文本、工具名称及嵌套字段保留。旧文件字节相同。 [Go 转换](../../go/cmd/dsh/sdk_native_v3_message.go) · [TypeScript 转换](../../ts/sdk-native-v3-message.ts)
3. 再交一条普通提示。接纳有回执，随后 `turn/end:error` 报 `UNSUPPORTED_CONTENT`，错误指出 `plugin:tool-addition`。回环服务没有收到这轮请求。对照上一阶段的整条不透明扩展，那里扩展不进入消息面，这里的块属于已经接纳的消息。
4. 查看保存的历史工具定义。工具参数 schema 内的 `parameters.deferLoading` 和示例 JSON 原样保留。另开一个隔离目录，将 `deferLoading: false` 放在工具定义外层。恢复此档会直接失败，回环请求数不增，V4 路径不存在。 [原版工具字段检查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/content.ts#L70)

## 89. 旧系统提示怎样在续轮前重建

第 93 阶段区分了可持久化内容与可发送内容。某些已发布 V3 和 V4 记录有完整系统正文但缺少 `source.sections`。原版的系统提示投影把它记为待重建，恢复在这里仅恢复日志状态。第一次真正组装请求时，系统提示服务从当前配置生成重置，替换现有消息面中的系统首条记录。 [原版投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/projection.ts) · [原版重建](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/index.ts#L835)

```sh
npm run lesson -- 94
```

1. 在 V3、V4 各保存一条无片段列表的系统消息。夹具的 ID 使用历史系统晋升生成的样式，文本留首尾空格。先用 `session/resume` 打开它，观察回环计数为零，原正文完整留在 V4。
2. 再提普通提示。找到唯一一条新系统消息，检查 `reset: true`，以及 `surfaceOp` 和 `sourceEventSeqs` 都指向旧首条记录的序号 2。模型请求不含旧提示。Go 更新 `sdkSystemState`，TypeScript 更新 `SystemState`，各自从自己的消息面找要替换的节点。 [Go 系统重放](../../go/cmd/dsh/sdk_system_prompt.go) · [TypeScript 系统重放](../../ts/sdk-system-prompt.ts)
3. 换固定原版或另一课程端恢复，核对新日志前缀和零调用。真实 Magpie 用例让两端分别把当前系统指令与正常旧用户历史交给 `kimi/k3.1-pro`。两次请求均读回合成代号，随后原版可打开两份记录。

## 90. V2 请求头怎样迁移成系统消息

V2 的系统提示保存在请求头。迁移先在首个 `step/start` 后放入空系统节点，再将发生变化的旧系统文本写成替换事件。原版的确定性合成 ID 取源会话 ID、源事件序号及事件名。课程按两个相邻版本转换，最后发布 V4。 [原版 V2 迁移](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v2-to-v3/src/migration.ts#L45)

```sh
npm run lesson -- 95
```

1. 把普通用户消息和带 `header.system` 的请求头保存在 `session.v2.jsonl`。恢复后检查 `agentPreset` 从 `code` 迁移成 `ptc`，两条系统节点分别锚定首个 step 和旧请求头的时间。检查标题引用从 4 到 5，仍指向同一个消息。
2. 准备同样的夹具，将变化的请求头移出开放 step。恢复时应拒绝发布 V4，两份实验里的 V2 源字节都保留。 [Go V2 转换](../../go/cmd/dsh/sdk_native_v2.go) · [TypeScript V2 转换](../../ts/sdk-native-v2.ts)
3. 原请求头的旧系统字段、空工具列表、空默认项从 V4 请求头清除。提交续轮后，第 94 阶段的重建逻辑使用当前配置。两端添加的工具定义通过 `developer/message.data.headerSeq` 指到前一条请求头。按磁盘零起始序号查到这条引用，再换原版核对能否接手。
4. 在隔离夹具模拟较早课程写出的自引用。把开发者事件的 `headerSeq` 换成自己的序号，保证前一条仍为请求头。两端恢复时按前条请求头校验新增工具，磁盘旧前缀仍保留。新写出的日志对齐原版的真实引用。

## 91. V1 助手分片怎样并入消息

V1 在助手消息前保存一段分片。打包行有 `seq0` 和 `dt`，同一物理行代表多个事件。原版沿 `transformReleasedRun` 维护此次回答的源序列，`transformMessage` 检查完整引用并在 V2 消息里保存流。 [原版打包解码](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v0-to-v1/src/codec.ts#L201) · [原版分片引用](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v1-to-v2/src/migration.ts#L258)

```sh
npm run lesson -- 96
```

1. 让一条物理行保存 `PACKED_`、`HIS`，下一条普通分片追加 `TORY`，然后结束流。完成消息的引用覆盖从压缩行首事件到结束分片的所有源序号。
2. 恢复后找到 V4 的助手消息。它的 ID 和文字保持原值，`stream` 保存同索引的三段文本及两个时间差。旧分片已嵌入流，标题仍指向原先的用户消息。 [Go V1 转换](../../go/cmd/dsh/sdk_native_v1.go) · [TypeScript V1 转换](../../ts/sdk-native-v1.ts)
3. 再开隔离目录，删掉引用列表末尾对应结束分片的坐标。恢复失败时 V1 源字节保持且无 V4 目标。正常档则换端续轮，确认历史助手正文只出现一次，并在真实 Kimi 请求复做。

## 92. V0 平铺消息怎样恢复身份

V0 可以用无版本后缀的 `session.jsonl`。旧用户记录只有正文和来源，助手记录的模型来源与正文都在事件数据顶层。原版用源会话 ID 和事件序号生成缺失的身份，再把两条消息带过后续格式迁移。 [原版归一化](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v0-to-v1/src/migration.ts#L343)

```sh
npm run lesson -- 97
```

1. 建一份独立的 V0 日志，保留 `turn/start.trigger`、旧的 `request/header.header.messagePrefix` 和两条平铺消息。它本身没有用户输入的 Inbox 收据。
2. 恢复后查看形如 `legacy-message:v0-flat:2` 的合成用户 ID。助手也获得自己在 V0 的源序号，模型来源被写入消息。标题引用随 V2 插入空系统首节点后移一位。 [Go V0 转换](../../go/cmd/dsh/sdk_native_v0.go) · [TypeScript V0 转换](../../ts/sdk-native-v0.ts)
3. 续轮的实际请求只含一次旧用户及旧助手正文。夹具中的 `messagePrefix` 仅供旧请求存档，从最终请求里排除。最后把历史请求原因改成 `fallback`，确认三端拒绝发布并保留 V0 源档。

## 93. 带继承历史的 V3 边界怎样移动

前面的 V3 夹具没有继承数据。这次从已有的继承前缀打开会话，V3 用 `session/end-seed {inherited: true}` 标出边界。原版转换器分别维护源坐标和目标坐标，用最后一条继承标记定位截点。插入一条回合终态后，目标截点也向后移一格。 [原版继承边界变换](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/migration.ts#L77)

```sh
npm run lesson -- 98
```

1. 创建一份带 `isSeeded: true`、`parentSession` 的 V3 夹具。继承部分重复第 91 阶段的回合中断情形。保存完整旧日志，找出源序号 12 的继承标记。
2. 恢复后核对父会话 ID 保留，标记为序号 13、时间仍为 112。标题原先引用 8，迁移后引用 9。提交新提示并验证原来的历史用户消息只在模型请求中出现一次。 [Go 迁移](../../go/cmd/dsh/sdk_native_migrate.go) · [TypeScript 迁移](../../ts/sdk-native-migrate.ts)
3. 制作缺少继承标记的版本，检查三端恢复都失败、V4 路径不存在、V3 源字节保留。再让固定原版读取成功生成的 V4。这个实验恢复已有继承历史，后续独立验证子代理目录、父子文件关系及 fork 创建。

## 94. 旧父会话怎样补齐子会话目录

持久化层可从保留的子文件提供历史证据。原版先确定直接子会话及其最新文件，再看继承边界之后是否有可解释的唯一描述。父会话迁移使用这份证据，子文件仍留在原来的代际。 [原版收集过程](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/catalog-migration.ts#L27) · [描述压缩为目录条目](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/facts.ts#L14)

```sh
npm run lesson -- 99
```

1. 建一个只有 header 的 V3 父档，为它留下三个直接子文件。较早的子文件保留自己的一条描述，两份同时间子文件只有 header。再放入属于另一个父会话的文件。
2. 恢复父档后，较早的目录条目保留 `continuable` 和标签，另外两个写成 `unknown`，同时间按 ID 排序。宿主请求未触发模型。检查子文件及原父 V3 文件的字节和当前生成的 V4。 [Go 目录迁移](../../go/cmd/dsh/sdk_native_catalog.go) · [TypeScript 目录迁移](../../ts/sdk-native-catalog.ts)
3. 重新做一份父档，提前写入一个与保留子文件创建时间冲突的目录条目。恢复失败，V4 路径不存在。把两份原文件和恢复前的字节比较。
4. 直接调用 SDK 恢复 V3、V4 子会话。在 POSIX 夹具中先由测试进程持有子文件的写入锁。三端均在写锁争用前要求恢复其根会话。比较回执、零模型请求、旧文件字节及是否发布新代际。 [原版 SDK 准入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L708)
