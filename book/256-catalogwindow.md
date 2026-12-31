# 256 窗口大小和历史更新能分开吗

现在换一张手写目录。仍然叫 `deepseek-flash`，但只声明文字能力，窗口采用路线的 32768，也没有声明支持在历史里更新系统指令。沿用旧的名字能否继续使用原来的大窗口和更新方式？

在 `go` 目录运行

```sh
go run ./cmd/learn 256
go test -v ./_work -run '^Test256'
```

在 `_work/256_catalogwindow.go` 补全 `WindowAndUpdate`。先读[用例](../go/learn/256_catalogwindow_test.go)，再对照[参考实现](../go/learn/256_catalogwindow.go)。

## 两个字段各有来源

在 [Go 初始化入口](../go/cmd/dsh/sdk_request_header.go) 看一下原有的内建默认值。它会给这个名字先填入 1048576，并把系统指令更新方式设为 `in-history`。如果接下来只做“新值非空时覆盖”，会把旧能力粘在同名的新部署上。

先在练习里做两次独立决定。读取模型行的窗口，如果没有给出就使用路线长度。再看当前模型是否明确声明了历史内更新。将 `store-fast` 的更新声明删掉，它的 8192 窗口仍然成立。把模型换成目录里没有的名字，回到 32768 和保守的开头投影。

## 进阶实作　清除同名模型的旧能力

```sh
go run ./cmd/learn -deep 256
go test -overlay=./_deep256/overlay.json -v ./cmd/dsh -run '^TestDeep256'
```

在 `_deep256/sdk_official.go` 重建 [`officialContext`](../go/cmd/dsh/sdk_official.go)，用[进阶测试](../go/cmd/dsh/deep256_test.go)检查。

进阶测试先人为放进旧窗口和旧开关，再调用真正的配置合并函数。试着把更新字段的赋值改成“只在新值非空时写”。同名替换的测试会第一个指出残留。修好后记得核对 [TS 的 routeContext](../ts/sdk.ts)。TS 必须删除没有声明的可选属性。保留值为 `undefined` 的属性会让内存对象与重新读回的 JSON 形状不一致。

## 原版 DSH 如何记录这个边界

[`modelInfo`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/model-info.ts#L64-L80) 同时提供上下文预算和模型能力，两项从不同字段求出。[`systemPromptUpdate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/index.ts#L985-L994) 所在调用把系统指令更新方式和工具更新方式分开交给执行循环。最后读 [`requestContext`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L690-L704) 的比较条件。只有提供方、模型、窗口或系统指令更新方式发生变化，才追加新的上下文事实。

在[三端实验](../tests/sdk-official-provider.mjs)里核对 `uses store-small low` 和 `uses store-fast low`。再看下一章的重启样本。改动输出长度与推理强度会改变请求头，但它们不属于窗口，所以不该多记一条上下文。

[255 关闭推理后为什么还能重试](255-disabledroute.md) ← [全书目录](README.md) → [257 重启后该记住上次的强度吗](257-defaultmarker.md)
