# 135 回显里也有结束标记，怎样辨认真结果

## 先造一个会误判的读取器

输入输出共用一个伪终端。模型只写了一次命令，我们却可能看到两行含有同一段字符。为便于检查，把实际随机后缀缩成 X。

```text
Write-Output ('END_X:' + $__s)
END_X:23
dsh>
```

如果只查 `strings.Contains(text, "END_X:")`，第一行回显就会被当成完成信号。如果找到了第二行，但本次读取刚好停在数字 2，提前返回的结果又会少一位。命令状态要在完整行到齐后才能确定。

在 `go` 目录运行

```sh
go run ./cmd/learn 135
go test -v ./_work -run '^Test135'
```

在 `_work/135_shellfooter.go` 补全 `ReadPowerFooter`。先读[用例](../go/learn/135_shellfooter_test.go)，再对照[参考实现](../go/learn/135_shellfooter.go)。

## 把“还没收到”和零分开

练习从标记后面的字符开始。用一对返回值表示数值与是否完整，逐次改变输入。

| 交给函数的字符串 | 数值有效吗 | 原因 |
| --- | --- | --- |
| `"' + $__s)\n"` | 否 | 看见了输入回显 |
| `"2"` | 否 | 数字后还有可能跟着 3 |
| `"23   \n"` | 是，23 | 数字已完整，允许末尾的空格 |
| `"2 3\n"` | 否 | 填充开始后不能再接数字 |
| `"0\n"` | 是，0 | 成功要用完整证据来确认 |

先在遇到数字时直接返回，再跑测试。之后分别加上 `digits` 和 `padding`，记录是否已有数字和是否进入尾部填充。练习把状态缩到 0–255，便于手算。Go 真实读取器接受 32 位无符号数，原版用 JavaScript 的十进制数转换。这里对异常大数字的边界有差异。

## 原版 DSH 先选哪一段文本

[`markers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L65-L71) 给每次调用生成不同的起点和终点。[`commandOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L106-L129) 从后向前找终点，验证数字与换行，再向前找对应的起点。这样同时出现回显和真实结果时，可以拿到两者间真正的正文。随机标记用于分隔输出，不提供身份认证。

再看 [`retainedScrollback`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L165-L185)。最新页可以用来快速判断有没有看到终点，完整正文可能还在更早的页里。若终端在命令中间退出，[`partialOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L131-L154) 会在保留内容和这次发送的备用缓冲区中找正文。已经丢失的开头必须标明，不能把留下的后半段当作完整输出。

## 进阶实作　从最后一个标记还原状态

```sh
go run ./cmd/learn -deep 135
go test -overlay=./_deep135/overlay.json -v ./internal/pwsh -run '^TestDeep135'
```

在 `_deep135/command.go` 重建 [`Footer`](../go/internal/pwsh/command.go)，用[进阶测试](../go/internal/pwsh/deep135_test.go)检查。

[Go 的捕获器](../go/cmd/dsh/sdk_terminal.go) 在 `feed` 里保留候选尾部，结束行跨两次读取也能拼起来。[TS 的 CommandCapture](../ts/sdk-bash.ts) 同样保留标记和状态所需的尾部。把深练习中的 `LastIndex` 改成 `Index`，观察已有回显的那一行为什么会抢先命中。用回显加 `123`、三个空格和 CRLF 验收修复。

[134 一段多行脚本怎样只按一次回车](134-shellquote.md) ← [全书目录](README.md) → [136 失败、截断和重开终端是三个决定](136-shellresult.md)
