# 91 第二页没来，第一页能交付吗

服务能回答一次请求了。现在让它一次只返回一种商品。只读第一页，模型会误以为店里没有条款文档。把第一页当成工具目录发布，还可能造成用户前后两次看到的工具不同。

## 第一步　拿游标，不猜页码

在阅读器从“正常两页”开始。`cursor` 是服务给出的续页标记，可以是一串不透明的文字。初始请求没有这个字段。服务给出 `nextCursor`，下一次请求才带上 `cursor`。

| 次序 | 发出的参数 | 服务返回 | 暂存 |
| --- | --- | --- | --- |
| 1 | `{}` | `pencil` 和 `p2` | `pencil` |
| 2 | `{"cursor":"p2"}` | `terms`，无续页 | `pencil, terms` |

从 `p2` 起读，只能得到 `terms`。第一页的结果已经在调用者那里，这次不能再拼一次。空页如果带有新的游标，继续按游标往后读。

在 `go` 目录运行

```sh
go run ./cmd/learn 91
go test -v ./_work -run '^Test91'
```

在 `_work/91_mcpcursor.go` 补全 `GatherPages`。先读[用例](../go/learn/91_mcpcursor_test.go)，再对照[参考实现](../go/learn/91_mcpcursor.go)。

## 第二步　同一个游标可能有两种含义

先在循环开头用一个集合拒绝所有重复游标，再喂三页。第一份给 `pencil → p2`，第二份给 `ruler → p2`，第三份给 `terms`。集合在第三次请求之前就拒绝了，丢掉真实条目。

改成比较相邻的两份结果。只有这次返回的续页标记和刚才使用的一样，条目也逐项相同，才保留一份提前结束。阅读器另一个输入让标记不断变化，到第 64 页仍然带续页，返回明确错误并丢掉暂存项。第 64 页恰好结束则成功。把第二页换成请求失败，调用者也不能把第一页当作完整列表。

## 第三步　找到原版 DSH 与 SDK 的分界

[`list_mcp_resources`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-resources/src/tools.ts#L31-L44) 把公开参数转为一条资源请求。[`request`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-resources/src/index.ts#L125-L129) 先按 Agent 所在的作用域找服务，找不到时直接回参数错误。[`listResources`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/connection.ts#L508-L523) 把初始游标交给客户端。原版在这里没写一个显式循环，自动收集后续页的是其锁定的 MCP 客户端 2.2.0。[`syncTools`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L193-L208) 获取工具定义时也会走完整列表。

[Go 连接](../go/internal/mcp/wire.go)上的 `pages` 和 [TS 连接](../ts/mcp-wire.ts)上的 `pages` 自行实现这一层。对照时用三种服务回复验证，分别是正常结束、同游标重发同一页、永远有新游标。最后一种返回 `LIST_PAGINATION_EXCEEDED`。在仓库根目录运行

```sh
npm run build
node --test --test-name-pattern='SDK mcp Go (collects resource|handles pagination)' tests/contract.mjs
```

## 进阶实作　在失败时收回部分目录

```sh
go run ./cmd/learn -deep 91
go test -overlay=./_deep91/overlay.json -v ./internal/mcp -run '^TestDeep91'
```

在 `_deep91/wire.go` 重建 [`pages`](../go/internal/mcp/wire.go)，用[进阶测试](../go/internal/mcp/deep91_test.go)检查。

让进阶起点只发一次请求。`TestDeep91FetchAllOrReportFailure` 会同时检查返回条目和实际发出的游标顺序。修复时在局部变量收集条目，保留首包的元数据，成功退出前删除 `nextCursor`。资源列表和模板列表的数组键不同，方法名和键都要由调用者传入。

[90 两个请求同时发出，哪一个先返回](90-rpcpair.md) ← [全书目录](README.md) → [92 两个不同的工具为什么撞名](92-toolname.md)
