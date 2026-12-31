# 139 为什么斜杠文字也能发给模型

## 先数请求，再读分支

在 `go` 目录执行这个本地实验。它会启动一个 Go 子进程和只在本机接收固定数据的回环模型，无须模型账号。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestCommandBoundary$'
```

[驱动代码](../go/cmd/dsh/sdk_commands_test.go) 把相同的 `/feedback price` 送到两个入口。第一次出现三条本地事件，模型调用数为 0。第二次反馈事件没有增加，模型调用数变为 1。要提交真实反馈时，应使用专门的反馈接口。把私密正文拼到 SDK 的斜杠提示里会把正文送往模型。

在 `go` 目录运行

```sh
go run ./cmd/learn 139
go test -v ./_work -run '^Test139'
```

在 `_work/139_queryroute.go` 补全 `CommandRoute`。先读[用例](../go/learn/139_queryroute_test.go)，再对照[参考实现](../go/learn/139_queryroute.go)。

## 写出决策表

前一章已经得到有效身份。本章只处理参数形状。假设已装配对应命令，在 SDK 的 `session/query` 上依次试下表。若入口改成 `session/prompt`，所有行都按提示提交。

| 输入 | SDK 查询去向 | 直接调用原生命令 |
| --- | --- | --- |
| `/compact` | 命令 | 请求压缩 |
| `/compact now` | 模型 | 返回用法错误 |
| `/permission` | 模型 | 查看当前预设 |
| `/permission fixture-read` | 命令 | 选择预设 |
| `/计划 off` | 命令 | 原始解析器不接受中文名称 |
| `/feedback price` | 模型 | 写反馈 |
| `/export` | 模型 | 请求网页下载 |

先把 `hasArgs` 取反一次。一个无参数的权限查询就可能误入修改分支。修复时先判断身份，压缩要求没有参数，权限要求存在参数，目标和计划接受两种形状。只在最后一条允许路径上返回 `command`。

## 原版 DSH 先做哪一次转换

沿 [`query`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L391-L407) 找到当前命令目录。[`queryCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-input.ts#L14-L27) 先裁剪两端空白，再识别别名。`/目标　　42` 的首个全角空格会转成普通空格，第二个仍留在参数中。接下来 [`queryCommandImages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/query-content.ts#L62-L74) 只接受选中的那块正文和编码图片。若这里失败，不能转成普通提示重试。直接命令路径的 [`executeCompact`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/command-compact/src/index.ts#L60-L74) 自己检查参数，因此同一条错误输入会有不同结果。

## 进阶实作　给 SDK 加参数形状检查

```sh
go run ./cmd/learn -deep 139
go test -overlay=./_deep139/overlay.json -v ./internal/commands -run '^TestDeep139'
```

在 `_deep139/registry.go` 重建 [`Query`](../go/internal/commands/registry.go)，用[进阶测试](../go/internal/commands/deep139_test.go)检查。

并排打开 [Go 的运行入口](../go/cmd/dsh/sdk_session.go) 和 [TS 的查询识别](../ts/commands.ts)。入门练习把已知参数交给 `TrimSpace`，正式 Go 路径对齐 JavaScript 的空白集合。试 `U+FEFF` 与 `U+0085`，观察为何直接换成 Go 的通用空白函数会错。两端在收到消息后只选择一个处理器。

[138 同名命令为什么会失去中文别名](138-cmdscope.md) ← [全书目录](README.md) → [140 两条命令交错时谁先拿到结果](140-cmdpair.md)
