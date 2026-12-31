# 267 文件已替换就算改成功了吗

上一章把候选文件安全地放到了目标路径。接着，插件收到新价格，发现这个价格不在它能接受的范围里，启用失败。如果服务只返回“保存失败”，文件已经改了，下一次重启还会重复失败。我们需要把磁盘和运行中的服务分开观察。

在 `go` 目录运行

```sh
go run ./cmd/learn 267
go test -v ./_work -run '^Test267'
```

在 `_work/267_reactivate.go` 补全 `PublishChange`。先读[用例](../go/learn/267_reactivate_test.go)，再对照[参考实现](../go/learn/267_reactivate.go)。

## 给每一步放一个检查点

让旧价格是 12，新价格是 15。运行小练习时记录三项结果。文件当前是什么值，内存最后一次确认的值是什么，这次操作应该报告什么。

| 情况 | 磁盘 | 内存最后确认 | 报告 |
| --- | --- | --- | --- |
| 新配置启用成功 | 15 | 15 | 成功 |
| 启用失败，恢复成功 | 12 | 12 | 已回滚 |
| 启用失败，外部又写入 18 | 18 | 12 | 保留外部修改 |
| 旧文件已恢复，服务恢复失败 | 12 | 12 | 恢复需检查 |

最后一行尤其容易漏掉。内存快照还记着 12，并不能证明插件的外部资源也恢复好了。真实系统要把这次恢复失败单独交给调用者处理。

## 进阶实作　在启用成功之后发布内存视图

```sh
go run ./cmd/learn -deep 267
go test -overlay=./_deep267/overlay.json -v ./internal/profile -run '^TestDeep267'
```

在 `_deep267/editor.go` 重建 [`apply`](../go/internal/profile/editor.go)，用[进阶测试](../go/internal/profile/deep267_test.go)检查。

## 从启用失败走一圈

先读进阶测试里的 `Reconcile`。这个回调表示让运行中的服务跟上配置。它依次看到 `base`、`broken`、`base`，中间一次主动返回错误。把内存赋值移到回调前，想想其他协程在回调等待期间会读到哪份快照。正常实现应在验证和协调都成功后，再换掉对外可见的值。

再读 [编辑器](../go/internal/profile/editor.go) 中的 `commit` 和[共用写入函数](../go/internal/atomicwrite/publish.go) `Publish`。替换时在同目录建立私有临时文件，写入并同步再重命名。失败恢复使用之前读出的原文，避免重建时改掉注释。回滚分支用 `context.WithoutCancel`，否则最初那次取消可能让恢复根本没有机会开始。

## 原版 DSH 的两个恢复动作

[`commit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L243-L255) 取得原文，[`writeFileAtomic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L277-L282) 写入候选，[`reconcile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L279-L286) 使运行态跟上变化。失败时再次原子写回旧文档，并尝试恢复旧运行态。原版给二次恢复失败留下警告。课程的 Go 和 [TS 编辑器](../ts/profile.ts) 还会复查文件并返回单独的回滚错误，防止覆盖已出现的外部版本。

这里处理的是进程仍活着时可捕获的启用错误。突然断电之后怎样判断插件副作用是否已经完成，还需要额外的持久化证据。

[266 文件刚读过为什么还会改错](266-patchguard.md) ← [全书目录](README.md) → [268 换个模型为何强度也应该变](268-savedefault.md)
