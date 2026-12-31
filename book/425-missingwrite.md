# 425 模型硬要写，谁保证文件没被改

最终验收只差一步。第一条模型请求里没有 `write`。现在让回环模型故意发出一次名为 `write` 的调用，目标是临时项目里的 `receipt.txt`。如果运行时仍按全局名称查到函数，它就可能真的写入。

这一次先预测四个结果。声明集合有没有 `write`，执行回执是什么，下一次请求把什么交还给模型，磁盘上有没有收据？

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 425
go test -v ./_work -run '^Test425'
```

打开 `_work/425_missingwrite.go`，补全 `CallOffered`。先读[测试输入和预期](../go/learn/425_missingwrite_test.go)，再核对[参考实现](../go/learn/425_missingwrite.go)。

## 一次请求里的两个检查时刻

`offered` 是送给模型的本步定义，`current` 是准备执行时仍然可用的定义。小练习把每份定义包在 `*BoundAction` 里，比较指针就能区分两个同名对象。原版还会在调度过程中复查定义。

| 本步给过它吗 | 现在还有吗 | 对象相同吗 | 回调次数 |
| --- | --- | --- | --- |
| 没有 | 有 | 不适用 | 0 |
| 有 | 没有 | 不适用 | 0 |
| 有 | 有 | 不同 | 0 |
| 有 | 有 | 相同 | 1 |

1. 用调用名从 `offered` 取出本步承认的定义。不存在就返回 `UNKNOWN_TOOL`，新装上的工具不会因此自动获得为旧请求服务的资格。
2. 再查 `current`。名字相同也可能已经卸载后重装。检查定义身份以及回调是否存在。
3. 只有检查完成才执行回调。用一个计数器观察是否发生副作用。只断言返回的字符串还不够，先执行再伪装成失败也能返回相同字符串。
4. 运行真实命令行实验。把“配置没有启用插件”和“显式恢复写入”中的回执、第二次请求和收据并排对照。

```sh
go test -count=1 -v ./cmd/dsh -run '^TestShopBundleToDisk$'
```

这里没有模型账户依赖。测试进程在临时目录里调用真实 CLI，回环 HTTP 服务按固定步骤发出工具请求，并逐项验证返回值。

## 用反例检查实现

把 `current[name] != admitted` 换成只检查 `current[name] == nil`。让两份 `BoundAction` 持有同一个回调函数，但分别占用两个对象。测试应当在“同名替换”这一项失败。

再回到禁用写入的贯通实验。正确结果是文件工具集合为空、回执为 `error`、第二次请求包含未知工具错误、磁盘未写入。最后一次模型回答结束了整个任务，因此进程仍可能正常退出。工具执行失败与回合最终结束需要分别看。

## 原版 DSH 怎样处理这一步

- [`toolStep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L506-L514)　原版在根注册表查到定义之后还要检查本步声明。仅凭模型发来的工具名能否获得调用资格？
- [`capturedDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L125-L133)　原版在执行前重新解析定义，并比较对象身份。试试撤下一个工具之后再放回同名的另一份实现。
- [`ToolNotFoundError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/contracts.ts#L306-L323)　跟进 UNKNOWN_TOOL 的构造。把正常回调被调用一次和失败回调一次也没被调用分开验收。

原版 `execute` 先检查根注册表与本步声明。`capturedDefinition` 再次解析并比较定义对象。`ToolNotFoundError` 负责生成未知工具错误。原版还区分完全未注册和只能通过其他入口调用的工具，参与的策略与错误提示可能不同。

小练习展示定义替换的时序。进阶版的 Go `Restrict` 和 TS `restrict` 针对课程的注册表快照，同时缩小模型目录和分发表。实际三端测试已经检查禁用后直接点名写入的结果。下一组把目录变更带到[两个正在工作的会话](../docs/labs/live-tools.md)中，依次挪到模型答复前、审批中、工具开始执行后。

## 进阶实作　模型硬要写，谁保证文件没被改

```sh
go run ./cmd/learn -deep 425
go test -overlay=./_deep425/overlay.json -v ./harness -run '^TestDeep425'
```

编辑 `_deep425/tools.go` 中的 `Restrict`。检查[进阶断言](../go/harness/deep425_test.go)，再对照 [Go 运行时](../go/harness/tools.go)和 [TypeScript 的 `restrict`](../ts/tools.ts)。

在 `Restrict` 内部想办法保留原表。先用收窄后的表调用 `write`，回调次数应为零。再用原表调用一次，次数应变成一。最后回到[三端实验](../docs/labs/tool-activation.md)，沿一次完整安装、运行、卸载和再运行核对结果。

[424 空配置会让写工具重新出现吗](424-mountedfiles.md) ← [全书目录](README.md) → [426 同名标签工具为什么不能接手旧请求](426-listingid.md)
