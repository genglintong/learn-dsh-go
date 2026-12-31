# 131 同样是命令，为什么第二次看不到变量

## 把单价写进进程，再算一次总价

前面我们能从日志找回一条报价。现在在会话里用 PowerShell 写下单价，再在下一步问总价。这里同时有三处能保存信息的地方。模型能读到之前的工具消息，磁盘能留下会话日志，解释器也能在自己的内存里保留变量。先预测哪一种能让第二条命令读到 7。

```powershell
$global:price = 7
Write-Output ($price + 2)
```

把两行分两次提交。在同一终端能得到 9。若第二行独自启动一个进程，`$price` 没定义，在默认的 PowerShell 规则下，空值参与这里的加法只会得到 2。用 `$null -eq $price` 判断变量是否存在，能把环境丢失和算术错误分开。

在 `go` 目录运行

```sh
go run ./cmd/learn 131
go test -v ./_work -run '^Test131'
```

在 `_work/131_shellscope.go` 补全 `ChoosePowerShell`。先读[用例](../go/learn/131_shellscope_test.go)，再对照[参考实现](../go/learn/131_shellscope.go)。

## 先画参数数组，再接工具

1. 假定程序已经选好，两条路径都从 `-NoLogo` 和 `-NoProfile` 开始。前者去掉欢迎文字，后者避开个人启动脚本。
2. 沿用终端时，到这一步就可以启动。脚本还要等终端报告就绪才写入。谁保管这个终端？在 [Go 会话](../go/cmd/dsh/sdk_session.go) 找 `bash` 字段，它随当前 SDK 会话存活。字段名沿用最早的 Bash 实验。
3. 独立运行时，继续追加 `-NonInteractive`、`-Command` 和整个脚本。试着对 `Write-Output 'two words'` 做 `strings.Fields`，再运行用例。拆词会破坏原来要交给解释器的一份输入。
4. 回到 [Go 的启动请求](../go/cmd/dsh/sdk_jobs.go) 找 `pwsh.Command`，看它如何把结果交给沙箱和作业表。[TS 作业入口](../ts/jobs.ts) 在 `launch` 做同样的事。这条路径额外要求 `description`，供作业和审批识别。

| 谁保存单价 | 同一会话的下一步 | SDK 重启后 |
| --- | --- | --- |
| 终端中的变量 | 持久工具可以继续读 | 原进程已退出，不能依赖它 |
| 独立命令的局部变量 | 下一条命令已有自己的进程 | 不恢复 |
| 模型看过的文本 | 取决于上下文 | 由日志和投影决定 |

## 原版 DSH 在什么地方分流

先查 [`resolvePwshPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/pwsh-local/src/resolve.ts#L67-L79)。显式配置优先。Windows 依次尝试 PowerShell 7 的安装目录、搜索路径和旧版 PowerShell，其他系统通常交给 `PATH`。然后并排打开 [`argv`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/pwsh-local/src/index.ts#L187-L195) 与 [`resolveConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/config.ts#L65-L89)，比较非交互参数出现在哪一边。最后读 [`persistentShells`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent/src/index.ts#L247-L275) 里的 `pending` 和 `live`。两次请求同时进来，正在创建的终端也必须有归属者，否则一次会话可能开出两份状态。

最小 SDK 按系统只启用一对持久工具和终端。课程用[持久配置](../examples/pwsh.patch.yml)在 macOS 切到 PowerShell，再用[独立配置](../examples/pwsh-jobs.patch.yml)把命令交给作业服务。课程限制为每次选一种命令执行器，不支持任意组合多套同名后端。

## 进阶实作　给一次性脚本组装参数

```sh
go run ./cmd/learn -deep 131
go test -overlay=./_deep131/overlay.json -v ./internal/pwsh -run '^TestDeep131'
```

在 `_deep131/command.go` 重建 [`Command`](../go/internal/pwsh/command.go)，用[进阶测试](../go/internal/pwsh/deep131_test.go)检查。

练习版先把脚本原样放到最后一格，真实入口要在这一格最前面加上 UTF-8 输出设置。调整 `argv` 时先看断言中的长度，再看最后一格有没有变成两个参数。

在仓库根目录执行下面的三条命令可验证两端。真实进程实验要求 `pwsh` 在命令搜索路径内且已安装项目依赖，模型只连测试的回环服务。没有解释器也能做本章两份 Go 练习。

```sh
npm run build
node --test --test-name-pattern='SDK PowerShell .* (registers|offers)' tests/contract.mjs
DSH_TEST_PWSH=1 node --test --test-name-pattern='SDK PowerShell .* (retains|isolates|applies a workdir)' tests/contract.mjs
```

[130 翻到下一页之前究竟发生了什么](130-pagebound.md) ← [全书目录](README.md) → [132 别让用户的提示符替程序作决定](132-shellenv.md)
