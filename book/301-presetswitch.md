# 301 只在第一句话之前允许切换

点了两次“整理清单”，只该存一条选择记录。更棘手的情况是第一次保存还没完成，用户又发出了第一条消息。模型已经按原来的工具集合开始工作，此时再切换会让记录和执行对不上。

在 `go` 目录运行

```sh
go run ./cmd/learn 301
go test -v ./_work -run '^Test301'
```

在 `_work/301_presetswitch.go` 补全 `CanSwitchPreset`。先读[用例](../go/learn/301_presetswitch_test.go)，再对照[参考实现](../go/learn/301_presetswitch.go)。

## 把决定放进队列里

先把一次选择拆成三问，注意顺序。

1. 回合已经开始或曾经完成过吗？是就拒绝。即使目标刚好和现有值相同，也要先守这个边界。
2. 目标与当前绑定是同一个挂载版本吗？同名换版要重新处理。
3. 会话里已经记录了这个编号吗？内存默认挂上了 `store`，不代表日志里一定记过它。

把同一个会话的请求串行处理，让第二次操作排到队首时再看这些状态。其他会话使用各自的锁。进阶测试先让保存函数返回短写错误，检查旧工具 `stock` 仍然可用。随后重试两次，最终只写入一次并切到 `toy`。

## 进阶实作　把并发选择排成单会话队列

```sh
go run ./cmd/learn -deep 301
go test -overlay=./_deep301/overlay.json -v ./internal/preset -run '^TestDeep301'
```

在 `_deep301/binding.go` 重建 [`Select`](../go/internal/preset/binding.go)，用[进阶测试](../go/internal/preset/deep301_test.go)检查。

## 原版和课程版在哪里分叉

原版 DSH 的 [`select`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L376-L381) 把请求接到代理自己的 Promise 后面。[`generationFor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L382-L387) 配合投影判断能否跳过。真正变化时它先重组、通知工具变更，再把选择追加到会话。[`guard`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L389-L393) 把这次拒绝从后续排队链里隔开，调用者仍能看到错误。

课程版把磁盘失败当作单独的教学情景。Go 的 `Select` 和 [TypeScript 的 select](../ts/preset.ts)先持有新版本，写入成功后才交换绑定并归还旧引用。写失败就归还新引用，旧绑定留在原处。这个顺序和原版不同，课程内也没有发全局的工具变更通知。

再读[宿主用例](../tests/sdk-preset-host.mjs)。它让本机模型暂时不返回，在工作途中发送选择请求，预期收到 `agent-preset/locked`。这样测试真正经过了正在执行的回合。

[300 从会话头读出的预设为什么过期了](300-presetevent.md) ← [全书目录](README.md) → [302 预设详情里哪些字段可以发给客户端](302-presetview.md)
