# 用进程重启理解 Session

[本单元与原版 DSH 的逐步对照](../original-dsh.md#05-session-的可恢复性来自哪里)

第 040 课可以按配置装配工具。输入 `remember 合成订单` 时，模型能给出回复，但退出进程后，下一个 `recall` 感知不到上一次请求。本单元把同一个会话交给三个独立进程，要求第三个进程还能复原前两个进程提交的消息。

## 实验与起点

在仓库根执行下面的命令，再进入练习目录。保留当前工作树阅读本页。使用 [Go App](../../go/harness/app.go)、[Go Run](../../go/harness/runtime.go)、[TS App](../../ts/app.ts)、[TS run](../../ts/runtime.ts) 对照双端实现，共用断言见 [共享契约](../../tests/course-contract.mjs)。

```sh
git worktree add --detach ../dsh-practice-session lesson-04-start
cd ../dsh-practice-session
npm ci
npm run lesson -- 04
```

起点能构建。第 04 阶段在 `recall` 的文本断言失败，实际为 `echo: recall`，期望含前一个进程的记忆。写到 050 后重跑 `npm run lesson -- 04`。对照 main 时直接在课程根目录运行 `npm run lesson -- 045`。

在任一已构建的目录定义这两个函数。练习在新终端进行，先清掉可能影响脚本模型的环境设置。

```sh
unset DSH_STORE DSH_SESSION DSH_PROFILE DSH_PROVIDER DSH_EXTENSIONS DSH_MAX_ROUNDS
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node ./dist/ts/cli.js "$@"; }
dsh_session_lab="$(mktemp -d)"
```

这笔实验从 [第 041 课](#041-退出后上下文丢失) 的空会话开始。进入持久化阶段后，固定使用 `$dsh_session_lab/demo`。一路保留记录，最后从具体文件中取出两份互相独立的数据。

| 运行位置 | 模型第一次请求看到的消息 | 提交后在 demo 中可见 |
| --- | --- | --- |
| Go 运行 `remember 合成订单` | 当前 user | `00000001.json` |
| TS 运行 `recall` | revision 1 的 user、assistant，再加当前 user | 再加 `00000002.json` |
| Go 运行 `recall` | revision 1 和 2 的消息，再加当前 user | 再加 `00000003.json` |
| 任一端运行 `replay demo` | 无模型请求 | 已有文件保持原样 |

## 041 退出后上下文丢失

脚本模型对 `remember` 返回普通 echo。它在处理 `recall` 时会遍历本次模型请求收到的历史消息。独立进程都从新堆开始，即使使用同一个可执行文件，上一份消息切片也已退出生命周期。

**动手**　保持 `DSH_STORE` 未设置，依次执行 `go_dsh run 'remember 合成订单'`、`go_dsh run recall` 和 `ts_dsh run recall`。

**验收**　第一条文本是 `echo: remember 合成订单`，后两条在起点 tag 是 `echo: recall`，在已实现记忆查找的参考 tag 是 `recall: (empty)`。无 store 的回忆动作正常完成，事件仍是 `turn.started → model.request → turn.completed`。

**对照原版 DSH**　[`static create`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L366-L374) 可以接收种子事件。缺少种子时，新实例无法从一个相同名字凭空推回那句话。 [Go 主线 09](../../book/09-store.md)

**排查**　先关掉存储再试第二个进程。此时还能读到旧记忆，优先检查继承的环境变量和实际运行目录。

## 042 固定 session 命名规则

session 是磁盘路径最后一个分量。先在 App 校验选择值，再在 Journal 校验公开 IO 入口。后一个校验覆盖 `replay` 这条直接走 Journal 的调用链。Go 使用 `^[A-Za-z0-9_-]{1,64}$`，TS 使用同一字符集和长度。

**动手**　在两端分别运行 `DSH_STORE="$dsh_session_lab" DSH_SESSION=../escape go_dsh run hello`，再把 session 改为 `check-1`。用 `ls "$dsh_session_lab"` 检查发布的目录。

**验收**　非法选择退出 1，stdout 为空，stderr 为 `invalid_session`。合法选择产生 `check-1/00000001.json`，留给主实验使用的 `demo` 此时还未创建。

**对照原版 DSH**　[`sessionDir`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/paths.ts#L80-L88) 用编码后的标识组成路径。课程选择限制名字字符集，两者都要避免把任意目录交给会话参数。 [Go 主线 09](../../book/09-store.md)

**排查**　非法名称若已创建目录，沿路径拼接往前找校验点。运行与重放要在接触文件系统前共用命名规则。

## 043 让 App 管理 Session IO

App 先确定 session、读完连续的记录，再按 revision 顺序展平消息。模型拿到的是消息数组与工具定义。磁盘路径、会话名和第几个 revision 由 App 与 Journal 管理。这样两个 provider 共享同一个历史来源。

**动手**　把原 CLI 里直接调用 runtime 的代码移到 App。Go 在 `boot` 把 model、registry、rounds、`Journal{Root: os.Getenv("DSH_STORE")}` 和 session 交给 `App`。TS 用 `process.env.DSH_STORE` 决定是否构造 Journal，再传给 `new App`。CLI 的 `run` 与 `replay` 都调用同一个 App。构造 Journal 时参照 [Journal 实验](06-journal.md)。

Go 的 `history` 是 `[]Message`，`records` 来自启用 store 时的 `app.Journal.Load(session)`。读盘返回错误时直接退出 `Run`。

```go
for _, record := range records {
    history = append(history, record.Messages...)
}
draft, err := Run(ctx, app.Model, app.Registry, history, prompt, app.Rounds)
if err != nil {
    return Result{}, err
}
```

TypeScript 在 `App.run` 中校验 session 后加载可选的 Journal。

```ts
const records = await this.journal?.load(session) ?? [];
const history = records.flatMap(record => record.messages);
const draft = await run(this.model, this.registry, history, prompt, this.limit);
```

**验收**　两端 `run/Run` 选择相同 session 后，把同一顺序的历史交给 runtime。可以给本地 `Model.complete/Complete` 的第一轮加断点，确认第一轮数组的末尾是当前 prompt，前面是已有记录的消息。

**对照原版 DSH**　从 [`materializeCreateHeader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/persistence.ts#L192-L202) 看创建存储前先固定哪些信息。课程把加载和发布集中在 App，原版可更换持久化后端。 [Go 主线 09](../../book/09-store.md)

**排查**　断点处若有两条相同的当前 prompt，检查历史加载和本轮追加是否都写入了它。

## 044 只写新回合的消息

加载阶段会拼接每份文件的 `messages`。第二次提交若附带第一回合历史，第三次请求会两次见到第一笔记忆。runtime 必须同时交付当前文本、当前事件和本轮新增的消息。App 用加载时的长度定出下一 revision，先等 `Journal.commit/Commit` 成功，再把公开结果交回 CLI。

**动手**　把 runtime 的成功分支接成 Draft，然后在 App 用 `version=1`、`revision=已加载记录数+1` 和 Draft 组装记录。以下片段放在模型无需执行工具并已追加最终助手消息的分支内。

```go
emit(Event{Type: "turn.completed"})
return Draft{
    Result: Result{Text: answer.Content, Events: events},
    Messages: messages[len(history):],
}, nil
```

```ts
emit({ type: 'turn.completed' });
return { text: answer.content, events, messages: messages.slice(history.length) };
```

**验收**　在另建的临时 store 连续运行两次 `hello`，用 `replay demo` 或直接读两个文件。两份 `messages` 各有两项，第二份第一项的 `role` 为 `user`。CLI 成功响应仍只含 `text` 与 `events`。

**对照原版 DSH**　[`this.events.push`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/buffer.ts#L35-L49) 收到的是一批新事件。课程每次只写本回合新增消息，写入粒度和触发时机都不同。 [Go 主线 09](../../book/09-store.md)

**排查**　第二个文件若含四条消息，检查提交时是否把模型看到的完整历史直接当成了本轮增量。

## 045 重启后恢复一条历史

收尾顺序是 runtime 完成本轮、App 提交、CLI 输出。写入命令成功返回后，回忆进程可以从同一个路径加载 `00000001.json`。参考实现的写文件和发布细节在 [第 055 课](06-journal.md#055-把文件同步放在发布之前) 展开。

**动手**　执行下面三条命令。第三条命令是新的 Go 进程。可以先按 048 实现脚本模型的 `recall`。若还未实现 Journal 发布，先在已构建的 main 目录观察磁盘形状。

```sh
export DSH_STORE="$dsh_session_lab"
go_dsh run 'remember 合成订单'
go_dsh run recall
```

**验收**　`$DSH_STORE/demo` 出现 `00000001.json` 和 `00000002.json`，第二条公开响应是 `recall: 合成订单`。revision 1 首条消息是 `{"role":"user","content":"remember 合成订单"}`。

**对照原版 DSH**　[`resume`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L447-L466) 检查等待恢复、已存在和正在创建的会话。课程通过重新 Load 隐式恢复，缺少这组服务端生命周期。 [Go 主线 16](../../book/16-sdk.md)

**排查**　读到空记忆时，先只看首个文件是否存在，再核对第二个进程使用的 store 和 session。最后才检查查找规则。

用 SDK 的图片实验再做一次重启。按序对照原始消息事件、指向某个图片位置的卸载事件、恢复后的模型请求。随后重新传同一张图，检查新位置如何参与请求。 [图片超限实验](../labs/sdk-parity.md#13-图片超限后的持久卸载)

## 046 让 TS 读取 Go 的记录

两种实现共享磁盘结构。测试应包含异构写入和异构读回。只比较各自在空目录的第一轮不会检查跨语言恢复，也无法发现 `tool_calls` 一类 wire 字段的形状偏差。

**动手**　本课与 045 分开验证语言接力。执行 `DSH_STORE="$(mktemp -d)"` 新建空目录并 `export DSH_STORE`，依次执行 `go_dsh run 'remember 合成订单'`、`ts_dsh run recall`、`go_dsh run recall`，把本目录留给后面的实验。

**验收**　两个 `recall` 都得到 `recall: 合成订单`。执行 `go_dsh replay demo` 可确认 revision 2 来自 TS 那次运行，三个记录的版本都为 1，revision 顺序为 1、2、3。

**对照原版 DSH**　[`decodeRow`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/row.ts#L58-L84) 处理 SQLite 行与编码。跨语言能读本课 JSON 文件，不代表能解析原版的压缩行。 [Go 主线 09](../../book/09-store.md)

**排查**　只在换语言后失败时，比较文件里的字段大小写、版本与角色。把同一个文件交回写入端可排除首次写入失败。

## 047 把不同会话分开

revision 只在一个 session 内排序。新命名空间的下一 revision 仍是 1，共享根目录无需加一个全局计数器。隔离由传给 Journal 的 session 决定。

**动手**　用 `DSH_SESSION=alice-demo go_dsh run 'remember 样例甲'` 和 `DSH_SESSION=bob-demo ts_dsh run recall` 写两个子目录，然后运行 `DSH_SESSION=alice-demo ts_dsh run recall`。

**验收**　Bob 为 `recall: (empty)`，Alice 为 `recall: 样例甲`。两个目录都有各自的 `00000001.json`，Alice 追加了 revision 2，默认的 `demo` 仍保留 046 的三个文件。

**对照原版 DSH**　查看 [`projectDir`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/paths.ts#L73-L88) 如何先定位项目，再定位会话。用同名会话切换工作目录，对比课程只按根目录和名字隔离的选择。 [Go 主线 09](../../book/09-store.md)

**排查**　让两个会话各写一次。两边都应从 revision 1 起步，若其中一边从 2 起步，计数范围越过了会话目录。

## 048 从真实 user 消息投影记忆

顺序表达同一会话的更新。脚本模型逆序找带 `remember ` 前缀的最新 user。历史中有助手和工具文本，其中即使出现同样前缀，也不能成为这条教学规则的输入。

**动手**　在 Go 的 `Scripted.Complete` 以及 TS 的 `scripted.complete` 中，在默认 echo 之前新增分支。仅在最后一项为 user 且文本等于 `recall` 时进入。Go 从 `len(messages)-2` 开始向前扫描，用 `strings.CutPrefix(content, "remember ")` 取值。TS 用下面这段在消息数组末尾向前找，再取内容。

```ts
const memory = messages.findLast(message =>
  message.role === 'user' && message.content.startsWith('remember '));
return {
  role: 'assistant',
  content: 'recall: ' + (memory ? memory.content.slice('remember '.length) : '(empty)'),
};
```

完成后继续 046 的默认 `demo`，先执行 `ts_dsh run 'remember 合成订单乙'`，再执行 `go_dsh run recall`。

**验收**　revision 4 的第一条消息是新记忆，revision 5 的文本为 `recall: 合成订单乙`。revision 1 的旧记忆仍可回放。

**对照原版 DSH**　[`runtime-context`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L442-L457) 说明用户角色还可能承载运行时补充信息。想按真实输入提取记忆，要再检查来源。 [Go 主线 16](../../book/16-sdk.md)

**排查**　让旧的助手正文也含 remember，再从最后一条 user 消息反向找。只按字符串匹配会把模型输出当作用户记忆。

## 049 让重放保持只读

`App.replay/Replay` 只加载正式记录。CLI 可以把它接到查询或调试界面，不会多执行一轮模型，也不会重复 dispatch。无 store 时的 `store_disabled` 让调用者区分功能未启用与启用后尚未有记录。

**动手**　在默认会话执行一次 `go_dsh run status`，然后将两端回放的 JSON 解析后比较。另跑一次 `DSH_STORE= ts_dsh replay demo`，对照关闭存储时的行为。

```sh
go_dsh replay demo > "$DSH_STORE/go-replay.json"
ts_dsh replay demo > "$DSH_STORE/ts-replay.json"
node -e 'require("node:assert/strict").deepStrictEqual(require(process.argv[1]), require(process.argv[2])); console.log(require(process.argv[1]).length)' \
  "$DSH_STORE/go-replay.json" "$DSH_STORE/ts-replay.json"
```

**验收**　两次回放都有六条记录，最后一条文本是 `catalog:ok`。最后一条包含已记录的工具事件，回放没有增加 revision。关闭 store 的调用退出 1，stderr 为 `store_disabled`。

**对照原版 DSH**　[`async read`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/sqlite.ts#L1118-L1131) 用头信息、偏移和长度读事件。把读记录与恢复一个可以执行动作的 Agent 分开，重放不应该再次调工具。 [Go 主线 09](../../book/09-store.md)

**排查**　回放前后各列一次正式文件。数量增加说明读取路径重新调用了提交逻辑，工具事件出现本身不能证明工具重跑。

## 050 从同一笔回合读取两种序列

`report 3` 有两轮模型请求。第一次的助手回复携带两次工具调用，第二次通过两条工具消息拿到结果。消息序列可直接作为下一轮历史。事件序列还记录模型请求和工具调用的时机。

**动手**　执行 `ts_dsh run 'report 3'`，用 `node -e 'const r=require(process.argv[1]); console.log(r.messages.map(m=>m.role)); console.log(r.events.map(e=>[e.seq,e.type,e.round]))' "$DSH_STORE/demo/00000007.json"` 检查本轮磁盘数据。

**验收**　角色依序为 `user, assistant, tool, tool, assistant`，两条工具消息对应 `call-1` 和 `call-2`。事件依序为 `turn.started, model.request, tool.request, tool.result, tool.request, tool.result, model.request, turn.completed`，两次 `model.request` 的 round 为 1 和 2。文本为 `catalog:ok | total:21`。

**对照原版 DSH**　对读 [`this.log.push`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L671-L684) 和 [`deriveMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L778-L796)。前者记录事件，后者推导请求，解释为什么事件比消息多。 [Go 主线 08](../../book/08-trace.md)

**排查**　从同一次调用挑出一个 ID。事件给出请求与结果两处，消息给出声明与回复两处，四处必须能相互关联。

## 上游源码对照

1. `Agent.step` 在第一次请求尝试前把接纳的用户消息追加到 session，并指定 `surfaceOp: 'append'`。课程把本轮 user 放入 runtime 的内存消息数组，成功提交后它才进入可恢复历史。失败时课程的 reader 看不到这一轮 user。 [Agent.step 的输入接纳](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L440-L460)
2. `Session.deriveMessages` 沿 surface 节点做投影，关注有消息语义的事件。单纯的 turn 边界不进入模型历史，surface 替换会让旧节点从投影中消失。课程直接将各成功 record 的 `messages` 拼接给模型，调试用的 `events` 独立保留。 [Session.deriveMessages](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L760-L798)

进阶可沿 [自动压缩](../labs/sdk-parity.md#21-上下文超限与自动压缩)、[原版会话交接](../labs/sdk-parity.md#82-原版会话文件怎样跨进程交接) 和 [旧版迁移](../labs/sdk-parity.md#86-旧-v3-会话怎样发布为-v4) 深入。

[上一单元 · 注册、权限与插件装配](04-composition.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 持久化边界与并发](06-journal.md)
