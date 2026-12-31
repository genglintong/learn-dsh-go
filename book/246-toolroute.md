# 246 同一段工具增删历史怎样发给不同模型

商店助手最初只能查状态，接着加入总价工具，又移除它，最后再次加入。会话日志没变。现在给三种能力不同的模型各发送一次，什么情况下应该重放这三次变动？

在 `go` 目录运行

```sh
go run ./cmd/learn 246
go test -v ./_work -run '^Test246'
```

在 `_work/246_toolroute.go` 补全 `ToolProjection`。先读[用例](../go/learn/246_toolroute_test.go)，再对照[参考实现](../go/learn/246_toolroute.go)。

## 从一张纸上的三个符号开始

用 `+` 代表启用，`-` 代表停用。假设总价工具一开始没有启用，状态工具始终存在。先拿 `++--+` 试算。重复启用和重复停用都没有改变可用集合，所以只有三次实际变化。

| 声明的能力 | 第一次加入 | 移除以后 | 再加入以后 |
| --- | --- | --- | --- |
| `in-history` | + | +- | +-+ |
| `addition-only` | + | 重建开头 | + |
| 仅开头声明 | 当前集合 | 当前集合 | 当前集合 |

完整历史需要在撤销时把工具从已启用集合删掉，否则最后一次加入会被误判为重复。只支持新增的路线遇到移除时，重新计算此刻应该放在请求开头的工具集合。两条路线都不能修改实际的会话记录。

## 进阶实作　让历史服从模型声明

```sh
go run ./cmd/learn -deep 246
go test -overlay=./_deep246/overlay.json -v ./harness -run '^TestDeep246'
```

在 `_deep246/tool_history.go` 重建 [`projectMessageTools`](../go/harness/tool_history.go)，用[进阶测试](../go/harness/deep246_test.go)检查。

对照 [TypeScript 的工具投影](../ts/tool-history.ts) 与 [Messages 序列化](../ts/messages.ts)。工具定义在最外层，后续的增删块只引用名称。进阶测试故意漏掉一段历史，此时应回到当前工具表。再读 [对照测试](../tests/sdk-account-provider.mjs) 的 `tool projection`。它固定模型名，连续切换四次工具配置，检查变动顺序、延迟声明和请求头。

这里实际修过一次重启故障。把 [routeContext](../ts/sdk.ts) 里删除可选字段的分支临时改为赋值 `undefined`。内存里多了一个属性，写成 JSON 时属性消失，恢复时相等检查就会误判成发生变化。下一次重启又会把重复的 `request/context` 识别为损坏。测试断言整个过程只能写一次上下文，复原后再跑。

## 原版 DSH 的两层处理

[`projectToolUpdates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts#L366-L393) 选择投影方式，[`rebaseAdditionOnlyHistory`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/content.ts#L324-L353) 在表达不了移除时重建基线。[`serialize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/serialize.ts#L58-L101) 把保留的变动转成系统角色消息。原版实验直接交给运行时已构造的历史，Go 和 TypeScript 则从 SDK 重启恢复这段历史。共同对照的证据是网络请求中的工具变动和系统指令位置。

[245 同一张图片换账号后还能复用吗](245-fileowner.md) ← [全书目录](README.md) → [247 额度不足为什么不能让用户重新登录](247-accountfailure.md)
