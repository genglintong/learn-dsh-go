# 333 操作失败了配置文件会不会变

用户点了停用，服务却报“重载失败”。如果前端据此把开关拨回原位，他下次启动后会看到什么？故障可能发生在写入之前，也可能发生在新文件已经替换之后。只返回一个成功标志，无法区分这两个现场。

在 `go` 目录运行

```sh
go run ./cmd/learn 333
go test -v ./_work -run '^Test333'
```

在 `_work/333_applychange.go` 补全 `ApplyReceipt`。先读[用例](../go/learn/333_applychange_test.go)，再对照[参考实现](../go/learn/333_applychange.go)。

## 先把回执写成两列

| 写入前 | 完成后 | 应用情况 | 回执 |
| --- | --- | --- | --- |
| 开 | 开 | 写之前出错 | 未改，失败 |
| 开 | 关 | 写后重载失败 | 已改，失败 |
| 开 | 关 | 没有热更新 | 已改，需要重启 |

练习把所有操作缩成前后两段内容和两个布尔值。先计算变化，再分类应用状态。试着把失败分支写成固定返回 `false`，第二行就会第一个揭露问题。

## 进阶实作　独立计算文件变化与应用状态

```sh
go run ./cmd/learn -deep 333
go test -overlay=./_deep333/overlay.json -v ./internal/plugin -run '^TestDeep333'
```

在 `_deep333/manager.go` 重建 [`transaction`](../go/internal/plugin/manager.go)，用[进阶测试](../go/internal/plugin/deep333_test.go)检查。

## 把故障放在真正写文件以后

进阶题给变更函数注入同一个错误。第一次在写前返回，第二次先写临时补丁再返回，第三次沿用第二次的磁盘结果。三次的 `Application` 一样，`Changed` 应依次是假、真、假。检查 `Stage` 也能知道故障来自重载。

原版 DSH 的 [`change`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1407-L1420) 在开始时准备操作事实，[`withFileLock`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1423-L1434) 覆盖了前后状态读取与中间操作。捕获异常后再设置 [`application`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1435-L1447)，最后比较 [`diskState`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1495-L1503)。这里的快照覆盖包清单、用户补丁、构建策略和版本例外，不能代表任意磁盘文件。Go 分别比较各份内容，[TS 的 Manager](../ts/plugin-profile.ts)独立保存快照。遇到已改且失败时，先重新读盘和检查活动实例，不能假定写入已自动撤销。

[332 一个坏包为什么还能被停用](332-selectbundle.md) ← [全书目录](README.md) → [334 已经停用为什么还提示先停止宿主](334-stopprofile.md)
