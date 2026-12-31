# 356 停用库存后下一次调用还能找到它吗

上章你让模型停用库存，文件已经改好，却要再开一个进程才看到变化。现在有两个仍在聊天的收银员。你在前台停用一项工具，侧台的下一次模型请求还应携带它吗？从这次请求开始，我们给宿主接入运行时热更新，英文常写作 HMR。这里先做最小的一步，改变配置时让进程里的插件跟着切换。

在 `go` 目录运行

```sh
go run ./cmd/learn 356
go test -v ./_work -run '^Test356'
```

在 `_work/356_stocklive.go` 补全 `LiveTransition`。先读[用例](../go/learn/356_stocklive_test.go)，再对照[参考实现](../go/learn/356_stocklive.go)。

## 在纸上列出两份状态

把正在运行的实现写在左边，下一轮需要的实现写在右边。一个名字只代表这一条实例的某个版本。试着在阅读器里依次选停用、重复刷新、更换实现、重新启用。

| 运行中 | 目标 | 应做的事 |
| --- | --- | --- |
| v1 | 禁用 | 只停 v1 |
| v1 | v1 | 保留原来的实例 |
| v1 | v2 | 停 v1，再开 v2 |
| 空 | v1 | 启动 v1 |

先把禁用换成空目标，再比较。顺序倒过来，磁盘上两次都是 v1 时你会提前返回，停用操作等于白做。还有一个常见错误是每次都重启插件。给启动函数加个计数器，重复一次相同刷新就能发现它多开了一次。

## 从配置找到在运行的实例

沿原版 DSH 的 [`reload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1395-L1405) 读下去。缺少热更新服务时只能验证补丁可组合。存在该服务时，[`reconcileProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L937-L954) 收集活跃行并检查文件。进入应用启动层后，[`introduced`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L412-L428) 判定本轮究竟新增了哪些失败。这里说的 fiber 是由 Cordis 管理、有启动和清理过程的一次插件实例。

## 进阶实作　按顺序切换库存实例

```sh
go run ./cmd/learn -deep 356
go test -overlay=./_deep356/overlay.json -v ./internal/plugin -run '^TestDeep356'
```

在 `_deep356/hot.go` 重建 [`apply`](../go/internal/plugin/hot.go)，用[进阶测试](../go/internal/plugin/deep356_test.go)检查。

先看测试中的 `liveDemo`。库存实现注册了一个返回停止函数的启动函数。把每次启动保存的旧行按 ID 放进表里。逆序退掉不再需要的行，按新配置顺序补齐空位。停用期间把文件换成 v2，再启用，应只看见 `start1, stop1, start2`。额外刷新没有增加记录。失败的行要在清单中显示未运行。

再读 [TS 实例表](../ts/plugin-hot.ts)和 [Go 模型入口](../go/cmd/dsh/sdk_plugin_tool.go)。从仓库根目录在构建后运行

```sh
node --test --test-name-pattern='SDK live session' tests/contract.mjs
```

这里切换的是插件管理工具本身。两个已经打开的会话都在下一次请求重算工具清单。还要核对返回的请求有没有执行成功，避免只在展示层删名字。这是两端的会话实验。原版组件的启停另由 `SDK live plugins` 验证，课堂通过显式注册的工厂演示插件生命周期。

[355 让模型查库存插件再停用它](355-storedesk.md) ← [全书目录](README.md) → [357 时间戳没变为什么还要换插件](357-filemark.md)
