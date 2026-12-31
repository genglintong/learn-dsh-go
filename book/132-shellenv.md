# 132 别让用户的提示符替程序作决定

## 谁能决定新终端打印什么

给父进程准备四个值。`LANG=C` 有用，旧的 `PS1` 与 `PROMPT_COMMAND` 属于 Bash，`NO_COLOR=0` 和这次的无色输出要求冲突。现在把这四项送到 PowerShell。先想好两件事，哪些键会出现在子进程里，调用结束后父进程还剩什么。

在 `go` 目录运行

```sh
go run ./cmd/learn 132
go test -v ./_work -run '^Test132'
```

在 `_work/132_shellenv.go` 补全 `PowerEnv`。先读[用例](../go/learn/132_shellenv_test.go)，再对照[参考实现](../go/learn/132_shellenv.go)。

## 给两个方向各写一条断言

先试最短的写法，直接执行 `env["NO_COLOR"] = "1"`，再返回 `env`。看上去子进程读到的值对了，父进程也跟着变了。Go 的 map 赋值只复制指向同一份数据的描述。若传入的是 `nil`，这一步还会直接恐慌。

1. 用 `make` 新建目标表。即使输入为空，结果也能保存固定配置。
2. 遍历原表，跳过两个 Bash 提示符键。普通语言设置要留下。
3. 循环结束后再设置 `NO_COLOR`。把这行移到循环前，原表里的 0 会重新覆盖 1。
4. 跑测试，同时看返回值和原表。再在阅读器里选“空环境”，结果仍应包含 `NO_COLOR=1`。

## 原版 DSH 把哪些事情留给了外层

[`childEnvironment`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L62-L83) 收到的是已经过宿主处理的环境。它给子进程补上终端类型、分页器和归属信息。PowerShell 单独设置颜色开关。再看 [`PWSH_PROMPT_SETUP`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash/src/index.ts#L85-L96)，其提示符是稍后装入的函数。只把 Bash 的变量照抄过去，PowerShell 不会替我们发出就绪信号。

独立进程没有交互提示符。读 [`spawnSpec`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/pwsh-local/src/index.ts#L197-L223)，从左向右标出通用覆盖项、业务环境、会话环境三层，想一想同名键最后归谁。课程的 [Go 独立入口](../go/cmd/dsh/sdk_jobs.go) 先筛选允许的变量，[持久入口](../go/cmd/dsh/sdk_terminal.go) 则先过滤敏感变量和带身份的代理地址，再由 [TS 对应实现](../ts/pwsh.ts) 中的同类规则对照。

## 进阶实作　整理子进程的环境变量

```sh
go run ./cmd/learn -deep 132
go test -overlay=./_deep132/overlay.json -v ./internal/pwsh -run '^TestDeep132'
```

在 `_deep132/command.go` 重建 [`Environment`](../go/internal/pwsh/command.go)，用[进阶测试](../go/internal/pwsh/deep132_test.go)检查。

真实进程收到的是 `KEY=value` 数组。只在第一个等号处分开，`PATH` 里值的内容不能被顺带截断。Windows 环境名不区分大小写，`ps1` 也要处理。临时把 `strings.ToUpper` 去掉，用测试定位遗漏。

课程额外关闭了新建终端的交互历史保存。Bash 子进程把历史文件指到空设备。PowerShell 在装入提示符前让已加载的 PSReadLine 停止保存新输入。它们都只改子进程。这个选择不删除旧历史，也不改变会话日志的保存规则。终端依然能在当前进程权限内读写文件。

在仓库根目录构建后运行以下检查。用例只返回设置是否生效，不把环境内容写进断言。这里的“归属”只说明变量已交给正确类型的子进程，不证明跨系统的进程隔离。

```sh
DSH_TEST_PWSH=1 node --test --test-name-pattern='SDK terminal privacy|SDK PowerShell .* (projects owner|keeps the line editor)' tests/contract.mjs
```

[131 同样是命令，为什么第二次看不到变量](131-shellscope.md) ← [全书目录](README.md) → [133 屏幕出现提示符，为什么还不能发命令](133-readyproof.md)
