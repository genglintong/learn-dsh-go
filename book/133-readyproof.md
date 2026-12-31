# 133 屏幕出现提示符，为什么还不能发命令

## 一个能看见提示符却会超时的终端

这次故障发生在第二次开终端。让一个进程打印 `stop` 后执行 `exit 7`，再让同一会话运行 `Write-Output 'reset'`。有时屏幕已经出现 `> `，初始化脚本也能看见，第二条命令直到超时仍没得到执行。

先只记录字符数、回车转换开关和控制标记是否出现。不要把实际命令历史打到日志。下面是这次在 macOS 上截取的一条失败顺序。

| 观察点 | 已知事实 | 可以据此做什么 |
| --- | --- | --- |
| 第一次看到原生提示符 | PowerShell 打印出了提示 | 继续检查键盘输入模式 |
| 写入后立刻多出 227 个字符 | 这一版初始化脚本被整段回显 | 不能判定函数装好了 |
| 行编辑器接管输入 | 这时才停止把回车转换成换行 | 先前被改写的输入不会自动变回去 |
| 到达启动截止时间 | 一次真实的受控标记也没有 | 关闭失败的终端，报告启动超时 |

把顺序换一下。在原生提示后等到行编辑器接管，再发送初始化。这次能看到机器控制标记和完整 `dsh> `，前台进程组也属于对应的解释器。旧逻辑连续 6 轮重启有 4 轮失败，修复后相同 6 轮全部通过。这是本机复现记录，次数不能拿来估计其他机器的故障概率。

在 `go` 目录运行

```sh
go run ./cmd/learn 133
go test -v ./_work -run '^Test133'
```

在 `_work/133_readyproof.go` 补全 `PowerInput`。先读[用例](../go/learn/133_readyproof_test.go)，再对照[参考实现](../go/learn/133_readyproof.go)。

## 把启动拆成两次判断

第一次检查能不能写。Unix 终端会处理键盘输入，其中 `ICRNL` 会把回车改成换行。行编辑器要用回车提交，把换行当作编辑动作就可能让整条命令留在输入区。练习里的 `Raw` 只代表这一项转换已经停用。切换“回车仍会被改写”和“行编辑器接管”，前者返回 `wait`，后者返回 `bootstrap`。

第二次检查函数有没有真的执行。`Sent` 变成真之后，试着只让 `Complete` 为真。回显也可能打印相同的字母。还要有控制标记、完整可见尾部、静默间隔和前台所有权，才能返回 `ready`。选“前台另有进程”，检查哪个条件挡住了发送。

## 原版 DSH 如何判断可以继续

在 [`startupSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L117-L149) 观察第一条发送和后续空发送。[`startSend`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L328-L355) 把输入、取消和结算绑定到同一个操作。[`pollReadiness`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/session.ts#L554-L586) 可以从受控提示取得就绪证据，也能在达到探测时点后使用原版进程检查器的输入等待信息。[`startupTimeout`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L158-L171) 对整个启动过程计时，空发送不能无限延长总时限。

课程在 macOS 和 Linux 的默认 `pwsh` 前加了一层防护。[Go 的行规程检查](../go/cmd/dsh/sdk_editor.go) 通过主端描述符只读查询，[TS](../ts/sdk-bash.ts) 在支持的架构上调用 `tcgetattr`。课程没有复刻原版所有操作系统的输入等待探测。Windows 在 [Go 原生入口](../go/cmd/dsh/sdk_bash_windows.go) 使用 ConPTY，不套用 Unix 的进程组判断。这一支只有交叉构建证据。

## 进阶实作　给终端启动设置证据门槛

```sh
go run ./cmd/learn -deep 133
go test -overlay=./_deep133/overlay.json -v ./cmd/dsh -run '^TestDeep133'
```

在 `_deep133/sdk_terminal.go` 重建 [`terminalReadiness`](../go/cmd/dsh/sdk_terminal.go)，用[进阶测试](../go/cmd/dsh/deep133_test.go)检查。

进阶题已经把控制标记、尾部、前台归属组合为 `owned`。先保留普通发送以静默结束的能力，再单独堵住 PowerShell 启动阶段只凭静默放行的路径。删掉 `requiresPrompt`，检查哪一行失败。最后在仓库根构建后重复下面的用例，仍用原来的 10 秒单测上限。

```sh
DSH_TEST_PWSH=1 node --test --test-name-pattern='SDK PowerShell .* starts a fresh terminal' tests/contract.mjs
```

[132 别让用户的提示符替程序作决定](132-shellenv.md) ← [全书目录](README.md) → [134 一段多行脚本怎样只按一次回车](134-shellquote.md)
