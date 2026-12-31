# 12 三次查询，两个槽位，按什么顺序交卷

给你三个只读查询 A、B、C，最多同时跑两个。A 要等到 C 已经开始才肯返回，B 很快。你会不会先开 A、B 两个 goroutine，调用 `WaitGroup.Wait`，再开 C？

先画等待关系。A 等 C，C 等第一组结束，第一组又等 A。把超时从 3 秒调到 30 秒，只会让这次失败慢 27 秒。

## 1　用通道把偶发时序变成必现条件

```sh
go run ./cmd/learn 12
go test -v ./_work -run '^Test12([^0-9]|$)'
```

读 `12_batch_test.go`，把里面的 `startedC` 当成一盏只亮一次的灯。`C` 一开始就 `close(startedC)`，`A` 通过 `select` 等待通道关闭或上下文取消。`B` 直接返回。测试没有猜测哪一个线程更快，唯一的三秒上限用来让错误实现也能退出。

`_work/12_batch.go` 中的 `batchModel` 第一次请求发出三个 `lookup`，第二次把收到的工具结果按消息顺序拼成字符串。目标既要求 `ABC`，又要求 `tool.result` 事件的 ID 顺序是 A、B、C。只在最后把字符串排个序骗不过事件检查。

## 2　分两次改配置，亲眼观察各自的作用

先只把 `MaxParallelToolCalls` 从 1 改为 2，重跑测试。程序仍可能等到取消。为什么？调度器不知道 `lookup` 能不能与别的动作重叠。查看 [`Registry.parallel`](../go/harness/tools.go)，缺少安全声明时会走独占路径。

再在 `harness.Tool` 的构造里加入下面这个字段。

```go
ConcurrencySafe: func(any) bool { return true },
```

只有这个教学工具的各次读取互不写入共享资源，所以可以承诺并行安全。真实项目里，同名工具可能因参数不同而涉及写入，需按能力与参数判断。改完后保持 `Rounds: 2`，把调用交给 `app.RunSDKObserved`。普通 `Run` 的教学循环仍按顺序执行。

```sh
go test -v ./_work -run '^Test12([^0-9]|$)'
go test -race ./_work -run '^Test12([^0-9]|$)' -count=10
```

第二条用于支持 Go 竞态检测的开发环境。它能发现部分未同步并发访问，正确的业务顺序还要看第一条里的断言。

## 3　区分“空出执行名额”和“可以发表结果”

把 [Go `executeToolBatch`](../go/harness/tool_batch.go) 的变量 `next`、`active`、`committed` 写成三列。看一种合法时序，假设 C 比被唤醒的 A 更早交回结果。

| 时点 | next 已放行 | active 在执行 | committed 已发布 | 等着前项的结果 |
| --- | --- | --- | --- | --- |
| 放行 A、B | 2 | 2 | 0 | 无 |
| B 返回 | 2 | 1 | 0 | B |
| 放行 C | 3 | 2 | 0 | B |
| C 返回 | 3 | 1 | 0 | B、C |
| A 返回 | 3 | 0 | 3 | 无 |

工作 goroutine 只负责执行工具和发回带原下标的 `toolSlot`。协调者接收完成通知，减少 `active`，把结果放入 `slots[index]`。`commitReady` 从 `committed` 开始，只能跨过连续就绪的前缀。B 虽然暂时不能被模型看到，却能立即腾出执行名额给 C。

读到函数开头的 `defer` 时再问自己，若观察者突然写盘失败，已经开始的 goroutine 谁负责接收结果？这里会排空仍在执行的任务。工具自身也必须理会取消，否则等待它们退出仍可能卡住。

## 4　逐处核对原版 DSH

1. [`executionMode`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L169-L179) 查 `isConcurrencySafe`，只有明确为真才并行，缺失、异常都保守处理。TS 课程可从 [`Registry.parallel`](../ts/tools.ts) 对读。
2. [`executeToolBatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L54-L81) 准备每次执行，决定并行组或独占组。原版和本项目 SDK 的默认并发数可分别查 [`DEFAULT_MAX_PARALLEL_TOOL_CALLS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L23-L25) 与 Go 文件顶部。本实验特意指定 2 才能看到补位。
3. [`fillPool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L186-L202) 用在途数量决定可否继续投放。[`commitReady`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L138-L150) 再按原位置向前发布。对照 [TS `runSDKToolBatch`](../ts/sdk-tool-scheduler.ts)，圈出调度者和工具体各自修改的变量。
4. [`sourceEventSeqs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L243-L266) 让结果指回调用事件。这里用事件的 `CallID` 检验顺序，完整会话还需要事件级别的来源。

## 进阶实作　亲手写调度器

现在拿掉 `executeToolBatch` 的实现，从只能顺序运行的一段代码开始。测试新增一个会改价格的 W，让先前的时序题多出副作用。

```sh
go run ./cmd/learn -deep 12
go test -overlay=./_deep12/overlay.json -v ./harness -run '^TestDeep12([^0-9]|$)'
```

编辑 `_deep12/tool_batch.go` 的 `executeToolBatch`。[本关测试](../go/harness/deep12_test.go) · [运行时原文件](../go/harness/tool_batch.go)

这条命令只在构建时替换调度器。如果串行起点卡了几秒，先从 `TestDeep12RefillAndBarrier` 找出是谁在等谁。第二条失败路径发生在持久化 B 的开始记录时。调度器这时还欠 A 一次接收，不能直接返回。

