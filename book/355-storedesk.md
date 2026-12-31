# 355 让模型查库存插件再停用它

这次让模型自己查找库存插件、用刚查到的标识请求停用，再让新进程确认。你只给它任务，不在模型输入中预填条目标识。之前已经知道本次操作可能要重启，现在把这条提示变成一次真正的交接。

在 `go` 目录运行

```sh
go run ./cmd/learn 355
go test -v ./_work -run '^Test355'
```

在 `_work/355_storedesk.go` 补全 `PluginCounter`。先读[用例](../go/learn/355_storedesk_test.go)，再对照[参考实现](../go/learn/355_storedesk.go)。

## 先推演三列状态

`selected` 是包是否被选择，`enabled` 是行的开关，`live` 记录当前进程实际在用的结果。起点三列都为真。按下面的顺序改，每一步只动它能负责的那一列。

| 动作 | 包被选择 | 条目允许 | 实例启用 |
| --- | --- | --- | --- |
| 停用库存行 | 是 | 否 | 是 |
| 再选一次整包 | 是 | 否 | 是 |
| 无热重载的宿主重新启动 | 是 | 否 | 否 |

这是只有一条声明的推演。原版 DSH 的 [`setPluginEnabled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L975-L985) 根据条目标识找到补丁位置并重载。[`setBundleEnabled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L993-L998) 调整的是包选择。继续进 [`previous`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1316-L1336)，看看包已被选中时为什么不必改清单。原版还会看宿主是否提供热更新以及更高的配置层有没有覆盖。表里只演示启动时读配置的路径。

## 进阶实作　把审批和模型回执接回真实的 Go 会话

```sh
go run ./cmd/learn -deep 355
go test -overlay=./_deep355/overlay.json -v ./cmd/dsh -run '^TestDeep355'
```

在 `_deep355/sdk_plugin_tool.go` 重建 [`pluginTool`](../go/cmd/dsh/sdk_plugin_tool.go)，用[进阶测试](../go/cmd/dsh/deep355_test.go)检查。

## 让两个进程各说一次它看到了什么

只想先观察完整参考实现，可以在 `go` 目录直接运行

```sh
go test -count=1 -v ./cmd/dsh -run '^TestDeep355ToolDesk$'
```

第一步由[回环脚本模型](../go/cmd/dsh/deep355_test.go) 发起 `list_plugins`。找到库存行后取它的 `entryId`，再拼装 `set_plugin`。第二步从模型收到的工具结果里确认 `changed` 和 `restart-required` 同时存在。第三步关掉这个子进程，让新进程从同一份配置启动。先调用 `session/resume` 接手旧会话，再请求新的清单。省掉恢复步骤，新进程会拒绝直接占用原会话编号。

对照 [TS 工具入口](../ts/sdk-plugin-tool.ts) 和[双向交接实验](../tests/sdk-plugin-tool.mjs)，查找 `shares writes`。它还会重复选择整包，确认重启后包仍在，行已关闭。另一次实验对照 [`installBundle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L148-L157)，由 Go 安装后交给 TS 移除，再逆向走一次。课程宿主需要显式开关，仅允许预置的本地归档，具体运行条件见[实现账本](../docs/IMPLEMENTATION.md)。

[354 写入成功后模型该怎样向用户解释](354-nextaction.md) ← [全书目录](README.md) → [356 停用库存后下一次调用还能找到它吗](356-stocklive.md)
