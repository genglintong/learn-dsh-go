# 01 第一次模型调用，谁负责按下发送键

把这个问题交给程序。**“一件 7 元，买三件多少钱？”** 模型很可能直接回答 21。现在把单价改成只有后台知道，或者让用户发完立刻取消。谁去查价？谁决定这次请求还值不值得发？这两件事归宿主程序管。整个 Agent 就从第一道决定长出来。

本章只做一次调用。读完要能自己写出 Go 函数的签名，用一个计数器证明某次请求**根本没有发出去**。先别配模型，也不用了解神经网络。

## 1　先找一次本不该发生的调用

在仓库根目录执行一次 `cd go`，以后所有本书命令都在这个目录运行。需要 Go 1.26.12 或更高版本。把下面两行分开执行，第二行应该失败。

```sh
go run ./cmd/learn 01
go test -v ./_work -run '^Test01'
```

第一行从参考实现生成两个可以改的文件。打开 `_work/01_ask.go`，找到 `TODO`，再看同目录的 `01_ask_test.go`。如果你第一次用 Go，`_test.go` 是测试文件，`-run` 后面是测试名的筛选条件。`go test` 会先编译，再运行被选中的测试。正常的起点会出现以下提示。

```text
空输入应在调用前被拒绝，调用次数 1，错误 <nil>
```

先停在这里。谁调用了谁？测试造了一个函数，里面有一句 `calls++`。起点把收到的任何字符串都转给这个函数，连空格和制表符也转过去了。把返回值改成空字符串，计数仍然是 1。这个小细节以后也用来查重复扣款、工具越权和取消后仍然写文件的问题。

## 2　把模型当成一个有成本的依赖

合上参考答案，试着在纸上写下需要的最少信息。输入要有提示词，调用要能被取消，远端也可能返回错误。对应的 Go 类型已经摆在练习文件里。

```go
type Complete func(context.Context, string) (string, error)
```

`Complete` 是一个函数类型。`Ask` 把符合这个签名的函数当作参数，调用时写 `model(ctx, prompt)`。测试函数闭包里能看见外面的 `calls`，所以不用全局变量或真正的 HTTP 服务就能检验副作用。第 6 章才把网络放进这条链。

第一次读 Go 的同学可以把 `ctx` 理解为随请求传下去的停止信号。调用者拥有取消权。宿主检查一次，再把同一份信号传给下游。重新造一个 `context.Background()` 会让下游听不见上游的取消。

## 3　把检查放在副作用前面

阅读起点中现成的 `checkPrompt`。先判空，再返回 `ctx.Err()`。这里有三个容易写错的地方，按顺序试。

1. 在调用模型之前检查 `checkPrompt(ctx, prompt)`。出错返回空串和这个错误。只改这一处，先让“调用次数 1”的错误消失。
2. 传原始 `prompt`。`TrimSpace` 只帮助判断有没有内容。把它的返回值交给模型会丢掉测试里“你好”两边的空格，也可能改坏代码缩进。
3. 直接交还模型返回的两个值。把错误统一改写成“调用失败”会让上层丢掉判断能否重试的依据。测试用 `errors.Is` 检查这一点。

最终函数体很短。先写完再核对。

```go
if err := checkPrompt(ctx, prompt); err != nil {
    return "", err
}
return model(ctx, prompt)
```

```sh
go test -v ./_work -run '^Test01'
```

观察 `模型调用 1 次 → 收到「 你好 」`。计数是在合法调用之后打印的，后面的取消用例还会确认它没有增加。把最后一行换成 `return "21", nil`，预测先失败的是返回值检查，还是调用次数检查。用测试验证你的预测，再改回来。

## 4　对照原版 DSH，找真正发出请求的地方

按表从上到下打开固定版本的源码。不会 TypeScript 也能读，先只圈出动词和数据。

| 刚写的 Go | 原版 DSH 在哪里做决定 | 你要看见的区别 |
| --- | --- | --- |
| 调用 `Ask` | [`send`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L167-L177) 先放入 inbox，再唤醒驱动 | 原版能在另一个回合进行时接收输入。这里一次只服务一个调用者。 |
| `checkPrompt` | [`signal.throwIfAborted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L422-L437) 在进入一步和准备上下文后检查取消 | 取消检查有多个落点。只接收非空白文本是本章的输入约束，不能推导原版所有消息都这样处理。 |
| `model(ctx, prompt)` | [`llm.stream`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L460-L475) 先组装请求，选择准备好的调用或默认模型 | 原版拿到的是流，收齐它还要做不少工作。我们先用一次函数返回画出边界。 |

回到仓库，比较 [Go 的 `runObserved`](../go/harness/runtime.go) 和 [TypeScript 的 `run`](../ts/runtime.ts)。查找 `invalid_prompt`，再向下找 `complete`。普通 CLI 和接收结构化输入的 SDK 有各自的入口条件。本章的取消断言验证的是你写的小函数。

## 离开这章前

自己加一行测试，输入纯换行，要求 `ErrBlank` 且计数不变。再问一个更难的问题，如果模型已经开始执行才取消，`checkPrompt` 能挡住吗？不能。下游必须在阻塞点监听 `ctx.Done()`，或者把它交给支持取消的请求。第 6 章会看到具体落点。

现在连问两句“单价 7”“单价是多少”。第二次调用只拿到了后一句。下一章要决定谁保存第一句，以及失败时把哪一份历史交还给调用方。

[失败用例](../go/learn/01_ask_test.go) · [Go 参考实现](../go/learn/01_ask.go)

---

[全书目录](README.md) → [02 给模型一份不会被改坏的历史](02-history.md)
