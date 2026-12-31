# 93 加载成功了，为什么这一批还不能用

工具目录扩展到几百个，每一轮模型请求都附上所有输入约束，会占用大量上下文。原版 DSH 允许先给出一份短清单。等模型确定要做什么，再把对应工具加入当前 Agent 可用的集合。

## 第一步　让工具在下一步出现

在[服务配置](../examples/mcp.patch.yml)的一份副本里，把 `toolLoading: on-demand` 放在 `serverName` 的同一级。默认的 `eager` 会立即公开远端工具。切成按需方式后，模型先收到 `mcp__shop__load_tools` 和一份列着原始名字的短清单。下面的契约会为你自动写临时配置。

```sh
npm run build
node --test --test-name-pattern='SDK mcp Go (load validates|sorts two|to Go)' tests/contract.mjs
```

| 模型请求 | 这一步提出的调用 | 使用 lookup 的结果 |
| --- | --- | --- |
| 第 1 步 | 加载 `lookup` 和 `other` | 后者不在清单，整组失败 |
| 第 2 步 | 查询两支铅笔 | 未知工具 |
| 第 3 步 | 同时提出加载 `lookup` 和查询三支铅笔 | 加载成功，查询仍是未知工具 |
| 第 4 步 | 查询四支铅笔 | `amount=28` |
| 第 5 步 | 汇总结果 | 无需再请求工具 |

每个工具批次都从一份已确定的清单开始。否则同一组工具能否执行，就可能取决于哪个请求抢先返回。这个实验显式提供五步，包含末尾给模型作答的机会。

在 `go` 目录运行

```sh
go run ./cmd/learn 93
go test -v ./_work -run '^Test93'
```

在 `_work/93_mcpload.go` 补全 `LoadSelection`。先读[用例](../go/learn/93_mcpload_test.go)，再对照[参考实现](../go/learn/93_mcpload.go)。

## 第二步　先验证，再改变状态

把未知名放在第二个位置。先实现一个循环，看到合法名字就立刻登记。第一项 `lookup` 会在后面失败时残留，这是本课要抓的缺陷。改成两遍，第一遍只验证，第二遍再写入。

第二遍仍需区分两张表。`seen` 只在本次请求里去重。`loaded` 跨步骤保存，归属于发起请求的 Agent。打开阅读器的“重复申请”和“已经加载”，前者新增一次，后者只报告已经存在。

## 第三步　沿着原版 DSH 的三个生命周期看

[`McpToolLoader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tool-loading.ts#L34-L52) 保存服务提供的集合和各 Agent 的加载记录。[`catalog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tool-loading.ts#L113-L130) 取描述首行，按原名排序。[`load`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tool-loading.ts#L135-L162) 在验证之后才创建作用域并注册。[`publish`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tool-loading.ts#L89-L106) 重新发布目录时可以恢复还在同一个 Agent 里、远端仍然提供的工具。

[Go 加载器](../go/internal/mcp/loader.go)把权限写入当前 Agent 的集合，[步骤入口](../go/cmd/dsh/sdk_directory.go)在下一次模型请求之前生成新快照。[TS 加载器](../ts/mcp.ts)和[步骤入口](../ts/sdk.ts)采用独立实现。对比刷新和重启，刷新时同一进程仍有加载记录，重启恢复历史时，旧消息里出现过的工具不会自动加入新进程。

## 进阶实作　原子登记一组工具名

```sh
go run ./cmd/learn -deep 93
go test -overlay=./_deep93/overlay.json -v ./internal/mcp -run '^TestDeep93'
```

在 `_deep93/loader.go` 重建 [`load`](../go/internal/mcp/loader.go)，用[进阶测试](../go/internal/mcp/deep93_test.go)检查。

先看进阶测试把 `b` 预装进集合。输入 `a, missing` 返回失败后，仍然必须只有 `b`。再送入 `b, a, a`，观察新加入和已存在各一项。最后用新的会话名再问一次价格，检查上一次加载没有穿过会话边界。

[92 两个不同的工具为什么撞名](92-toolname.md) ← [全书目录](README.md) → [94 读到二进制资源后，模型会看到什么](94-blobview.md)
