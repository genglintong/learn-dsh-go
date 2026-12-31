# 136 失败、截断和重开终端是三个决定

## 先写下你愿意丢掉的部分

输出预算是 4 个 UTF-16 单元。命令打印 `AAA🍎Z`，随后返回状态 4。如果程序先把状态拼到最后，再整体切到 4，调用者会同时失去失败原因和半个表情。模型可能把这个结果当作成功继续下一步。

在 `go` 目录运行

```sh
go run ./cmd/learn 136
go test -v ./_work -run '^Test136'
```

在 `_work/136_shellresult.go` 补全 `PowerOutput`。先读[用例](../go/learn/136_shellresult_test.go)，再对照[参考实现](../go/learn/136_shellresult.go)。

## 用 Go 的字节位置切一个完整字符

1. 先画出 `A🍎Z` 占用的单元数，依次是 1、2、1，刚好用完额度。换成 `AAA🍎Z`，读到表情时累积变为 5。
2. 对字符串使用 `range`。第一个变量是当前字符开始处的字节下标，第二个变量是码点。用码点计量，超过额度就用这个字节下标切片，于是正文停在 `AAA`。
3. 在正文之外追加状态。最后单独决定是否丢弃终端。练习用短文本和一个布尔量，实际协议有完整提示和清理动作。

| 故障 | 交给模型的证据 | 下一次调用 |
| --- | --- | --- |
| 正文超限 | 保留完整字符，添加剪裁说明 | 终端继续 |
| 程序返回 4 | 非零退出码标记 | 终端继续，已设变量还在 |
| PowerShell 进程执行 `exit 7` | 已有输出、解释器退出状态、重置提示 | 从工作区新开 |
| 命令超过时限 | 截止时的可见输出和重置提示 | 从工作区新开 |

## 原版 DSH 为什么分两次结算

[`maybeTruncate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L58-L63) 按字符额度决定保留多少内容。[`renderCaptured`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L187-L201) 再追加状态，成功没有额外尾巴，非零时才报告退出码。对比第 81–86 章的独立进程，它还会分开收集标准输出和错误流。持久终端只能看到屏幕中的合流。

读 [`respondToSessionExit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L223-L245)，找到最后一次读取和解除绑定的先后关系。再到 [`timeoutOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L361-L381) 的调用处，检查超时时使用哪个缓冲区。原版消息提到超时或内存耗尽，计时器到期本身无法证明发生了内存耗尽。我们保留原版文案，在诊断时只报告可观察到的超时。

## 进阶实作　把正文额度与状态分开结算

```sh
go run ./cmd/learn -deep 136
go test -overlay=./_deep136/overlay.json -v ./cmd/dsh -run '^TestDeep136'
```

在 `_deep136/sdk_terminal.go` 重建 [`renderTerminalResult`](../go/cmd/dsh/sdk_terminal.go)，用[进阶测试](../go/cmd/dsh/deep136_test.go)检查。

把 [Go 的结果格式化](../go/cmd/dsh/sdk_terminal.go) 与 [TS 的 render](../ts/sdk-bash.ts) 并排看。先让正文超额，再让正文为空且有状态。第一种输出不能吞掉错误码，第二种不能多出空白首行。最后检查开头丢失和末尾剪裁提示是否都出现。

## 在真实解释器里做三次故障实验

单独加一条安静的命令来验证轮询。第一次给计数器加 1，静默 500 毫秒再读，下一条再读，两个结果都应是 1。为什么把它和超时分开？原版在轮询间隙恰好到期时，下一轮写入之前会收到 `PTY send aborted before write`，这时还没有走到部分正文的回填分支。让命令持续输出，才能单独观察发送中的超时。两条实验都保留原来的测试限时。

在仓库根目录构建后运行下面的命令。查看[共享测试](../tests/sdk-pwsh.mjs)，每个用例都在独立工作区里与脚本模型对话。

```sh
DSH_TEST_PWSH=1 node --test --test-name-pattern='SDK PowerShell .* (clips|polls a silent|starts a fresh|starts the next)' tests/contract.mjs
```

先读回原生退出码 4，再看下一次是否清零。让解释器退出，检查 `stop` 有没有在重置前交付。最后进入 `inner` 设置价格，先打印 7，再每 25 毫秒输出一行点号，直到超时。验收要求至少一行完整进度。中断可能赶上一次提示符重绘，末尾允许多出这一行。下一次必须回到能看见 `inner` 的父目录，而且不能再读到旧单价。

[135 回显里也有结束标记，怎样辨认真结果](135-shellfooter.md) ← [全书目录](README.md) → [137 斜杠后面到底读到哪里](137-slashline.md)
