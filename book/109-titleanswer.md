# 109 迟到的模型标题什么时候能写回

本地标题已经写好，模型迟迟不回。用户此时又问了尺子的价格。如果主对话一直等标题，用户会觉得整个 Agent 卡住了。我们要让两件事独立完成，又不能让迟到的结果随便改名。

## 先在返回值里模拟提交

```text
本地标题    原题
生成结果    第一行为空，第二行是 **铅笔报价**，第三行是解释
正常结束    铅笔报价
达到上限    原题
带工具块    原题
```

在 `go` 目录运行

```sh
go run ./cmd/learn 109
go test -v ./_work -run '^Test109'
```

在 `_work/109_titleanswer.go` 补全 `AcceptCaption`。先读[用例](../go/learn/109_titleanswer_test.go)，再对照[参考实现](../go/learn/109_titleanswer.go)。

先判断结束原因和工具块。把 `finish` 设成 `stop`，同时让 `hasTool` 为真，检查仍能保住原题。再分行取首个非空行。整行是 `**铅笔报价**` 可以去掉首尾标记。换成 `**甲** 和 **乙**`，直接裁首尾会留下半组强调。

原版 DSH 在 [`titleFromResponse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title-first-prompt-llm/src/index.ts#L118-L136) 先看终止原因，再逐块检查。[`titleFromOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title-first-prompt-llm/src/index.ts#L109-L115) 只拆包住整行的一到三颗星。课程小题先练双星号，进阶再补其他形式，以及控制符和字节上限。

## 进阶实作　检查整行星号与输出上限

```sh
go run ./cmd/learn -deep 109
go test -overlay=./_deep109/overlay.json -v ./internal/title -run '^TestDeep109'
```

在 `_deep109/provider.go` 重建 [`Parse`](../go/internal/title/provider.go)，用[进阶测试](../go/internal/title/deep109_test.go)检查。

## 让主回答先回来

在仓库根目录构建一次，再跑[回环契约](../tests/sdk-title.mjs)。

```sh
npm run build
node --test --test-name-pattern='SDK title ' tests/contract.mjs
```

1. 找到 `frames exactly`。测试服务器先扣住标题回复，让两次主对话都完成。这时只能读到本地标题。此处靠显式释放响应来确定先后顺序，机器快慢不会决定这个结论。
2. 释放回复后再查 `session/title`。两条记录分别表示本地回退和模型标题，引用同一条用户消息。把回复换成超时、空白、输出超限或工具，日志只留下第一条。不会因为下一轮提问而重发首条消息。
3. 在 `closes an unfinished request` 里一直不回标题。关机应当关闭连接，文件仍然可读。再看 `keeps the generated title`，换进程接管已命名的会话，检查输入、请求和标题都没有重复。

[Go 的后台调用](../go/cmd/dsh/sdk_title.go) 在会话锁外等网络，结束时重新拿锁检查取消和旧标题。[TypeScript](../ts/sdk.ts) 用可中止信号和串行写队列。两边都让关机等清理完成，`session/wait` 只等用户这一轮。原版的 [`assertCurrent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/index.ts#L692-L702) 还查注册者、版本和会话身份。[`validateResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/index.ts#L642-L668) 要求来源序号属于快照且不重复。课程固定用首条的一个序号构造结果，未开放任意第三方标题生成器。

默认命令跑 Go 和 TS。带原版进程的实验另见[原版对照](../docs/original-dsh.md)。检查返回结果时不应假设标题一定在主回答之后，只能保证迟到不会拖住主对话。

[108 起个标题为什么又请求了一次模型](108-titleframe.md) ← [全书目录](README.md) → [110 普通提问还会携带哪些数据](110-logscope.md)
