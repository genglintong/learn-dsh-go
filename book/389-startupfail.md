# 389 启动就失败时还该输出哪些信息

把未知选项、找不到的会话号、普通内部异常依次送给启动器。第一个还没进入运行器，后两个已经跨过参数边界。错误通道和可展示的细节由发生位置决定。

在 `go` 目录运行

```sh
go run ./cmd/learn 389
go test -v ./_work -run '^Test389'
```

在 `_work/389_startupfail.go` 补全 `StartupFailure`。先读[用例](../go/learn/389_startupfail_test.go)，再对照[参考实现](../go/learn/389_startupfail.go)。

## 动手跟一次状态变化

1. **确认错误出现阶段**。找到 `if stage == "argv"`。参数还没被接受时不应该写出虚假的会话头。机器模式只交付一个可以解析的错误行。
2. **先生成适合展示的消息**。找到 `switch code`。使用固定原因说明未知失败，避免把参数、环境变量或路径等细节混入终端记录。
3. **检查通道和状态**。找到 `return "stdout + stderr "`。启动后失败时需要明确告诉调用者任务失败。机器输出和终端诊断可以同时存在，不能重复启动。

## 原版 DSH 在哪里做这件事

- [`boundJsonLine`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L105-L114) 参数错误在启动阶段转换成机器可读的一行，设置失败状态并停止解析。
- [`fail`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L280-L285) 运行器的异常出口同时考虑机器行、诊断通道和退出码，原版会沿用错误消息。
- [`appExit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L442-L451) 运行器依靠启动器注入的退出接口，异步异常回到统一失败处理函数。

## 进阶实作　让启动错误只暴露必要说明

```sh
go run ./cmd/learn -deep 389
go test -overlay=./_deep389/overlay.json -v ./cmd/dsh -run '^TestDeep389'
```

在 `_deep389/headless.go` 重建 [`oneShotFailure`](../go/cmd/dsh/headless.go)，用[进阶测试](../go/cmd/dsh/deep389_test.go)检查。

在仓库根目录运行 `node --test --test-name-pattern='CLI headless' tests/contract.mjs`，先用 `npm ci && npm run build` 准备两个端口。测试使用临时目录和回环模型。课程对未知内部错误采用固定说明，避免把本地路径和请求细节带入日志。原版包对照需要另行指定测试入口。

对照 [TypeScript 的 `failure`](../ts/headless.ts) 和 Go 的 `oneShotFailure`，比较参数错误、会话缺失和内部异常，核对通道与隐私边界。

[388 终端已经有答案为什么命令仍会失败](388-runexit.md) ← [全书目录](README.md) → [390 把一行参数交给两个解析器](390-argprefix.md)
