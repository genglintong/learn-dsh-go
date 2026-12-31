# 234 旧客户端为什么看不见新模型

目录刚上架一个模型，它要求客户端至少达到 `0.2.3-alpha.10`，我们使用的原版基线是 `0.2.3-alpha.3`。直接比较字符串，数字 3 会排在数字 1 后面，程序可能错误放行。把这两个版本当作含有数字序号的语义版本再试一次。

在 `go` 目录运行

```sh
go run ./cmd/learn 234
go test -v ./_work -run '^Test234'
```

在 `_work/234_clientgate.go` 补全 `ClientGate`。先读[用例](../go/learn/234_clientgate_test.go)，再对照[参考实现](../go/learn/234_clientgate.go)。

## 先写决策表

| 当前模型 | 最低要求 | 结果 |
| --- | --- | --- |
| 已内建 | 缺省 | 允许 |
| 新名称 | 缺省 | 不支持 |
| 任意 | 合法但比本机高 | 请升级 |
| 任意 | 无法解析 | 不支持 |
| 任意 | 合法且本机满足 | 允许进入能力检查 |

先实现前两行，别在此之前把空字段送进版本比较器。给其余输入调用 `semver.IsValid` 和 `semver.Compare`。基础题约定输入使用 Go 库要求的 `v` 前缀。比较 `alpha.2`、`alpha.10` 和同版本的正式版，后两者都比当前预发布版本高。

## 进阶实作　执行最低版本要求

```sh
go run ./cmd/learn -deep 234
go test -overlay=./_deep234/overlay.json -v ./internal/discovery -run '^TestDeep234'
```

在 `_deep234/listing.go` 重建 [`gateOf`](../go/internal/discovery/listing.go)，用[进阶测试](../go/internal/discovery/deep234_test.go)检查。

进阶代码要接收远端字符串。先读 `parseVersion`，它把完整版本规范化后才交给 Go 库。试着删掉“三段数字”检查，短写的 `0.2` 在两个库里会得到不同结果。恢复检查，用 `TestDeep234Requirement` 确认未知格式走“不支持”。[TypeScript 版本判定](../ts/discovery.ts) 使用 npm 的 semver。两边共享的是一组可观察的用例，极端版本字符串仍要逐例核对。

## 原版 DSH 在哪里拒绝

[`requirementOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L103-L115) 只读取当前产品的子项。[`gateOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L76-L94) 根据版本和内建集合决定一行有没有资格继续接受能力检查。如果版本太低且协议也缺失，应先记录升级原因。最后在 [`refuseListedModel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L172-L182) 看错误怎样交给调用者。读 [三端准入测试](../tests/sdk-account-provider.mjs) 里的 `later`，它既检查错误码，也断言实际推理请求数等于零。

[233 接口说能收图片就一定能对话吗](233-modelinputs.md) ← [全书目录](README.md) → [235 模型标签只能放十二个什么](235-modellabel.md)
