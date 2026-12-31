# 371 回退时旧库存也起不来了

购物车启动失败，库存已经换成新版。现在除了要恢复旧版，还要面对更糟的情况，旧库存重启时也失败了。你需要让其余能恢复的服务继续工作，还要让下一次查询看见真实状态。

在 `go` 目录运行

```sh
go run ./cmd/learn 371
go test -v ./_work -run '^Test371'
```

在 `_work/371_recoverbatch.go` 补全 `RestoreBatch`。先读[用例](../go/learn/371_recoverbatch_test.go)，再对照[参考实现](../go/learn/371_recoverbatch.go)。

## 按旧实例而非当前磁盘恢复

先保留旧的启动函数和那一刻的配置。现在再开文件，读到的仍然可能是坏掉的代码。下面从第二项启动失败的现场继续。

1. 库存新版已经运行，先调用它自己的停止函数，再用原先捕获的版本启动旧库存。
2. 购物车新版没有启动成功，直接尝试重建旧购物车。若工厂在报错前已经分配资源，还要释放返回的清理函数。
3. 如果第一项恢复失败，清单标记它未运行，继续第二项。不能因恢复流程结束就对调用者报告更新成功。

原版 DSH 在回滚缓存后检查 [`activated`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L729-L740)，清除实际激活的替代实现。再调用 [`reload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L741-L747) 恢复旧对象，恢复错误会留下警告，最初的失败仍然向上传递。只有正常完成才去 [`updateEntries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L749-L755) 并发出更新事件。

## 进阶实作　继续恢复尚可运行的其他条目

```sh
go run ./cmd/learn -deep 371
go test -overlay=./_deep371/overlay.json -v ./internal/plugin -run '^TestDeep371'
```

在 `_deep371/source_reload.go` 重建 [`restoreSources`](../go/internal/plugin/source_reload.go)，用[进阶测试](../go/internal/plugin/deep371_test.go)检查。

## 故意让恢复也失败一次

进阶测试修改第一项保存下来的启动函数，使其在恢复时失败。第二项的候选启动也会失败。检查记录里的最后两个动作，应先停止新版库存，再启动旧购物车。库存不可用，购物车仍可用，运行顺序表里只能剩一个名字。

修好磁盘上的文件，手动刷新配置。上一轮未恢复的库存还要有机会重新启动。对照 [TS 恢复循环](../ts/plugin-hot.ts)里的 `markFailed`。Go 在恢复时使用 `context.WithoutCancel`，避免发起更新的请求刚好被取消，连清理旧状态的机会也一起消失。

## 用一条命令把两种故障摆在一起

```sh
go test -count=1 -v ./internal/plugin -run '^Test(LiveBroken|SourceImport|SourceActivation|SourceBatch|SourceRetry|Deep371RestoreFailure)$'
```

配置协调的 `LiveBroken` 会尝试应用新配置，失败行可见并能重试。单独源码替换的 `SourceImport` 导入失败时还没停过旧实例，`SourceActivation` 则已经需要恢复。原版组件、Go、TS 的双插件恢复顺序由[同一对照实验](../tests/plugin-source-peer.mjs)检查。故意再让旧实现失效是本章 Go 增加的故障测试。外部服务已收到的请求不会随着进程内的实例恢复而撤销。

[370 第二个插件启动失败该恢复几个](370-swapattempt.md) ← [全书目录](README.md) → [372 一条命令如何找到单次任务入口](372-oneshot.md)
