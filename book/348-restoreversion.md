# 348 升级失败后如何找回可用旧版

现在升级正在运行的库存工具。旧版已卸载，新版已经写进清单，却在重新装配时失败。若只报告最后一次“恢复旧版成功”，用户会以为升级完成。若只报告升级失败，用户又不知道旧版还能不能用。

在 `go` 目录运行

```sh
go run ./cmd/learn 348
go test -v ./_work -run '^Test348'
```

在 `_work/348_restoreversion.go` 补全 `UpgradeSequence`。先读[用例](../go/learn/348_restoreversion_test.go)，再对照[参考实现](../go/learn/348_restoreversion.go)。

## 从失败点倒推恢复动作

1. 校验升级资格和目标版本，失败就不要动旧依赖。
2. 支持热更新时先移除旧版，再尝试安装新版本。若只做到安装的一半就失败，按已保存的来源恢复旧版。
3. 新版装好了，故障发生在应用阶段，要先移除这份新版，才能重新安装旧版。
4. 没有热更新时走原位替换，依靠安装过程的文件恢复，不应记录从未发生的先卸载动作。

练习把三个布尔值换一遍，看看哪个动作会消失。这里假设第一步的检查和原版移除都已经通过。

## 进阶实作　保存升级与恢复各自的结果

```sh
go run ./cmd/learn -deep 348
go test -overlay=./_deep348/overlay.json -v ./internal/plugin -run '^TestDeep348'
```

在 `_deep348/package_update.go` 重建 [`UpdateBundle`](../go/internal/plugin/package_update.go)，用[进阶测试](../go/internal/plugin/deep348_test.go)检查。

## 为什么恢复不沿用旧请求编号

进阶题让宿主在看见新版条目时只失败一次。预期 `Result.Stage` 为 `enable`，`Result.Application` 为 `failed`。再检查 `Restore.Application` 为 `applied`，磁盘上 `extra` 的版本回到了 1.0.0，而且仍被选中。没有第二份结果就无法证明恢复过程真的执行过。

原版 DSH 的 [`updateBundle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L763-L783) 先验证新版比旧版新，[`removeBundle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L827-L836) 成功后才进入安装。失败时查阶段并生成独立的 [`restore`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L838-L845)。恢复操作不复用被用户取消的请求编号，免得清理动作也一起被取消。对照 [TS 的 updateBundle](../ts/plugin-package-operations.ts) 与 [Go 的 UpdateBundle](../go/internal/plugin/package_update.go)。本章用可控制的重载回调制造故障，真实宿主的模块生命周期需要单独检查。

[347 收到取消请求就能回答已取消吗](347-cancelreceipt.md) ← [全书目录](README.md) → [349 一次安装从断线到重新启动](349-packagecounter.md)
