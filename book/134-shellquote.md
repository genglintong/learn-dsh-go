# 134 一段多行脚本怎样只按一次回车

## 同一段文本要经过两次解释

现在可以发命令了。给同一个报价终端发下面两行，预期得到 9。

```powershell
$fee = 2
Write-Output ($price + $fee)
```

前一条命令已经留下 `$price = 7`。如果把上面两行直接塞进双引号，外层构造字符串时便会展开变量。此时内层第一行还没给 `$fee` 赋值。另一方面，真的往终端连按两次回车，会让编辑器把输入分成两次提交。我们需要保留脚本里的换行，但只让终端执行一次提交。

在 `go` 目录运行

```sh
go run ./cmd/learn 134
go test -v ./_work -run '^Test134'
```

在 `_work/134_shellquote.go` 补全 `QuotePowerScript`。先读[用例](../go/learn/134_shellquote_test.go)，再对照[参考实现](../go/learn/134_shellquote.go)。

## 手算三种输入

PowerShell 用反引号作转义前缀。在 Go 的双引号字符串中，反引号只是普通字符。把下面的“编码后”当作送入外层双引号的内容。

| 输入的含义 | 编码后 | 外层解码以后 |
| --- | --- | --- |
| 变量引用 | `` `$price `` | 内层仍能看到变量名 |
| a 和 b 之间有真实换行 | ``a`nb`` | 内层恢复两行 |
| a 和 b 之间有字面反引号与 n | ``` a``nb ``` | 内层保留字面的两个字符 |

在阅读器里来回切换后两行。把两种结果都编码成两个反引号，第二个用例就会把一次真正的换行当成字符串。Go 入门题逐个访问原字符。输出缓冲区中的字符不再进入这次循环，避免重复加工。回车被移除，换行、转义字符、双引号和美元符各有自己的处理规则。

## 原版 DSH 的执行顺序

1. 在 [`quoteForPwsh`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L82-L90) 找到第一次替换。先处理输入原有的反引号，后面为其他字符新加的前缀就不会再被翻倍。
2. 在 [`wrapCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L92-L100) 找到 `Invoke-Expression`。先打印本次起点、清理上次的原生命令退出码，再交给解释器。原生程序写出的退出码优先，否则用刚才的成功标志。这里的表达式确实会执行命令，转义只负责还原文本，权限检查和沙箱要在外层完成。
3. 在 [`startSend`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L344-L360) 所在的循环中看 `first`。只有首次写入脚本，之后的空发送用于继续读。若把写入挪进每轮轮询，一条追加文件的命令就可能写出两份内容。

## 进阶实作　保留脚本原意并压成一行

```sh
go run ./cmd/learn -deep 134
go test -overlay=./_deep134/overlay.json -v ./internal/pwsh -run '^TestDeep134'
```

在 `_deep134/command.go` 重建 [`Quote`](../go/internal/pwsh/command.go)，用[进阶测试](../go/internal/pwsh/deep134_test.go)检查。

[Go 命令封装](../go/internal/pwsh/command.go) 使用 `strings.NewReplacer` 对原输入做一次扫描。[TS 的封装](../ts/pwsh.ts) 用正则匹配原始字符并查表。选一个输入，同时包含引号、换行和表情，打印测试里的 `%q` 表示，数清每个转义符，再和原版规则逐项比对。

在仓库根构建后运行。用例先写入 7，再发送含 CRLF 的计费脚本，随后主动抛错、执行空输出命令，最后确认带引号的字面文本仍能读回。

```sh
DSH_TEST_PWSH=1 node --test --test-name-pattern='SDK PowerShell .* retains variables' tests/contract.mjs
```

[133 屏幕出现提示符，为什么还不能发命令](133-readyproof.md) ← [全书目录](README.md) → [135 回显里也有结束标记，怎样辨认真结果](135-shellfooter.md)
