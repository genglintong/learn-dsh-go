# 432 怎样把拒绝原因交还给正确的那次调用

店铺里出现两次 `read` 失败。一个名字根本不存在，另一个只能从程序里使用。日志都写着 `UNKNOWN_TOOL`，模型该怎样选择下一步？

这次把调用编号、错误分类、可读说明和下一次模型请求摆在一起。先分清谁读哪一层。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 432
go test -v ./_work -run '^Test432'
```

打开 `_work/432_errorticket.go`，补全 `UnknownReceipt`。先读[测试输入和预期](../go/learn/432_errorticket_test.go)，再核对[参考实现](../go/learn/432_errorticket.go)。

## 沿同一份错误走到下一次请求

| 观察者 | 检查字段 | 要解决的问题 |
| --- | --- | --- |
| SDK 消费者 | `ToolNotFoundError`、`UNKNOWN_TOOL` | 这是什么类型的失败 |
| 读回执的模型 | 文本中的名字和入口提示 | 下一次可以直接点名谁 |
| 会话记录 | 调用 ID | 同批两条同名调用分别对应哪一个结果 |
| 模型请求 | `tool_use_id`、`is_error` | 这条内容应归还给谁，是否失败 |

1. 给 `UnknownReceipt` 传入 `call-a`、`read` 和空列表。检查基本消息 `Error: unknown tool "read"`。不要把所有已注册工具都列出来。
2. 保持名字和错误分类不变，给程序绑定的拒绝传入 `[run_code]`。原版会附加 `tools you can call directly: run_code`。模型能据此改用公开入口。
3. 再传两个入口 `[quote, status]`，核对原有顺序、逗号和空格。入口由先前的可见性检查提供，格式化函数不应自己去扫描所有插件。
4. 同时核对 `CallID`、`IsError` 和两个错误字段。练习把它们放进一份便于断言的结构，真实运行时分成 SDK 事件和模型输入两条线。

想回顾整个实验，按[五组换表输入](../docs/labs/live-tools.md)复跑。先遮住回执，单凭发布和发送的先后预测实际打印次数。

## 用反例检查实现

只检查错误码，交换两条调用的回执仍会通过。试着在函数里写死 `CallID`。再删掉入口提示，程序内部绑定和一般未知工具就变得无法区分。最后去[真实 MCP 断言](../tests/sdk-mcp.mjs)看 `old-cost`、`old-label` 和 `other-shop` 三个调用如何回到同一次模型请求。

## 原版 DSH 怎样处理这一步

- [`ToolNotFoundError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/contracts.ts#L306-L323)　检查可调用入口列表为空与非空时的消息差别。原版只在间接调用被拒绝时附带入口。
- [`toolErrorResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L795-L805)　查看原版怎样从异常构造失败结果。跟踪可读内容和机器可用的失败信息各从哪里来。
- [`tool_use_id`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L115-L127)　将 SDK 的错误码和消息序列化逻辑分开看。下一条模型请求用哪个字段匹配原来的调用？

原版 `ToolNotFoundError` 选择消息，`toolErrorResult` 生成面向执行层的错误，DeepSeek 的序列化器才把 `tool_use_id` 和 `is_error` 放进下一次请求。Go 的 `unknown` 和 TS 的同名函数负责分类与文字。标识关联由批处理与消息序列化完成。教学协议仍沿用小写 `unknown_tool`，最小 SDK 才使用本章的大写错误码。

## 进阶实作　怎样把拒绝原因交还给正确的那次调用

```sh
go run ./cmd/learn -deep 432
go test -overlay=./_deep432/overlay.json -v ./harness -run '^TestDeep432'
```

编辑 `_deep432/tools.go` 中的 `unknown`。检查[进阶断言](../go/harness/deep432_test.go)，再对照 [Go 运行时](../go/harness/tools.go)和 [TypeScript 的 `unknown`](../ts/tools.ts)。

检查普通未知、单个入口、多个入口以及基础教学协议四个分支。再到[三端程序工具验收](../tests/sdk-ptc.mjs)核对拒绝文本和策略次数。最后回到[独立实战](cart.md)，用“看得见的声明、实际执行次数、正确关联的回执”三条证据复查自己的工具。

[431 直接点名 read，为什么连审批都没有](431-rootpath.md) ← [全书目录](README.md) → [433 编辑器连上以后先问什么](433-acphello.md)
