# 106 哪条消息有资格给会话起名

关掉铅笔店的对话，再从列表里找回来。你希望看到“铅笔 七元”，结果每条记录都叫“工作目录”。为什么只取第一条 `role=user` 会选错？

## 先当一次事件消费者

运行时会把工作目录、工具提醒和人类输入都放在用户侧。角色说明消息处于对话的哪一边，来源说明谁写了这条消息。把下面几行按顺序盖住，逐行揭开，每次只问自己要不要记住这个序号。

| 原生序号 | 来源 | 文本 | 看完以后留下什么 |
| --- | --- | --- | --- |
| 0 | working-directory | cwd | 尚未找到 |
| 2 | user | 一个空格 | 尚未找到 |
| 5 | user | 铅笔 七元 | 5 |
| 8 | user | 尺子 | 5 |

这是删去无关行的练习流，序号可以从零开始。实际 V4 会话还会插入步骤、系统消息等事件。**不要把表格行号当作事件序号。**

在 `go` 目录运行

```sh
go run ./cmd/learn 106
go test -v ./_work -run '^Test106'
```

在 `_work/106_firstprompt.go` 补全 `PickPrompt`。先读[用例](../go/learn/106_firstprompt_test.go)，再对照[参考实现](../go/learn/106_firstprompt.go)。

先用 `return 0` 观察错误。把函数改为按来源、去空白之后的内容依次过滤，命中就返回。再给它一条序号为零的真实输入。现在你知道为什么需要 `-1` 单独表达没有命中。最后模拟恢复，已有标题直接退出。

## 把批量扫描改成逐条维护

练习里有完整的数组。在线会话还在增长，每来一条新输入就重扫整份日志很费事。只留下三件事就够了。

1. 在 [Go 的 Observe](../go/internal/title/title.go) 看第一条合格输入来自现场还是旧文件。旧文件里的内容可以解释已有标题，单独读文件不会启动新的模型调用。
2. 等到 [recordRequestBoundary](../go/cmd/dsh/sdk_request_header.go) 确认主请求信息，再取一次候选。试试先读到一条旧消息，接着输入一条新消息。旧消息能给本地标题提供文字，`Live` 仍是 false。
3. 沿 [ensureTitleLocked](../go/cmd/dsh/sdk_title.go) 看追加成功后的状态。历史中的 `session/title` 和新写入的同类事件都由同一处接收。比较 [TypeScript 的 TitleState](../ts/sdk-title.ts) 怎样清掉待处理输入。

## 原版 DSH 给这三个判断放在哪里

[`sessionTitleUserMessageOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/index.ts#L138-L144) 先做可见性检查，交回的仍是原文。[`onUserMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/index.ts#L508-L535) 在现场区分已有用户标题、第一次提问和派生会话。[`ensureFallback`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/index.ts#L816-L845) 在等待后再查一次，防止两个异步任务各追加一个标题。课程 Go 在同一把会话锁内完成取候选和写本地标题，TS 顺序等待写入。两端覆盖原生 SDK 的首条消息策略，课程用的简化存储不自动增加这个事件。

## 进阶实作　消费第一次命名机会

```sh
go run ./cmd/learn -deep 106
go test -overlay=./_deep106/overlay.json -v ./internal/title -run '^TestDeep106'
```

在 `_deep106/title.go` 重建 [`Next`](../go/internal/title/title.go)，用[进阶测试](../go/internal/title/deep106_test.go)检查。

用 `TestDeep106Next` 检查恢复、现场输入、二次读取和用户命名。再打开[三端用例](../tests/sdk-title.mjs)，找 `reopens a fallback`。恢复后订阅数为零有两种解释，旧标题还在或者它丢了。只有再读文件并数出恰好一个标题，才能分清。

[105 上一秒发满了，谁能拿到下个名额](105-webslot.md) ← [全书目录](README.md) → [107 十二个字节能放下几个汉字](107-shorttitle.md)
