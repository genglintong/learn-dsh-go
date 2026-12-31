# 427 断开连接和工具下架，哪次会忘记选择

店铺提供十个工具，买家只把查价和打印加入当前会话，审计员只加了查价。这叫按需加载。现在店铺暂时断开，重连之后只有打印，随后查价又上架。谁还可以直接使用查价？

这里要跟踪两份数据。店铺决定当前可用的目录，每个 Agent 维护自己已经选择的名字。第 426 章处理旧请求是否仍可执行，这一章要回答下一次请求会带哪些工具。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 427
go test -v ./_work -run '^Test427'
```

打开 `_work/427_loadmemory.go`，补全 `KeepLoaded`。先读[测试输入和预期](../go/learn/427_loadmemory_test.go)，再核对[参考实现](../go/learn/427_loadmemory.go)。

## 把空目录和没有消息分开

| 输入 | 买家选择 | 审计员选择 | 发生了什么 |
| --- | --- | --- | --- |
| 初始 | lookup、label | lookup | 两人各自加载 |
| 连接暂时中断 | lookup、label | lookup | 保留选择，离线期间不能调用 |
| 新目录只有 label | label | 空 | 两边都忘记 lookup |
| 又发布 lookup、label | label | 空 | 不会替两人自动选回查价 |
| 买家再次加载 lookup | label、lookup | 空 | 只有买家重新选择 |

1. 给 `KeepLoaded` 传入 `confirmed`。`false` 代表没有拿到新的有效目录，`true` 代表交付成功。`nil` 切片本身无法表达这层含义。
2. 用原始名字构造 `available`。和[第 92 章](92-toolname.md)比较，远端名字用于匹配，暴露给模型的名字还要带命名空间。
3. 对每个人单独循环，创建一份新的 `kept`。保留的条目按原顺序追加。没有入选的人也保留一条空记录。
4. 先运行“断开”输入，修改返回切片中的第一个名字，检查原选择是否被改写。接着把“只有 label”的返回值交给“重新上架”，再看两份选择。

## 用反例检查实现

只在渲染目录时过滤缺少的工具，看起来也能让 `lookup` 消失。等它重新上架时，旧选择会自动生效。真实回归中错误实现答复 `Already loaded`，原版要求重新加载，答复 `Loaded`。最后再检查已确认的空目录。这里必须清空所有已加载的名字。

## 原版 DSH 怎样处理这一步

- [`eligible`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tools.ts#L274-L289)　同步结果回来后先看连接是否还有资格交付这次结果，再看上一代何时撤下。
- [`loads.names.delete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tool-loading.ts#L89-L98)　按作用域遍历已选择的名字。哪些会重新注册，哪些会从已加载集合中消失？
- [`registered.clear`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client/src/tool-loading.ts#L99-L106)　区分处理连接撤回时清空的注册记录，与等待下一份有效目录的选择记录。

原版 `publish` 在新目录内找不到旧名字时会删去选择。撤销当前注册时则保留名字，等待下一次有效目录。Go 将选择表放在每个 `server` 上，在一把写锁里完成清理与发布。TS 的 `publish` 在不跨越 `await` 的一段代码内完成相同处理。练习返回副本，运行时在内部更新自己拥有的集合。按需加载决定工具发现与选择，文件权限和审批仍要各自检查。

## 进阶实作　断开连接和工具下架，哪次会忘记选择

```sh
go run ./cmd/learn -deep 427
go test -overlay=./_deep427/overlay.json -v ./internal/mcp -run '^TestDeep427'
```

编辑 `_deep427/host.go` 中的 `publish`。检查[进阶断言](../go/internal/mcp/deep427_test.go)，再对照 [Go 运行时](../go/internal/mcp/host.go)和 [TypeScript 的 `publish`](../ts/mcp.ts)。

依次执行 `publish(nil)`、`publish(只有标签)`、`publish(恢复查价)`，最后发布一份已确认的空表。除检查名字外，核对 `snapshot()` 是否已经指向新表。再到[真实双会话用例](../tests/sdk-mcp.mjs)搜索 `forgets a withdrawn`，检查两人各自的加载回执。

[426 同名标签工具为什么不能接手旧请求](426-listingid.md) ← [全书目录](README.md) → [428 能不能并行，先问谁还有资格回答](428-liveclass.md)
