# 354 写入成功后模型该怎样向用户解释

模型关掉库存插件，用户问“那我现在还能用它吗？”如果回答只依赖 `changed=true`，这句话很可能会说错。磁盘已经写了新配置，当前进程也许仍持有旧的实例。

在 `go` 目录运行

```sh
go run ./cmd/learn 354
go test -v ./_work -run '^Test354'
```

在 `_work/354_nextaction.go` 补全 `ManagerAdvice`。先读[用例](../go/learn/354_nextaction_test.go)，再对照[参考实现](../go/learn/354_nextaction.go)。

## 先把一句回答拆成两个事实

把本轮是否改动文件记在左边，把进程是否应用放在右边。先让函数只看右边，给下面四份回执各写一句话。最后再把左边的事实补回对用户的说明中。

| 应用状态 | 眼下可以说什么 |
| --- | --- |
| applied | 本次选择已经生效 |
| restart-required | 还需要重启，不能据此推断新状态已可见 |
| overridden | 有优先级更高的配置覆盖了选择 |
| cancelled | 安装取消，检查恢复结果 |

原版 DSH 在 [`application`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L57-L64) 分支直接返回已生效的回执。需要重启时再看 [`restartReason`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L65-L68)。例如 `no-hmr` 说明这份配置只在启动时应用。这里的“重启”指宿主进程，给同一个进程再发一条提问仍可能看见旧实例。

## 进阶实作　从管理回执生成可执行的建议

```sh
go run ./cmd/learn -deep 354
go test -overlay=./_deep354/overlay.json -v ./internal/plugin -run '^TestDeep354'
```

在 `_deep354/tool_result.go` 重建 [`WithNextStep`](../go/internal/plugin/tool_result.go)，用[进阶测试](../go/internal/plugin/deep354_test.go)检查。

## 两种错误同时出现时听谁的

再看一个失败例子。回执有管理错误 `unknown-plugin`，同时夹着一次包安装命令的失败种类 `disk-full`。让你的实现先按安装错误分派，进阶测试就会要求你重新核对。现在要找的是正确的条目，应该先查插件清单。只有一般的 `operation-error` 留下的信息不够时，才继续取更具体的进程诊断。

沿 [`FAILURE_STEPS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L69-L74) 读条件，与 [TS 的 withNextStep](../ts/plugin-tool-result.ts) 对照。基础练习返回简短中文提示，运行时保留原版英文建议以便模型理解。提示中可能提及其他安装来源。本仓库的离线工具仍会拒绝越过宿主允许范围的请求。最后检查回执自身，添加建议不能把 `failed` 擅自改成 `applied`。

[353 请求没写全和查不到插件有什么区别](353-twoerrors.md) ← [全书目录](README.md) → [355 让模型查库存插件再停用它](355-storedesk.md)
