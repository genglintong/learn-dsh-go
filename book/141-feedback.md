# 141 省略启动参数之后反馈去了哪里

## 找出正文唯一应该出现的位置

用户只想告诉产品“价格单位不清楚”。先用合成文字 `price 42`。如果日志同时保留原始命令和反馈事件，正文就多了一份。反过来，如果看到启动记录没有参数就判断整份日志可以公开，也会漏掉最重要的一行。

在 `go` 目录运行

```sh
go run ./cmd/learn 141
go test -v ./_work -run '^Test141'
```

在 `_work/141_feedback.go` 补全 `FeedbackEntry`。先读[用例](../go/learn/141_feedback_test.go)，再对照[参考实现](../go/learn/141_feedback.go)。

## 分清两种输入

| 入口和输入 | 是否接受 | 追加的反馈数据 |
| --- | --- | --- |
| 命令 `/feedback   ` | 否 | 不追加 |
| 命令 `/feedback  price 42 ` | 是 | 只有裁剪后的正文 |
| 已打开会话上的空表单 | 是 | 空对象 |
| 已打开会话上只选 `task-result` | 是 | 只有分类 |
| 指向不存在会话的表单 | 否 | 返回 `session-not-found` |

1. 先判断来源。命令必须给出正文，表单允许没有文字。练习把表单对应的会话视为已经打开。
2. 将正文裁剪一次。为空就不要创建 `text` 键。用 `make` 或字面量建立一个实际的空 map，让它能编码为 `{}`。空的 nil map 会编码成 `null`，二者含义不同。
3. 表单给出了合法分类才填 `category`。试着改成“没有正文就提前返回”，观察只选分类的用例如何失败。

## 原版 DSH 把数据写到哪里

[`executeFeedbackCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/feedback/command-feedback/src/index.ts#L74-L84) 和表单服务的 [`record`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/feedback/command-feedback/src/index.ts#L103-L110) 都调用 [`recordFeedback`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/feedback/command-feedback/src/index.ts#L59-L65)。前者有命令用法约束，后者要求会话还活着，两条路都没有自动发起模型工作。注册处的 [`recordInput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/feedback/command-feedback/src/index.ts#L119-L128) 关闭的是 `command/run` 的参数记录。命令成功时日志顺序为 `command/run → feedback/record → command/done`。

有两处差异要亲手核对。原版成功回执含会话和匿名身份信息，课程只返回 `Feedback recorded.`。课程还在 JSON 入口验证分类和类型。反馈事件会进会话日志，不能因为模型对话里没有它就上传原始日志。原版记录接口也没有承诺返回时已经完成磁盘同步。

## 进阶实作　只保留有效反馈字段

```sh
go run ./cmd/learn -deep 141
go test -overlay=./_deep141/overlay.json -v ./internal/commands -run '^TestDeep141'
```

在 `_deep141/builtin.go` 重建 [`Feedback`](../go/internal/commands/builtin.go)，用[进阶测试](../go/internal/commands/deep141_test.go)检查。

对照 [Go 的 recordFeedback](../go/cmd/dsh/sdk_commands.go) 和 [TS 的 feedback](../ts/commands.ts)。再看[共用测试](../tests/commands-scenario.mjs)，先发空白文本，再只选分类，最后发带首尾空白的正文。[重开实验](../tests/sdk-commands.mjs) 接着询问模型，只检查请求消息里是否出现合成反馈。系统若另外启用了整份日志交付，还要独立检查那个通道。

[140 两条命令交错时谁先拿到结果](140-cmdpair.md) ← [全书目录](README.md) → [142 收到命令回执后还要不要等](142-cmdreceipt.md)
