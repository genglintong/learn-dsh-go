# 394 目录替换失败后谁能恢复旧版本

`--from-default-profile` 会用内置模板**替换整个目标目录**。店里原来定价 7 元，准备发布的版本是 12 元。发布途中磁盘拒绝第二次改名，旧目录已经被挪走。直接把旧目录改回去总是对的吗？

本章只用测试创建的临时文件和注入的错误。请勿拿自己的配置目录做替换实验。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 394
go test -v ./_work -run '^Test394'
```

打开 `_work/394_swapback.go`，补全 `FinishSwap`。先读[测试输入和预期](../go/learn/394_swapback_test.go)，再核对[参考实现](../go/learn/394_swapback.go)。

## 沿着时间线看谁拥有目标

| 时刻 | shop | staging/previous | staging/new/shop |
| --- | --- | --- | --- |
| 准备好新目录 | 7 | 无 | 12 |
| 第一次改名成功 | 空缺 | 7 | 12 |
| 第二次改名失败 | 需要再查 | 7 | 12 |
| 另一个进程已发布 | 9 | 7 | 12 |

1. `publish` 是第二次改名的结果。若它是 `nil`，不探测、不回滚。若最初没有旧目录，也没有东西可恢复。
2. 在失败之后才调用 `occupied()`。把这个探测写成函数，测试就能模拟在两次改名之间出现的 9 元版本。此时恢复 7 元会覆盖另一个写入者。
3. 目标依然空缺才调用 `restore()`。用 `errors.Join` 合并错误，调用者可以用 `errors.Is` 分别问发布和恢复哪一步出了问题。

## 用反例检查实现

最容易漏掉的是 `return restore()`。旧目录成功恢复时它会返回 `nil`，脚本会误认 12 元已经生效。修复后，即使 7 元重新可读，也必须报告发布失败。让恢复动作再返回一个错误，两次原因都应该能查到。

## 原版 DSH 怎样处理这一步

- [`staging`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/profile-boot.ts#L130-L143)　看 staging 和目标目录的共同父目录，推演创建新模板在中途失败时为什么线上目录仍然完整。
- [`existsSync`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/profile-boot.ts#L144-L152)　观察第二次改名失败后的存在性检查，区分目标空缺和另一个进程刚刚发布成功两种情形。
- [`AggregateError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/profile-boot.ts#L153-L165)　恢复失败时原版把两次异常装在一起。再看课程为何保留备份，并且只把安全原因交给命令行。

Go 的 `commitReplacement` 把改名函数作为参数，进阶测试会让真实目录的第二次改名按计划失败。TS 在 `commitReplacement` 里检查同样的目标状态。原版遇到并发胜者会清掉旧备份，课程在发布失败且旧备份仍在时保留暂存目录。目录移动分两步，读者可能短暂看到空缺，不能把它说成一次不可分割的交换。

## 进阶实作　目录替换失败后谁能恢复旧版本

```sh
go run ./cmd/learn -deep 394
go test -overlay=./_deep394/overlay.json -v ./internal/launcher -run '^TestDeep394'
```

编辑 `_deep394/profile.go` 中的 `commitReplacement`。用[进阶断言](../go/internal/launcher/deep394_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/profile.go)和 [TypeScript 的 `commitReplacement`](../ts/launcher-profile.ts)分别追踪同一个输入。

先读 `restore` 子测试，看旧价从哪里读回来。再读 `winner` 和 `keep-backup`，分别检查新写入者的 9 元与暂存区的 7 元。把第二次改名替换为普通成功路径，核对 12 元确实进入正式位置。

[393 迁移旧模板时保留用户的装配顺序](393-bundleorder.md) ← [全书目录](README.md) → [395 可选补丁缺席和读取失败有何区别](395-layerread.md)
