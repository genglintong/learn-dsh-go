# 429 点过一次允许，为什么还是没有打印

打印申请停在审批框里。你看过名称和参数，点了“一次允许”。为什么程序仍然拒绝打印？

先在 `go` 目录运行一次实际调度。请在看结果前写下三个数，策略被问了几次，打印机收到了几次调用，下次打印的编号是多少。

```sh
go test -v -count=1 ./internal/mcp -run '^TestShopListingBoundary$/^等待审批时$'
```

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 429
go test -v ./_work -run '^Test429'
```

打开 `_work/429_secondlook.go`，补全 `CheckTwice`。先读[测试输入和预期](../go/learn/429_secondlook_test.go)，再核对[参考实现](../go/learn/429_secondlook.go)。

## 一次等待把执行分成了两段

先考虑普通的远端工具。暂时把第 431 章专门讨论的程序内部绑定放到一边。你可以让 `policy` 扮演一个慢审批框，在它返回前把目录 A 切到 B。

| 准备时是原定义 | 策略返回 | 执行时是原定义 | 结果 |
| --- | --- | --- | --- |
| 是 | 允许 | 是 | 打印一次 |
| 是 | 允许 | 否 | UNKNOWN_TOOL |
| 否 | 允许 | 是 | UNKNOWN_TOOL |
| 否 | 拒绝 | 否 | HOOK_DENIED |

1. 先读取 `current()`，保存是否成功捕获。练习里的布尔值是“本次请求的原定义仍有效”，实际身份判断用的是第 426 章的引用。
2. 调用 `policy`。它可能马上拒绝，也可能请求人工审批。原版的普通未知名字也能到达这里，因为策略还能针对调用名给出更具体的拒绝原因。
3. 如果审批通过，先检查准备时是否曾捕获，再重新读取当前有效性。只有两个时刻都成立，才进入 `printOne`。
4. 在 Go 中观察短路行为。`!captured` 为真时，不用再查一遍目录。第一个时刻没有拿到对象，第二个时刻出现的同名对象无权补位。

### 在审批回调里换一次定义

打开 [Test429SecondLook](../go/learn/429_secondlook_test.go)。把第二组输入单独展开。这里用一个闭包模拟等待，整个例子在同一个 goroutine 上就能复现。练习通过后，把这段放到自己练习目录的 `Test429SecondLook` 函数末尾，重跑本章的 `go test -v` 命令。

```go
current, prints := true, 0
check := func() bool { return current }
approve := func() bool {
    current = false // 等待期间，最初的工具被换掉
    return true
}
result := CheckTwice(check, approve, func() { prints++ })
t.Log(result, prints)
```

先在 `approve` 返回处停一下。`captured` 保留了审批前的 `true`，再调用 `check()` 才会读到 `false`。按原版 `capturedDefinition` 的检查顺序，最后应拿到 `UNKNOWN_TOOL`，`prints` 为 0。把两处布尔值互换，审批时才出现的工具也不能执行。能用同一条规则解释这两个反例，才算理解了为什么要保存第一次观察。

## 用反例检查实现

只保留第一次检查，在审批中途换表，打印机会多收到一条请求。只保留最后一次检查，审批时补上缺失工具也能打印。两个反例都要运行。再把未知名字立刻返回 `UNKNOWN_TOOL`，最后一行会丢掉原版的 `HOOK_DENIED`。

## 原版 DSH 怎样处理这一步

- [`visible`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L188-L204)　先定位当前可见对象，再读独立的拒绝检查。缺少可见对象与直接被拒绝有何区别？
- [`serviceAsk`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L265-L278)　在工具执行前停止一步。请求审批和用户答复之间，另一个会话可以刷新工具目录。
- [`capturedDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L125-L133)　对照准备阶段捕获的对象和此刻查到的对象。原版不会用一个后来出现的对象填补空缺。

原版在 `createExecution` 读可见定义，然后等 `tools/pre-execute` 与审批，进入工具体前由 `capturedDefinition` 复查。Go 的 `prepare` 返回一个稍后才执行的函数。TS 的 `dispatchSDK` 在 `await before(...)` 后回到待执行路径。两端都不会用新查到的另一份定义替换旧对象。

## 进阶实作　点过一次允许，为什么还是没有打印

```sh
go run ./cmd/learn -deep 429
go test -overlay=./_deep429/overlay.json -v ./harness -run '^TestDeep429'
```

编辑 `_deep429/tools.go` 中的 `prepare`。检查[进阶断言](../go/harness/deep429_test.go)，再对照 [Go 运行时](../go/harness/tools.go)和 [TypeScript 的 `dispatchSDK`](../ts/tools.ts)。

先在 `TestDeep429NoTransferThroughApproval` 中给 `checks`、`bodies` 下断点。再去[跨进程测试](../tests/sdk-mcp.mjs)找 `after approval`。观察者会话确认新目录已经出现在模型请求中，才回复 `allowed-once`。真实的工具列表更新取代了练习里直接修改布尔值的动作。

[428 能不能并行，先问谁还有资格回答](428-liveclass.md) ← [全书目录](README.md) → [430 标签已经打印，换表后应由谁交回回执](430-inflight.md)
