# 274 重启后新旧会话为什么用不同模型

有两个会话，货架和购物篮。开始都用快模型，并且明确关闭思考。你只给货架切换了模型，程序随后退出。再打开时菜单默认变成小模型。现在恢复购物篮，应该继续用快模型还是跟着菜单走？

在 `go` 目录运行

```sh
go run ./cmd/learn 274
go test -v ./_work -run '^Test274'
```

在 `_work/274_choicereplay.go` 补全 `ReopenChoice`。先读[用例](../go/learn/274_choicereplay_test.go)，再对照[参考实现](../go/learn/274_choicereplay.go)。

## 三条时间线放在一起

| 时间 | 货架 | 购物篮 | 新建时的默认 |
| --- | --- | --- | --- |
| 各完成第一次请求 | 快模型，关闭 | 快模型，关闭 | 快模型，关闭 |
| 货架选小模型 | 等待使用小模型 | 快模型，关闭 | 保存完成后为小模型 |
| 重启 | 优先取自己的等待值或请求头 | 取自己的旧请求头 | 小模型 |

先只写 `return fallback`，购物篮会被覆盖。再试着总取最后一次请求头。若用户刚选择完就关掉应用，货架那次还没来得及使用的选择便丢了。把待用选择排在请求头之前，再把宿主默认放到末尾。注意只有恢复时才读前两项。

## 进阶实作　区分会话的历史选择与宿主默认

```sh
go run ./cmd/learn -deep 274
go test -overlay=./_deep274/overlay.json -v ./cmd/dsh -run '^TestDeep274'
```

在 `_deep274/sdk_model_host.go` 重建 [`followDefault`](../go/cmd/dsh/sdk_model_host.go)，用[进阶测试](../go/cmd/dsh/deep274_test.go)检查。

## 在两端之间交接同一份日志

检查 [Go 的恢复路径](../go/cmd/dsh/sdk_recover.go) 和 [请求头投影](../go/cmd/dsh/sdk_request_header.go)。遇到 `model/selection` 时写入待用值。只有请求头的身份和明确强度与它匹配，才可以清空这格。第 257 章的 `adapterDefaults` 至关重要，适配器自动代填的强度不能误当成用户指定。

在仓库根目录运行以下实验。一个进程写入两个会话并保存默认值，另一个进程先恢复购物篮再开启新会话。两种语言各当读者和写者。

```sh
npm run build
node --test --test-name-pattern='SDK model host .* keeps a session choice' tests/contract.mjs
```

## 原版 DSH 怎样延后读取默认值

[`agentOptions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/agent.ts#L469-L477) 用访问器读宿主最新默认。[`modelSelectionProjectionDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts#L72-L90) 按事件折叠出上次已用与尚待使用的选择。[`current`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts#L106-L120) 优先查看会话记录。对照 [TS 的 open](../ts/sdk.ts) 和 [请求头处理](../ts/sdk-request-header.ts)。

课程只在启用配置目录且初始化未明确指定路由时自动跟随。显式指定路由仍保留 SDK 已有的恢复规则。再把保存文件故意改成无效格式，观察 `records the choice` 用例。会话切换成功，默认值保存失败，重开时这两个结果都要能解释。

[273 请求正在路上还能切换模型吗](273-nextadapter.md) ← [全书目录](README.md) → [275 谁来总结上一个模型的回答](275-answerroute.md)
