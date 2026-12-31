# 87 工具到期，谁来报告超时

第 84 章等作业时可以提前返回，进程继续。换成一次文件搜索，执行超时以后还让它在后台一直占着管道，就容易泄漏资源。这一次需要让正在工作的工具知道应该停下，再等它确认退出。

## 第一步　同一条命令，只改装配

在仓库根目录运行

```sh
npm run build
node --test --test-name-pattern='SDK deadline Go' tests/contract.mjs
```

对照[搜索配置](../examples/search.patch.yml)和[超时策略](../examples/timeout.patch.yml)。实验只把 `grep`、`glob` 的声明改成 1 毫秒。第一轮没有装策略，它们都成功。第二轮加入策略，同一目录返回 `TOOL_TIMEOUT`。两轮最后都能用 `read` 读回文件。第三轮恢复正常预算，故意漏传搜索参数，这次仍然是 `INVALID_ARGS`。

这组输入解释了为什么“工具有 `timeoutMs`”还不够。装入策略的宿主要读到当前实际执行的那个工具的声明。既不能给每次调用随手套同一个时长，也不能只在搜索子进程上单独安装一个永远生效的计时器。

在 `go` 目录运行

```sh
go run ./cmd/learn 87
go test -v ./_work -run '^Test87'
```

在 `_work/87_toolclock.go` 补全 `DeadlineResult`。先读[用例](../go/learn/87_toolclock_test.go)，再对照[参考实现](../go/learn/87_toolclock.go)。

## 第二步　拖动用户撤销的时刻

阅读器里选择“策略先到”。工具自己需要 80 毫秒，执行预算 25 毫秒，模拟收尾需要 7 毫秒。试着先回答“谁最早要求停止”，再算“什么时候能把结果给模型”。

| 撤销时刻 | 先发生的事件 | 返回时刻 | 错误 |
| --- | --- | --- | --- |
| 15 | 用户撤销 | 22 | `ABORTED` |
| 27 | 策略到期 | 32 | `TOOL_TIMEOUT` |
| 不撤销 | 策略到期 | 32 | `TOOL_TIMEOUT` |

滑块拨到 25 时，小模型约定在同一毫秒先看用户撤销。真正的并发执行只能用最早被接受的取消原因裁定。让工具改成 12 毫秒完成，它根本不会进入清理分支。接着关掉策略，看看为什么原来的 25 毫秒不再起作用。

## 第三步　读原版 DSH 的执行包装

从 [`timeoutMs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/timeout-policy/src/index.ts#L55-L63) 读到 [`deadline`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/timeout/src/index.ts#L99-L120)，跟踪原信号和计时信号的合并。再到 [`toolTimeoutResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/timeout-policy/src/index.ts#L64-L80)，注意它先等 `next()` 返回，才检查归属。[`timeoutOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/timeout/src/index.ts#L206-L212) 用超时原因和策略代码做分类。后续监听器拿回的仍然是原始信号。

[Go 工具分发](../go/harness/tools.go)先执行前置检查，再调用带策略的执行函数。[Go 子上下文](../go/harness/deadline.go)每次都创建独立原因并用 `context.Cause` 判断，连父级传入同名错误都不抢认。[TS 包装](../ts/deadline.ts)用本次建立的原因对象判定。原版按原因类型和代码分类，课程在同名嵌套时进一步按对象身份区分，不能由此推出所有嵌套插件的行为相同。

## 进阶实作　等工具清理完再报告超时

```sh
go run ./cmd/learn -deep 87
go test -overlay=./_deep87/overlay.json -v ./harness -run '^TestDeep87'
```

在 `_deep87/deadline.go` 重建 [`runWithDeadline`](../go/harness/deadline.go)，用[进阶测试](../go/harness/deep87_test.go)检查。

先写成计时器一响就从 `select` 返回，不等工具结束。`TestDeep87OwnDeadline` 会抓住提前 7 毫秒的结果。再只按错误文字判断归属，`TestDeep87ParentWins` 会失败。最终实现必须等回调收尾，正常完成也要释放计时器。如果工具根本不理会取消信号，合作式截止机制本身无法强制它停下。

[86 重启后能看到结果，为什么不能再停止它](86-jobreopen.md) ← [全书目录](README.md) → [88 没人等待的三个节拍，要补发吗](88-ticks.md)