**第一轮，只管填槽。** 建一个 `[]toolSlot`，长度等于整批。只允许协调者修改 `next`、`active`、`committed`。把 `done` 做成容量为 `min(limit, len(calls))` 的通道，`limit<=0` 取默认值。复用文件下方的 `runDispatchedTool`，它即使遇到 panic 也会向通道交一次结果。先用下列伪代码写出外层循环。

```text
只要还有未启动或未收回的任务
  只要名额未满，下一项允许启动，且没有取消
    先记 start，调用 prepare，给真正启动的工作分配下标
    试收已经完成的工作，不等待还没完成的人
  若仍有在途工作，阻塞收回其中一件
  否则退出
```

**第二轮，只发布连续前缀。** 收到结果先减 `active`，如果工作自身返回异常就交还错误，否则写入 `slots[index]`。只要 `slots[committed].ready` 就 `settle` 一项，成功才推进 `committed`。试着交换“减在途数”和“只在发布后减在途数”两种位置，推演 B 已经结束、A 还在等待的状态。`prepare` 有时直接返回失败结果，这种情况不启动 goroutine，也要占据自己的结果位置。

**第三轮，保证独占。** 用 `registry.parallel(call)` 判断。队首 W 必须等到 `active==0`。W 在途时不允许再开任何工作。它完成后才放行 D。测试中 W 把价格从 7 改为 9，A、B、C 必须读到旧价，D 必须读到新价。仅仅让结果排序正确还不够。

**第四轮，收好失败分支。** 在函数开头登记 `defer`，异常退出时接完剩余 `active` 个结果。若是取消，停止补位，给已启动但尚未结算的成功动作标记 `ToolAborted`，尚未启动的每项补 `start` 和 `abortedBeforeDispatch`。对照 [`settlement.skip`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L206-L230)。原版用 Promise 等待，Go 用通道回收。两边都区分取消、内部错误以及已经发生的副作用。

完成后再从另一个包启动它，用第 12 章的模型调用你的新调度器。

```sh
go test -race -count=10 -overlay=./_deep12/overlay.json ./learn -run '^Test12([^0-9]|$)'
```

最后给自己加一个条件。假设写入日志会耗时，期间 A 已经结束，继续投放 C 前应该先收 A 吗？找出参考实现中的 `commitCompleted`，解释它为什么既要循环，又要有 `default` 分支。

## 进程退出之后再做一次检查

让模型一次请求十二个工具，等前十个真正进入工具体再关闭。先确认十个正在执行的调用收到取消，剩余两个仍有配对的开始与跳过结果。到这里能证明这轮已收尾。再让另一种语言接手续跑，才能检查下一轮是否真的读得懂这些记录。

在仓库根目录运行

```sh
npm run build
node --test --test-name-pattern='chapter 12 .*SDK drains ten active tools' tests/contract.mjs
```

这个实验曾在 [Go 调度夹具](../go/cmd/dsh/sdk_scheduler_fixture_test.go) 中稳定失败。夹具为替换工具而手工启动 SDK，给了空配置。结果 `request/header` 标记输出上限和推理强度都由适配器补齐，配置里却没有这两项。工具结果全都配对，[TypeScript 读档器](../ts/sdk-request-header.ts) 却在第一条请求头就拒绝恢复。把写入端与 [TS 启动夹具](../tests/sdk-scheduler-fixture.mjs) 对照，让 Go 也经过标准配置解析，确认写下 `maxTokens=256000` 和 `reasoningEffort=high`。保留原来的十秒上限。若要自己复现，在临时副本把 `loadSDKConfig(nil)` 改成 `sdkRuntimeConfig{}, nil`，观察新增断言先指出缺失字段。

## 先确认故障发生在哪一层

在 [调度验收](../tests/contract.mjs) 搜 `schedulerPort`。如果第一条 Go 测试写着 `hookFailed`，栈顶是 `build.error`，此时还没有 A、B 两个工具，更谈不上投放 C。先用 `go test -o` 留下同一份经过测试的二进制，再把路径交给 Node，可将构建和协议分开验证。先在根目录跑过 `npm run build`，再执行下面两条。

```sh
fixture=$(mktemp -d)
(cd go && go test -o "$fixture/scheduler" ./cmd/dsh) &&
DSH_TEST_GO_SCHEDULER_BIN="$fixture/scheduler" node --test --test-name-pattern='^chapter 12 (Go|TypeScript) SDK' tests/contract.mjs
```

[整体验收入口](../tests/verify.mjs) 做的正是这件事，先用 `go list` 拆出命令包，再跑其余包。只选本章时仍能独立编译。试着让临时目录里的 `go` 包装器只拒绝 `test -c`，比较两次运行。Go 的三个用例以及 TypeScript 关停后交给 Go 的用例都需要这份程序。

## 做一次设计评审

给 A、B、C 中间插入一个会改价格的 W。要求 A、B 读旧价，C 读新价。画好 `A B | W | C` 三段，思考什么时候 W 才能开始，以及 C 能否越过正在审批的 W。单纯加锁能保证同一时刻只有一人写，无法保证所有后来的读都在那次写之后。下一章就让一次写操作停在审批边界上。

[失败用例](../go/learn/12_batch_test.go) · [Go 参考实现](../go/learn/12_batch.go)

---

[11 上下文放不下时，保留哪几条消息](11-window.md) ← [全书目录](README.md) → [13 发出编辑请求之后，谁有权放行](13-gate.md)
