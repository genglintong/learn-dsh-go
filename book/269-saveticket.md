# 269 第一次保存失败会堵住第二次吗

用户连续选了 a 和 b。第一次保存刚好被文件锁挡住，第二次很快完成。若两次都各开一个协程，最后可能是 a 写回文件，重启时用户会以为自己选错了。反过来，若把第二次保存绑在第一次成功上，第一次失败又会导致后面所有选择都存不下来。

在 `go` 目录运行

```sh
go run ./cmd/learn 269
go test -v ./_work -run '^Test269'
```

在 `_work/269_saveticket.go` 补全 `QueueSave`。先读[用例](../go/learn/269_saveticket_test.go)，再对照[参考实现](../go/learn/269_saveticket.go)。

## 用一个短循环建立正确预期

先实现同步版本。传入一个每次都记录名字的写入函数，让 a 失败，b 成功。检查三件事。

1. 尝试顺序始终是 a、b。
2. 第一项收到自己的失败，第二项收到自己的成功。
3. 默认值指向最后一次成功写入的选择。若两次都失败，默认值保持原样。

尝试写成 `saved = saved || write(name)`。第一次成功后，Go 会短路右侧表达式，于是第二次写入根本没有发生。先执行写入，再把布尔结果合并。运行测试时还能看到，返回最后一次的成败也无法代替每一个调用者的结果。

## 进阶实作　实现按提交顺序执行的保存队列

```sh
go run ./cmd/learn -deep 269
go test -overlay=./_deep269/overlay.json -v ./internal/profile -run '^TestDeep269'
```

在 `_deep269/default.go` 重建 [`Enqueue`](../go/internal/profile/default.go)，用[进阶测试](../go/internal/profile/deep269_test.go)检查。

## 用两类通道拆开顺序与结果

在 [Go 的 Enqueue](../go/internal/profile/default.go) 找到 `prev`、`done` 和 `result`。拿短锁时只登记自己的顺序，真正的文件工作放到锁外。前一项关闭 `done` 告诉下一项可以开始了。给当前调用者的错误单独送进容量为一的 `result`。即使它暂时没读结果，队列也可以继续。

```sh
go test -race -v ./internal/profile -run '^(TestProfileDefaults|TestDeep269Queue)$'
```

进阶测试用两个通道明确卡住第一项，再提交第二项。放开后第一项得到磁盘错误，第二项成功。没有通过等待固定毫秒数猜谁先运行。

## 原版 DSH 怎样让后续保存继续

看 [`saves`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts#L49-L56) 初始化的 Promise。[`saved`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts#L83-L94) 是本次任务，调用者等待它，所以能看见本次失败。队列尾部另接错误处理，让后面的任务仍能开始。对应 [TS 的保存实现](../ts/profile.ts)。

再看会话控制器调用 [`saveSelection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L178-L185) 的位置。它已经把选择写进会话，可以向用户返回选择成功。后台保存失败影响未来默认值，不能撤销已经发生的会话事实。课程关机时仍等待这批后台写入完成，失败只记固定错误码。

[268 换个模型为何强度也应该变](268-savedefault.md) ← [全书目录](README.md) → [270 有一个提供方失联菜单还能用吗](270-picker.md)
