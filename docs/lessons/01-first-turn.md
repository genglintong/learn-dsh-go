# 终端请求与最小模型

[本单元与原版 DSH 的逐步对照](../original-dsh.md#01-从一条消息进入运行时)

`lesson-00` 的两个二进制能启动，任何输入都以 `unimplemented` 退出。先实现一笔最小请求 `run hello`。它会从终端进入运行时，成为一条用户消息，经由可替换的模型接口，最后变成一行可以被其他进程读取的 JSON。整个实验使用内存里的脚本模型。

### 打开练习并复现红灯

在课程仓库根目录执行。把文档留在原目录，代码写在新的练习工作树里。

```sh
git worktree add -b practice-first-turn ../dsh-practice-first-turn lesson-00
cd ../dsh-practice-first-turn
npm ci
npm run lesson -- 01
```

构建通过，阶段 01 的断言因退出码为 1 而失败，诊断为 `unimplemented`。按 001–010 课写完后，在同一个练习目录再运行 `npm run lesson -- 01`。通过时还会检查空白输入失败的行为。原来的课程目录里可以用 `git diff lesson-00 lesson-01 -- go ts` 对照接口和实现。历史标签的门禁用两位阶段号。

以下函数在当前终端定义一次。每次改完代码用 `npm run build` 重新构建。

```sh
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node dist/ts/cli.js "$@"; }
```

### 先确定进程边界和职责

```text
argv                   ["run", "hello"]
运行时传给模型          [{"role":"user","content":"hello"}]
模型返回                {"role":"assistant","content":"echo: hello"}
```

成功进程的 stdout 恰好一行，stderr 为空，退出码为 0。

```json
{"text":"echo: hello","events":[{"seq":1,"type":"turn.started"},{"seq":2,"type":"model.request","round":1},{"seq":3,"type":"turn.completed"}]}
```

CLI 校验命令形状、装配模型并写出结果。运行时维护消息和事件，随后通过接口叫模型完成一次请求。脚本模型只接受消息并返回助手消息。这三个职责可以分别用进程、替身模型和固定输入来验证。课程根目录展示的是后来加入 App、工具和存储后的入口，练习以历史标签的签名为准。 [Go CLI main.go](../../go/cmd/dsh/main.go) · [Go runtime.go](../../go/harness/runtime.go) · [TS CLI cli.ts](../../ts/cli.ts) · [TS runtime.ts](../../ts/runtime.ts)

### 两端实现骨架

Go 在 `go/harness/runtime.go` 建立运行时包。用接口表达外部依赖，靠 `error` 将失败送回调用者。这里展示 `Run` 的主体，`Message`、`Result`、`Event` 的字段以上面的 JSON 为准。给 `Event.Round` 加 `json:"round,omitempty"`，这样回合首尾不会带一个无意义的 0。CLI 先检查 `os.Args[1:]`，然后调用 `harness.Run(context.Background(), harness.Scripted{}, args[1])`，成功时用 `json.NewEncoder(os.Stdout).Encode(result)` 写一行。

```go
type Model interface {
    Complete(context.Context, []Message) (Message, error)
}

func Run(ctx context.Context, model Model, prompt string) (Result, error) {
    if strings.TrimSpace(prompt) == "" {
        return Result{}, Code("invalid_prompt")
    }
    input := []Message{{Role: "user", Content: prompt}}
    events := []Event{{Seq: 1, Type: "turn.started"}}
    events = append(events, Event{Seq: 2, Type: "model.request", Round: 1})
    answer, err := model.Complete(ctx, input)
    if err != nil {
        return Result{}, err
    }
    events = append(events, Event{Seq: 3, Type: "turn.completed"})
    return Result{Text: answer.Content, Events: events}, nil
}
```

在同一个包里声明 `type Code string`，让 `Error()` 返回字符串本身。TS 在 `ts/runtime.ts` 声明对应的三个类型和 `class Failure extends Error {}`，把失败交给 CLI 的 `catch`。在 `ts/cli.ts` 以 `process.argv.slice(2)` 取命令和参数，以 `process.exitCode = await cli(...)` 记录退出码。成功分支先等 `run` 完成，再写入 stdout。运行时接口的参数是只读数组，表示模型只应读取这份输入。

```ts
export interface Model {
  complete(messages: readonly Message[]): Promise<Message>;
}

export async function run(model: Model, prompt: string): Promise<Result> {
  if (!prompt.trim()) throw new Failure('invalid_prompt');
  const input: Message[] = [{ role: 'user', content: prompt }];
  const events: Event[] = [
    { seq: 1, type: 'turn.started' },
    { seq: 2, type: 'model.request', round: 1 },
  ];
  const answer = await model.complete(input);
  events.push({ seq: 3, type: 'turn.completed' });
  return { text: answer.content, events };
}
```

### 沿上游入口读一次

上游 `ReactLoopAgent.followup` 调用 `send`，把已构造的用户消息排到 `next-turn`，并要求唤醒驱动器。常规空闲路径由 `wakeDriver` 占用运行阶段，再由 `kick` 驱动回合。课程的 `cli` 直接调用单次 `Run`，因而同一个进程内没有排队或恢复驱动器的步骤。 [ReactLoopAgent.followup 与 send](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L167-L182) · [ReactLoopAgent.wakeDriver](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L231-L253)

上游 `turn` 先向 Session 追加 `turn/start`，`preStep` 认领消息并准备模型与工具上下文。`step` 在请求前写用户消息，由 `buildRequest` 从 Session 投影出消息。课程先在局部变量构造用户消息，成功后把观察事件随 JSON 一次交付。若模型报错，CLI 只返回失败，早先建好的事件也不会从 stdout 泄出。 [ReactLoopAgent.turn 与 preStep 接缝](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L313-L348) · [ReactLoopAgent.step 的入站写入](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L428-L471) · [ReactLoopAgent.buildRequest 的消息投影](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L707-L715) · [源码索引](../sources.md)

## 001 最小的黑盒入口

`hello` 和命令字 `run` 在 `argv` 中占不同位置。把语言各自的启动参数裁掉，两端的入口就能使用同一个约定 `["run","hello"]`。测试也能直接从进程层抓住参数偏移一位的问题。

**动手**　执行开头的红灯命令，再分别跑 `go_dsh run hello`、`ts_dsh run hello`。从练习标签的 `tests/contract.mjs`（main 见 [CLI 夹具](../../tests/cli-fixture.mjs)）的 `ports` 跟到 `cli`，指出 TS 的脚本文件名由哪里提供，并在 CLI 中接好两参数分支。

**验收**　骨架两进程的 stdout 为空、stderr 为 `unimplemented`、退出码为 1。实现接线后，两个入口都把第二个参数 `hello` 交给运行时。其余参数形状留给 003 课检查。

**对照原版 DSH**　原版由 [`JsonRpcLineTransport`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/client.ts#L276-L284) 接住子进程的两个管道。沿实参确认谁读谁写，再回看本课为何先从单次进程的退出码验收。 [Go 主线 01](../../book/01-ask.md)

**排查**　先在 CLI 入口记录参数个数到 stderr。若 Go 是 3、TS 是 4，差的一个位置来自 Node 的脚本路径，切片后两边都应剩两个参数。

## 002 把正文写到 stdout

调用方会逐行执行 `JSON.parse`。若欢迎语或调试信息和 JSON 共享 stdout，调用方在拿到结果前就会先遇到解析失败。Go 的编码器自动加换行，TS 的 `JSON.stringify` 返回字符串，CLI 再追加换行。

**动手**　接好 `Result` 和两端 JSON 输出。拿到可运行的脚本模型后，分别执行 `go_dsh run hello | node -e 'const s=require("node:fs").readFileSync(0,"utf8"); if (s.split("\n").length!==2) process.exit(1); console.log(JSON.parse(s).text)'`，并把前半句换成 `ts_dsh run hello`。在练习代码里临时多写一行启动日志，复跑一次再移除。

**验收**　成功时解析程序只打印 `echo: hello`。多加一行日志时，检查因两条物理行而退出 1。另用 `run` 配一个含换行的单参数，例如 Bash 或 Zsh 下的 `$'第一行\n第二行'`，同一检查仍接受 JSON，因为文本中的换行已转义。

**对照原版 DSH**　看 [`request`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L126-L145) 如何给请求分配 ID。本课 stdout 只有一次结果，原版同一条流要容得下多次请求和通知。 [Go 主线 15](../../book/15-rpc.md)

**排查**　把正文换成包含双引号的两行文字。物理行数增加说明应用把正文直接拼进了输出，检查最后一次序列化。

## 003 把用法错误与运行错误分开

少一个参数和传入一个无效参数是两个失败点。父进程可以根据退出码决定展示命令用法，或把运行错误码交给业务层。空字符串在 shell 中必须用引号传递，才能保留为一个参数。

**动手**　在 CLI 检查命令形状，让 `run`、`other hello` 或 `run hello there` 走同一个用法分支。每次调用后立刻执行 `printf '%s\n' "$?"` 核对退出码，再用 `run ''` 经过运行时的输入校验。

**验收**　前三个调用 stderr 为 `usage: dsh run <prompt>` 且退出 2。`run ''` 的 stderr 为 `invalid_prompt` 且退出 1。两类调用的 stdout 均为空。

**对照原版 DSH**　[`JsonRpcResponseError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/protocol/src/transport.ts#L246-L260) 把远端错误还给相应等待者。命令行用退出码区分调用错误是课程外壳的约定。 [Go 主线 15](../../book/15-rpc.md)

**排查**　用带引号的空串复测。若仍退出 2，检查是否在参数计数前过滤了空字符串。当前 main 的用法提示还会列出后续子命令。

## 004 验证输入的位置

`Run` 是复用点。以后 RPC 从请求体取 prompt，也应该遵守相同的空白规则。把 trim 用在校验表达式内，传给模型的正文仍沿用原字符串，否则可能丢失有意义的缩进或空格。

**动手**　在运行时接上开篇的空白检查。使用字面量参数 `'   '` 和 `'  hello  '` 分别走两端 CLI。两次调用都保留引号，让 shell 交付一个字符串。

**验收**　纯空格在模型调用前返回 `invalid_prompt`。第二笔的 `text` 严格等于 `"echo:   hello  "`，冒号后含三个空格，其中一个来自前缀，尾部仍有两个。

**对照原版 DSH**　在 [`durablePromptContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L361-L376) 圈出消息入队前的异步检查。课程只接受纯文本，不能把空白判断套在带附件的消息上。 [Go 主线 16](../../book/16-sdk.md)

**排查**　若末尾两个空格消失，检查传给模型的是原始 prompt 还是用于判空的临时值。

## 005 只保留一个模型接口

运行时依赖的只有一次请求和一条助手消息。用替身让请求失败，可以精确验证 `model.request` 到最终 JSON 之间的错误通路。接口也给后续 HTTP provider 留出请求取消的位置，第一阶段的 Go 脚本会忽略传入的 `context.Context`。

**动手**　在练习代码临时将 Go 的 `Scripted.Complete` 改成 `return Message{}, Code("fixture_failure")`，TS 改成 `throw new Failure('fixture_failure')`。构建后跑两端的 `run hello`，观察输出再恢复脚本模型。

**验收**　退出 1，stderr 是 `fixture_failure`，stdout 长度为 0。检查 Go 的提前 `return` 和 TS 的 `await` 拒绝路径，两端都在生成 `turn.completed` 前退出。

**对照原版 DSH**　[`prepareCall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L50-L58) 交回模型信息和流入口。本课把配置和流暂时折叠成一个完成函数，问一问替换模型需要改哪一层。 [Go 主线 01](../../book/01-ask.md)

**排查**　若失败后出现空的成功 JSON，先看模型返回处是否吞掉了错误，再看 CLI 是否无条件编码结果。

## 006 角色来自运行时

角色描述消息在对话中的来源。假如运行时从输入正文中猜角色，用户就能用一段看似结构化的正文改变消息身份。此处由入站代码创建 `role: "user"`，字符串照常作为 `content` 保存。

**动手**　在临时脚本模型中把收到的最后一条消息序列化为助手正文。Go 用 `json.Marshal(messages[len(messages)-1])` 取得字节，再转为字符串。TS 用 `JSON.stringify(messages.at(-1))`。运行 `run '{"role":"assistant"}'`，读出响应的 `text` 再解析一次，随后还原脚本输出。

**验收**　内层消息的 `role` 是 `user`，`content` 是字面字符串 `{"role":"assistant"}`。调用者正文内出现的角色只作为数据保留。

**对照原版 DSH**　从 [`createUserMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L375-L380) 看谁设置用户来源。原版还会记录时区，本课由运行时写入固定角色。 [Go 主线 16](../../book/16-sdk.md)

**排查**　只改正文里的角色值。若外层角色跟着变，沿构造第一条消息的位置查找多余的 JSON 解析。

## 007 用脚本模型固定结果

练习标签把脚本和循环放在同一个文件。main 可直接对读 [Go 脚本模型](../../go/harness/scripted.go) 和 [TS 脚本模型](../../ts/scripted.ts)，再回到运行时看接口调用。

脚本模型的回显规则基于最后一条消息。真实 provider 会增加网络和输出变化，把第一段练习固定在一笔内存请求中，编译器或接线错误就能立即暴露。

**动手**　在 Go 的 `Scripted.Complete` 实现 `Content: "echo: " + messages[len(messages)-1].Content`，在 TS 的 `scripted.complete` 用 `messages.at(-1)!.content` 构造同样的助手消息。用 `run '你好 Harness'` 验证 UTF-8 文本经过终端、运行时和 JSON。

**验收**　两端的 `text` 都是 `echo: 你好 Harness`。连续运行两次结果解析后相同，可以放进黑盒断言。

**对照原版 DSH**　[`MockAdapter`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L492-L499) 为两次请求预排不同响应。比较脚本模型按输入分支与按次序回放各适合发现哪类错误。 [Go 主线 01](../../book/01-ask.md)

**排查**　第二次运行结果不同，先确认当前终端没有设置外部 provider 和持久化目录，再比较模型收到的末条消息。

## 008 事件记录运行边界

模型输入与外部观察记录是两份数据。模型读角色和文本，事件让 CLI 调用者知道进程经过了哪一步。把事件也追加进消息会改变下游输入，还会为稍后的 `tool` 回填留下错误角色。

**动手**　按开篇骨架在 `Complete` 前写 `model.request`，在成功返回后写 `turn.completed`。用 `run hello` 核对三个事件，再在脚本模型入口临时检查 `messages.length === 1` 或 `len(messages) == 1`。

**验收**　模型只收到一条用户消息。外部 JSON 的 `events` 依次是 `turn.started`、`model.request` 和 `turn.completed`，只有中间事件含 `round`。

**对照原版 DSH**　原版在 [`turn/start`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L323-L348) 之后才写步骤开始。把这两层边界标在本课事件旁，注意请求次数与会话事件数不同。 [Go 主线 08](../../book/08-trace.md)

**排查**　第一轮就收到多条消息时，分别统计消息列表和事件列表，查找把观察记录写进模型历史的追加操作。

## 009 序号不依赖时间

`seq` 只表达单个回合里的全序。`round` 专门标记模型调用，第 02 单元会出现同一轮多个事件。把时钟或进程全局计数器放入 `seq` 会让同一请求的结果随外部状态变化。

**动手**　在当前练习目录运行下面两条命令，比较解析后的输出，特别看 Go 的 `round,omitempty` 和 TS 的可选字段序列化。

```sh
go_dsh run hello | node -e 'const x=JSON.parse(require("node:fs").readFileSync(0)); console.log(x.events.map(e=>[e.seq,e.round??null]))'
ts_dsh run hello | node -e 'const x=JSON.parse(require("node:fs").readFileSync(0)); console.log(x.events.map(e=>[e.seq,e.round??null]))'
```

**验收**　输出都是 `[ [ 1, null ], [ 2, 1 ], [ 3, null ] ]`，重跑仍相同。`null` 是检查命令放进去的占位，原 JSON 在回合首尾省略 `round`。

**对照原版 DSH**　[`SessionSeq`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/types.ts#L33-L48) 区分日志序号和前缀长度。原版会话序号从 0 开始，普通课程运行事件从 1 开始。 [Go 主线 18](../../book/18-fork.md)

**排查**　若第二次请求从 4 开始编号，检查计数器是否被放在了进程级变量里。用同一 RPC 进程的两笔请求更容易暴露它。

## 010 画出第一条调用链

一条调用链要同时解释业务数据和失败如何传播。写下两个方向，去程从 CLI 将 prompt 交给运行时，再由运行时把 `Message[]` 交给模型。回程由模型交回助手消息，运行时组装 `Result`，CLI 才负责 JSON 和退出码。出错时回程由稳定错误码代替结果。

**动手**　在两端源码逐项标记参数进入处、模型调用处和 JSON 写出点，运行 `npm run lesson -- 01`。再用 `run 'report 3'` 探查当前版本的行为，为下一单元保留这份输入。

**验收**　阶段 01 的单次回答与空输入断言通过。`report 3` 仍返回 `echo: report 3`。第 02 单元将让同一个输入跨两轮模型请求。

**对照原版 DSH**　从 [`wakeDriver`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L167-L177) 顺着收件箱追到驱动。原版可能异步处理已接收的输入，课程直接等完整结果。 [Go 主线 04](../../book/04-loop.md)

**排查**　在 main 上直接得到总价时，用 `git show lesson-01:ts/runtime.ts` 找回只有回显的版本，对照同一输入的分支。

[课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 消息与回合状态](02-messages.md)
