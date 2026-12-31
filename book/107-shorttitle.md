# 107 十二个字节能放下几个汉字

上一步选中了 `铅笔 七元 报价`。把本地预算调成十二个字节，你觉得会留下“铅笔 七元”吗？在 Go 里先算一遍 `len("铅笔 七元")`，结果是十三。

## 手算一次循环

输入是 `" 铅笔\t七元\n报价 "`。先把空白折成词界，再最多取三个词，接回一个普通空格。UTF-8 是把字符存成字节的一种编码。这里每个汉字用三个字节，普通空格用一个。

| 接下来读 | 如果接受，累计字节 | 预算为 12 的结果 |
| --- | --- | --- |
| 铅 | 3 | 接受 |
| 笔 | 6 | 接受 |
| 空格 | 7 | 接受 |
| 七 | 10 | 接受 |
| 元 | 13 | 到此停止 |

在 `go` 目录运行

```sh
go run ./cmd/learn 107
go test -v ./_work -run '^Test107'
```

在 `_work/107_shorttitle.go` 补全 `ShortTitle`。先读[用例](../go/learn/107_shorttitle_test.go)，再对照[参考实现](../go/learn/107_shorttitle.go)。

先故意写成 `joined[:limit]`，只跑十二字节的输入。字符串切片允许你从一个汉字中间切开。用 `%q` 打印会看到残缺的字节。改用 `range` 每次走一个字符，计算放进来以后的长度，通过检查再前移下标。换成七字节，会刚好停在空格之后，所以最后还要去掉尾部空白。

## 把终端复制来的文字也放进来

把 `\x1b[31m` 放在“铅笔”前面。它是颜色指令，肉眼看不到，字节却能挤掉正常文字。更麻烦的是改变显示方向的控制符和携带窗口标题的转义序列。单删开头的 ESC 会留下指令正文。

原版 DSH 的 [`cleanTitleText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/normalize.ts#L22-L31) 先去掉整段控制序列。[`fallbackSessionTitle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/normalize.ts#L70-L74) 管最多保留多少个词，[`truncateTitleUtf8`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-title/src/normalize.ts#L39-L51) 管多少字节。默认是五个词和四十字节。**连续中文没有空格时可能只有一个词。** 词数不能替代字节上限。

## 进阶实作　把终端文字折成一行

```sh
go run ./cmd/learn -deep 107
go test -overlay=./_deep107/overlay.json -v ./internal/title -run '^TestDeep107'
```

在 `_deep107/title.go` 重建 [`Fallback`](../go/internal/title/title.go)，用[进阶测试](../go/internal/title/deep107_test.go)检查。

在 [Go 运行时](../go/internal/title/title.go) 里顺着 `stripOSC → Clean → Fallback → fitUTF8` 读。Go 先取字节上限，再往回找到合法字符起点。对照 [TypeScript](../ts/sdk-title.ts) 逐个字符累计的做法。给两个算法同样的七字节输入，检查输出都只有“铅笔”。

最后把预算降到一。连“铅”都装不下，本地不追加空标题。此时第一条人类消息仍然成立。下一章会验证它能否进入另一条独立的生成路径。

[106 哪条消息有资格给会话起名](106-firstprompt.md) ← [全书目录](README.md) → [108 起个标题为什么又请求了一次模型](108-titleframe.md)
