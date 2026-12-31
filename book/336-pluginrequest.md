# 336 没传开关和明确关闭有何区别

一个客户端发送 `{"entryId":"include:stock","enabled":false}`，另一个只发送 `{"entryId":"include:stock"}`。如果你把两条请求都反序列化到带 `bool` 字段的空结构体里，得到的值会是什么？Go 的零值是 `false`，缺字段就这样变成了一次误停用。

在 `go` 目录运行

```sh
go run ./cmd/learn 336
go test -v ./_work -run '^Test336'
```

在 `_work/336_pluginrequest.go` 补全 `AllowPluginCall`。先读[用例](../go/learn/336_pluginrequest_test.go)，再对照[参考实现](../go/learn/336_pluginrequest.go)。

## 让零值有自己的位置

把字段改成 `*bool`。没有字段时指针为空，明确发送假值时指针非空且指向假。先检查宿主是否配置了服务，再检查字段，最后取值。这样关掉整个入口时，调用者也不能借参数错误猜出管理器的内部状态。

## 进阶实作　从课程控制器调用管理服务

```sh
go run ./cmd/learn -deep 336
go test -overlay=./_deep336/overlay.json -v ./cmd/dsh -run '^TestDeep336'
```

在 `_deep336/sdk_plugins.go` 重建 [`pluginAction`](../go/cmd/dsh/sdk_plugins.go)，用[进阶测试](../go/cmd/dsh/deep336_test.go)检查。

## 从课程入口跨到原版服务

进阶题在临时配置上调用 `pluginAction`。先证实默认没有这个入口，再打开课程控制器，省略开关应得到 `gateway/bad-request`。最后明确传假，进入管理器后才发现实例不存在，返回 `unknown-plugin`，同时清除未核实的目标。

对照 [课程 TS 的 SDK 接入](../ts/sdk-plugins.ts)。这组 `pluginManager/…` 方法是为实验新增的显式入口，要求 `lesson-controller`、指定的配置目录和插件开关。原版 DSH 通过宿主远程服务提供 [`setPluginEnabled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L975-L981)。两边可以比较的是服务收到合法目标后怎么找行、写入和复查，传输入口有区别。

原版的 [`reload`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1395-L1405) 在没有热更新时也会尝试合成配置。重读实际状态后，若有热更新服务却被另一层设置覆盖，可能得到 [`overridden`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L981-L985)。Go 实现把参数错误与已进入业务后的失败回执分开，下一章用独立进程验证这一层。

[335 操作失败时日志能写原始输入吗](335-operationname.md) ← [全书目录](README.md) → [337 重启前后模型看到的插件一样吗](337-pluginround.md)
