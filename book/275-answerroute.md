# 275 谁来总结上一个模型的回答

账户模型刚回答完一轮。你把下一次调用切到 API 模型，却没再提问，先执行了 `/compact`。两个模型恰好都叫 `shop`。用新选择的凭据去总结旧历史会发生什么？如果新目标拒绝了请求，还能从哪里找到一个确实处理过这段历史的模型？

在 `go` 目录运行

```sh
go run ./cmd/learn 275
go test -v ./_work -run '^Test275'
```

在 `_work/275_answerroute.go` 补全 `SummaryProvider`。先读[用例](../go/learn/275_answerroute_test.go)，再对照[参考实现](../go/learn/275_answerroute.go)。

## 先把来源证据按强弱排列

从左到右寻找第一份完整的路由，提供方和模型必须来自同一条记录。

| 最近回答 | 最近请求头 | 后备路由 | 摘要使用 |
| --- | --- | --- | --- |
| account/shop | api/shop | api/tea | account/shop |
| 无 | api/shop | api/tea | api/shop |
| 缺少提供方 | api/shop | api/tea | api/shop |
| 无 | 无 | api/tea | api/tea |

第一行很容易被忽略。最近一次请求可能因窗口不足而失败，最后成功回答的模型仍然是账户模型。第二行是另一个陷阱。会话从未产生助手回答，最近请求头仍然比刚点选、还没发过请求的新模型更有依据。

## 进阶实作　为历史摘要恢复上一条完整路由

```sh
go run ./cmd/learn -deep 275
go test -overlay=./_deep275/overlay.json -v ./cmd/dsh -run '^TestDeep275'
```

在 `_deep275/sdk_compact.go` 重建 [`summaryRoute`](../go/cmd/dsh/sdk_compact.go)，用[进阶测试](../go/cmd/dsh/deep275_test.go)检查。

## 让两个回环服务分别计数

读 [真实 Go 摘要路径](../go/cmd/dsh/sdk_compact.go) 的 `summaryRoute` 与 [TS 的 compactHistory](../ts/sdk.ts)。新提供方和旧提供方各自拥有自己的目录、凭据和图片策略。重启后即使普通请求已经绑定新提供方，压缩还可能需要按旧路由再次准备连接。

```sh
npm run build
node --test --test-name-pattern='SDK model host .* (summarizes the|falls back)' tests/contract.mjs
```

从仓库根目录运行。[测试](../tests/sdk-default-model.mjs) 先让账户服务收到普通请求，再选 API 模型并立刻压缩。账户服务应接到第二次请求，摘要上限为 65536。此时 API 服务请求数仍是零。之后问一句普通问题，才轮到 API 服务。再在压缩前重启，结果也应相同。

另一个实验让两次请求都返回错误，确认没有助手消息。换模型后做摘要，第三次请求仍沿用最近的请求头。盯住具体发送目标，比看一句“压缩成功”更能定位错误。

## 原版 DSH 怎样区分历史和未来

[`answeredRouteProjectionDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/answered-route.ts#L17-L27) 只跟踪助手消息。[`conversationTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L98-L103) 在没有显式摘要覆盖时先找回答，再找请求头，最后读代理选项。[`switchedHeader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/compaction/compaction-basic/src/index.ts#L64-L73) 做的是另一个判断，切换前要用新窗口和新上限检查历史能不能放下。

课程在没有回答与请求头时使用会话当前绑定的后备路由。原版还允许部署单独指定摘要模型。把本节与第 273 章串起来看，用户选中的下一次请求、已经发送的当前步骤、承担旧历史摘要的模型可以分别来自三处。

[274 重启后新旧会话为什么用不同模型](274-choicereplay.md) ← [全书目录](README.md) → [276 哪些字段允许在线修改](276-livefields.md)
