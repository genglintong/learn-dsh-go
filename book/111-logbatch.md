# 111 字节上限为什么会在第十条出错

上一步同意了日志发送。会话有几千条事件，服务端给了一次传输的字节上限。直觉上可以挑小的先发，但跳过一条工具调用、只交出它的结果，接收方就无法解释发生了什么。我们要找的是从指定位置出发、**一条也不跳过**的最长前缀。

## 把一个真实字段缩小到可以手算

假定第一条未确认事件是 9。为了算得清楚，用 20 字节代表固定字段和数组括号，不含末尾序号。三条事件编码后的长度是 4、5、6。这里的数字专为演示构造，实际上传包更大。

| 最后一条 | 固定部分 | 事件与逗号 | 末尾序号 | 合计 |
| --- | --- | --- | --- | --- |
| 9 | 20 | 4 | 1 | 25 |
| 10 | 20 | 4 + 1 + 5 | 2 | 32 |
| 11 | 20 | 4 + 1 + 5 + 1 + 6 | 2 | 39 |

在 `go` 目录运行

```sh
go run ./cmd/learn 111
go test -v ./_work -run '^Test111'
```

在 `_work/111_logbatch.go` 补全 `LogPrefix`。先读[用例](../go/learn/111_logbatch_test.go)，再对照[参考实现](../go/learn/111_logbatch.go)。

先试上限 31。忘了序号进位时会误以为第二条刚好能放下。把 `used` 限定成固定部分加已经尝试的事件和逗号，试算时临时加上 `len(strconv.Itoa(start+i))`。下一条只用新的位数，旧序号位数不再出现。再把上限改成 24，期望得到零条。不能截半条事件来填满空间。

## 读一下真实的序列化路径

原版 DSH 的 [`wireEvent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L92-L114) 先保留序号、时间和类型，消息类事件还带着追加或替换关系。[`jsonBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L137-L146) 按 JSON 编码后的 UTF-8 大小计量。遇到中文、反斜线和双引号时，原文字符数会让你低估预算。

顺着 [`candidateBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L225-L246) 看第一次减一的原因。空数组时预先写了 `throughSeq=0`，这个零已经占一位。把它扣掉，才得到纸上的固定部分。接下来每一次都用候选末尾的实际位数补回。

## 进阶实作　在编码后选出最长连续前缀

```sh
go run ./cmd/learn -deep 111
go test -overlay=./_deep111/overlay.json -v ./internal/delivery -run '^TestDeep111'
```

在 `_deep111/log.go` 重建 [`Prefix`](../go/internal/delivery/log.go)，用[进阶测试](../go/internal/delivery/deep111_test.go)检查。

[Go 的 Prefix](../go/internal/delivery/log.go) 只选出待发集合的一段。[TS 的 prefix](../ts/sdk-delivery.ts) 缓存每一项的字节数。先连续取两次，尚无回执时，两次应得到同一段。再把测试里的整个字段上限减一，最后一条应退回待发集合。首条都放不下时，本次对话继续，日志字段缺席，也不会出现虚假的确认事件。

[110 普通提问还会携带哪些数据](110-logscope.md) ← [全书目录](README.md) → [112 旧请求最后回来，进度会倒退吗](112-logack.md)
