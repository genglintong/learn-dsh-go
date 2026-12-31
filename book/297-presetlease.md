# 297 预设还在列表里就一定能用吗

故障菜单里仍然显示一个叫 `bad` 的预设，这有助于修配置。现在用户点了它，能直接取出其中的工具吗？再考虑一次正常检查期间，维护者恰好卸载了同名旧版本。我们需要一个从查找过渡到使用的明确时刻。

在 `go` 目录运行

```sh
go run ./cmd/learn 297
go test -v ./_work -run '^Test297'
```

在 `_work/297_presetlease.go` 补全 `PinPreset`。先读[用例](../go/learn/297_presetlease_test.go)，再对照[参考实现](../go/learn/297_presetlease.go)。

## 把每次借用记下来

把初始引用数设成 2，代表已有两个会话使用这份实例。查不到编号时返回错误，引用数保持 2。找到定义却带有启动诊断时也保持 2。只有取得可用实例后才变成 3。

Go 里把持有某个版本、离开时负责归还它的对象叫作 `Lease`。它保存具体版本的指针。试着只存预设编号，归还时再查一次目录。如果归还前编号已经指向另一份实例，就会扣错引用。

进阶时用默认值和显式 `store` 各借一次，比较两份租约的 `Key`。键相同表示借到同一版本。两份租约各自有独立的归还责任。连续关闭第一份两次，第二份仍然占一个引用。

## 进阶实作　取得版本引用时再次确认可用性

```sh
go run ./cmd/learn -deep 297
go test -overlay=./_deep297/overlay.json -v ./internal/preset -run '^TestDeep297'
```

在 `_deep297/binding.go` 重建 [`Acquire`](../go/internal/preset/binding.go)，用[进阶测试](../go/internal/preset/deep297_test.go)检查。

## 异步查找中间能发生什么

原版 DSH 的 [`retain`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L259-L273) 会等待诊断。等待期间声明有机会被更换，恢复执行后需要对比定义对象，发现过期就重试。[`mount`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L308-L316) 取得临时引用，在绑定完成或抛错时都归还它。只想临时检查时，可以看 [`acquireScope`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L400-L408) 返回的异步释放对象。

课程 Go 用互斥锁保护查找和递增。工厂已经在注册时同步完成，因此持锁期间无需等网络或插件启动。拿到租约后立即安排 `defer lease.Close()`，让失败分支也能归还。[TypeScript 版本](../ts/preset.ts)把一次性释放放在闭包里。

用[三端对照脚本](../tests/preset-peer.mjs)的 `Lease` 场景判断是否学会了。先写下你预测的存活版本数，下一章再解释为什么下架之后它还大于零。

[296 读库存的插件先写了怎么办](296-presetready.md) ← [全书目录](README.md) → [298 删除菜单项后谁还在用旧工具](298-presetretire.md)
