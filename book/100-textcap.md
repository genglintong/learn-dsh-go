# 100 同一段价格，为什么有三种长度上限

用同一个价签回答三个问题。网络要传多少字节？解码以后 Go 能遍历多少个码点？模型工具配置中的字符预算要扣几格？

```text
单价🌕七元
```

先自己数。四个汉字各占 3 个 UTF-8 字节，圆月占 4 个，合计 16 字节。Go 用 `range` 走过 5 个码点。原版的 JavaScript 字符串按 UTF-16 计数，圆月需要两个单位，合计 6。三个数分别回答不同的问题。

## 第一步　停在完整文字之前

在 `go` 目录运行

```sh
go run ./cmd/learn 100
go test -v ./_work -run '^Test100'
```

在 `_work/100_textcap.go` 补全 `WebPrefix`。先读[用例](../go/learn/100_textcap_test.go)，再对照[参考实现](../go/learn/100_textcap.go)。

初始实现总把全文交出去。先写下预算为 3 时你认为合理的结果。在 Go 中写 `text[:3]` 只会拿到第一个汉字。要是按三个码点截断，会多交付一格。这里要保留“单价”，同时报告发生了截断。

| 即将访问 | UTF-8 起点 | 已用 UTF-16 单位 | 这次还需 |
| --- | --- | --- | --- |
| 单 | 0 | 0 | 1 |
| 价 | 3 | 1 | 1 |
| 🌕 | 6 | 2 | 2 |
| 七 | 10 | 4 | 1 |
| 元 | 13 | 5 | 1 |

循环里保留字节下标 `offset`，再用 `utf16.RuneLen` 算宽度。先问放不放得下，再决定是否加到已用量。如果循环完整结束，哪怕恰好用完，也要返回 `false`。这里保证码点完整。由多个码点组合的表情还可能被分开。

## 第二步　把一次预算拆成三次

1. 传输层先限制字节。声明长度 10，上限 9，可以直接拒绝。分块流先送来 `hello` 和一个圆月，正好 9 字节。只有再看到第十个字节，才知道内容不完整。
2. 解码层根据字符集把字节变成字符串。对 `单价🌕七元` 施加 5 格限制，保留 `单价🌕七`。这里已经不按字节计了。
3. 模型层还要加最终地址、HTTP 状态和外部资料提醒。超长时给截断说明留位置，再从完整前缀中取能放得下的部分。

顺着 [Go 的 read](../go/internal/web/http.go) 走到 [RenderFetch](../go/internal/web/web.go)，再看 [TS 的 read 与 clip](../ts/web-http.ts) 和 [render](../ts/web.ts)。每层都把上游已经发生的截断传下去。

## 原版 DSH 的边界

读 [`readCapped`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/provider.ts#L174-L208) 里比较剩余量的条件，再读 [`decoderForCharset`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/policy.ts#L107-L116) 和 [`readBody`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/provider.ts#L128-L165)。字符集不能处理与正文太大是两类失败。最后在 [`computeFetchOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/fetch.ts#L330-L339) 找到说明文字占用的位置。原版这几处直接按字符串切片，可能停在代理对中途。课程两端都退到完整码点。正常边界做三方对照，这个刻意保留的差异另测。

## 进阶实作　保住最后一个完整码点

```sh
go run ./cmd/learn -deep 100
go test -overlay=./_deep100/overlay.json -v ./internal/web -run '^TestDeep100'
```

在 `_deep100/web.go` 重建 [`clip`](../go/internal/web/web.go)，用[进阶测试](../go/internal/web/deep100_test.go)检查。

从预算 0 跑到原文长度加一。每次检查输出是否为原文前缀、是否超限、是否还能多塞一个完整码点。最后让说明文字参与预算，检查输出依然在 225 格以内。

[99 跟着跳转之前，先比较哪三个字段](99-webhop.md) ← [全书目录](README.md) → [101 网页里写的命令，能变成工具指令吗](101-webvisible.md)
