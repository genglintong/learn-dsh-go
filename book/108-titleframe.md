# 108 起个标题为什么又请求了一次模型

默认的最小 SDK 只做前两章的本地工作。显式装入[首条消息命名插件](../examples/title.patch.yml)以后，一次提问可能出现两次模型请求。第二次会带走哪些内容？这决定了你是否愿意打开它。

## 先看实际发送的形状

给原生序号为 5 的第一条消息填上“铅笔”。下面这两行合计 94 个 UTF-8 字节，只有中间一个换行，结尾没有换行。

```text
Generate the session title from this JSON array of human messages:
[{"seq":5,"text":"铅笔"}]
```

两个汉字只占六个字节。把 `maxInputBytes` 依次设为 6、93、94。前两次都要放弃辅助调用，最后一次允许完整输入。另有独立的系统提示和网络请求字段，此处的上限仅计算上面的输入文字。

在 `go` 目录运行

```sh
go run ./cmd/learn 108
go test -v ./_work -run '^Test108'
```

在 `_work/108_titleframe.go` 补全 `FrameTitle`。先读[用例](../go/learn/108_titleframe_test.go)，再对照[参考实现](../go/learn/108_titleframe.go)。

第一步用结构体把序号和文字放进同一个元素，再包成数组。第二步让编码器处理引号、换行和尖括号。`Encoder.Encode` 会额外补一个换行，注意只移走最后这个字节。第三步再算长度。截断 JSON 的尾巴既破坏结构，也让模型看不到问题的结尾。

## 给辅助请求单独定规则

在原版 DSH 的 [`onMainRequest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/index.ts#L553-L564) 查看为什么要等到主请求的路线已经确定。默认跟随主模型，也能成对指定提供方和模型。[`frameMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title-first-prompt-llm/src/index.ts#L94-L96) 保留首条人类输入里的换行，目录提醒、工具结果、下一轮问题都没有进入这个数组。

原版用 [`systemPrompt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title-first-prompt-llm/src/index.ts#L83-L91) 提示模型尽量写五个词或十个中日韩字符。再看 [`executeSessionTitleLlm`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title-llm/src/index.ts#L236-L258) 里的另外两项约束。输入超过字节上限，连辅助请求事件都不会写。输出上限 `maxOutputTokens` 约束模型生成的令牌数，不保证最终显示长度。

## 进阶实作　按真实发送格式计算字节

```sh
go run ./cmd/learn -deep 108
go test -overlay=./_deep108/overlay.json -v ./internal/title -run '^TestDeep108'
```

在 `_deep108/provider.go` 重建 [`Frame`](../go/internal/title/provider.go)，用[进阶测试](../go/internal/title/deep108_test.go)检查。

在 [Go 适配层](../go/cmd/dsh/sdk_title.go) 找到序号减一的地方。内部编号从一开始，磁盘编号从零开始。日志写入层能转换 `messageSeqs` 数组，却无法改动已经编码到字符串里的数字。对照 [TS 的 frame](../ts/sdk-title.ts) 和 [SDK 调用点](../ts/sdk.ts) 检查两处数字相同。

**隐私检查**　开启此插件会将首条合格输入原文送往所选模型，并在本机 `session/title-llm-request` 中记下这段输入。默认关闭。课程实验只用临时目录、虚构文本和回环模型。阅读[测试](../tests/sdk-title.mjs)中的 `frames exactly`，检查这次调用没有工具清单、目录和旧回答。公开复现问题时使用虚构数据，避免上传真实会话文件。

[107 十二个字节能放下几个汉字](107-shorttitle.md) ← [全书目录](README.md) → [109 迟到的模型标题什么时候能写回](109-titleanswer.md)
