# 347 收到取消请求就能回答已取消吗

点击取消之后，第二次安装什么时候可以安全开始？上章解决了是否还来得及的问题，但接受取消那一刻，子进程可能还没退出，旧清单可能还没恢复，写锁也仍在当前安装手中。

在 `go` 目录运行

```sh
go run ./cmd/learn 347
go test -v ./_work -run '^Test347'
```

在 `_work/347_cancelreceipt.go` 补全 `StopInstall`。先读[用例](../go/learn/347_cancelreceipt_test.go)，再对照[参考实现](../go/learn/347_cancelreceipt.go)。

## 让两名调用者观察同一项工作

一个客户端等结果，另一个发取消。二者都带 `requestId`，先从运行表找到同一项工作。已经进入应用时，返回 `too-late`。找不到记录时，返回 `not-running`。中断还来得及时只发出停止信号。要等到清理完成，取消方才能确认 `cancelled`。

等待者得到的却是一份完整结果，包括停止在哪个阶段以及磁盘是否发生变化。两种返回值各自回答不同问题，不能混用。

## 进阶实作　等待安装结束再答复取消

```sh
go run ./cmd/learn -deep 347
go test -overlay=./_deep347/overlay.json -v ./internal/plugin -run '^TestDeep347'
```

在 `_deep347/package_control.go` 重建 [`CancelInstall`](../go/internal/plugin/package_control.go)，用[进阶测试](../go/internal/plugin/deep347_test.go)检查。

## 用通道把清理卡在中间

进阶测试先让第一轮进入应用，再请求取消，断言控制上下文没有被关闭。第二轮把取消放进另一个协程，收到 `ctx.Done()` 后先不结束任务。此时读取消回执的通道应该还没有值。调用 `end` 释放等待者，才允许返回已取消。

原版 DSH 的 [`waitForInstall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1166-L1169) 读取原来那份异步结果，[`cancelInstall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1176-L1181) 做阶段判断。它调用中止器之后仍然等到 [`control`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1182-L1185) 记录的结果落定。Go 用 `done` 通道广播，[TS](../ts/plugin-package-operations.ts) 复用同一个 Promise。再看 [Go 的请求分派](../go/cmd/dsh/sdk_packages.go)，安装与等待都不能堵住读取下一行请求的协程，否则取消消息根本进不来。

[346 最后一次可以取消的时刻在哪](346-commitpoint.md) ← [全书目录](README.md) → [348 升级失败后如何找回可用旧版](348-restoreversion.md)
