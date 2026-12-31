# 346 最后一次可以取消的时刻在哪

用户在安装进度条快走完时点取消。正好另一个协程完成最后一次检查，准备把新包写入启用列表。一个协程回答“已经取消”，另一个继续启用，谁说的算？

在 `go` 目录运行

```sh
go run ./cmd/learn 346
go test -v ./_work -run '^Test346'
```

在 `_work/346_commitpoint.go` 补全 `StartApplying`。先读[用例](../go/learn/346_commitpoint_test.go)，再对照[参考实现](../go/learn/346_commitpoint.go)。

## 画出最短的错误顺序

| 时点 | 安装协程 | 取消协程 |
| --- | --- | --- |
| 一 | 读到尚未取消 | |
| 二 | | 看见仍在安装，接受取消 |
| 三 | 把阶段改为应用 | |

小练习只能回答给定快照下是否允许应用。要防止上面的交错，还得让“检查取消”和“标记进入应用”之间不能插入另一个请求。试着给这两个动作画同一个框，这个范围才需要互斥。

## 进阶实作　在控制锁里切换到应用阶段

```sh
go run ./cmd/learn -deep 346
go test -overlay=./_deep346/overlay.json -v ./internal/plugin -run '^TestDeep346'
```

在 `_deep346/package_control.go` 重建 [`commit`](../go/internal/plugin/package_control.go)，用[进阶测试](../go/internal/plugin/deep346_test.go)检查。

## 为什么还要另一把锁

配置写锁覆盖包管理命令，可能持续很久。让取消请求也排在这把锁后面，会变成等安装完才有机会取消。所以 Go 的 `packageState` 另有一把只保护运行表和阶段的短锁。进阶题里先取消的那一轮不能标记应用，未取消的一轮则要把 `applying` 设置为真。

原版 DSH 用 [`InstallControl`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1015-L1022) 保存中止器和阶段。在 [`compatibility`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1130-L1137) 以及补丁验收之后，通过更新 [`phase`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1142-L1154) 进入应用。JavaScript 在同步语句间不需要 Go 的互斥锁。对照 [TS 的 installBundle](../ts/plugin-package-operations.ts)，找到最后一次中止检查和标记阶段之间的位置。Go 需要靠锁维持相同的裁决顺序，锁内不能等待子进程或调用外部回调。

[345 恢复了清单为何插件仍然不能用](345-treefix.md) ← [全书目录](README.md) → [347 收到取消请求就能回答已取消吗](347-cancelreceipt.md)
