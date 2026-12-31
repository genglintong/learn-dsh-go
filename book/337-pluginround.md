# 337 重启前后模型看到的插件一样吗

现在把库存助手跑起来。用户在一句话里先提到库存插件，再用别名提它一次。模型应该只得到一份核实过的摘要。随后管理员关闭库存，旧进程和新进程可能看见不同的开关。先用下面的实验亲眼看见这个时间差。

```sh
cd go
go test -count=1 -v ./cmd/dsh -run '^TestDeep337PluginCounter$'
```

测试在临时目录里准备 `fruit` 的包清单和 `stock` 的声明，启动真实 Go 子进程和本机脚本模型。先看四行中文输出。第三步写入已经成功，实例仍然开启，第四步启动新进程才真正关闭。下面的练习命令也在 `go` 目录执行。

在 `go` 目录运行

```sh
go run ./cmd/learn 337
go test -v ./_work -run '^Test337'
```

在 `_work/337_pluginround.go` 补全 `FreshReferences`。先读[用例](../go/learn/337_pluginround_test.go)，再对照[参考实现](../go/learn/337_pluginround.go)。

## 历史里的资料为什么不能触发自己

把输入分成以前的用户发言、带来源的资料、本步新用户发言。前两类保留在历史里，但不参与本步查找。最后一类按包名保留首次提及。把这次新增的资料再次交给同一个筛选函数，应当得到空列表，否则恢复时每轮会多一份旧资料。

## 进阶实作　让一轮用户请求带上有界的插件资料

```sh
go run ./cmd/learn -deep 337
go test -overlay=./_deep337/overlay.json -v ./cmd/dsh -run '^TestDeep337'
```

在 `_deep337/sdk_plugins.go` 重建 [`recall`](../go/cmd/dsh/sdk_plugins.go)，用[进阶测试](../go/cmd/dsh/deep337_test.go)检查。

## 通过一次调用追查四处证据

1. [进程实验](../go/cmd/dsh/deep337_test.go)先查询实际实例。拿到的写入地址属于 `stock`，它所在的包叫 `fruit`。
2. 同一条用户消息提及两次 `dsh-plugin:fruit`。脚本模型检查补充块出现一次，有声明编号，没有私有参数和本机目录。
3. 调用上章的开关接口，检查 `changed` 为真、`application` 为 `restart-required`，再向同一进程查一次实例。
4. 用同一配置启动另一个进程，核对实例已关闭。要另看历史恢复和摘要来源，运行[双端宿主用例](../tests/sdk-plugin-host.mjs)。

原版 DSH 在 [`installPluginReference`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L229-L238) 等待前置决策通过，才把新消息交给 [`expandPluginReferenceMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L193-L206)。[`createUserMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/plugin-reference.ts#L211-L220) 把资料作为带来源的新消息放在末尾。[课程 TS](../ts/sdk-plugins.ts)与 Go 都只读允许列出的字段。这个实验覆盖了宿主、文件、请求和模型输入，没有运行任意第三方插件代码。

[336 没传开关和明确关闭有何区别](336-pluginrequest.md) ← [全书目录](README.md) → [338 为什么取最后一个查询结果](338-lookupanswer.md)
