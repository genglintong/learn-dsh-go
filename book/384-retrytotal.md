# 384 重试了两次怎样避免把累计用量算重

第一次请求的累计输入样本从 1 变为 3，发生重试，第二次报告 9。相加所有样本会得到 13，只看最后一次却只有 9。

在 `go` 目录运行

```sh
go run ./cmd/learn 384
go test -v ./_work -run '^Test384'
```

在 `_work/384_retrytotal.go` 补全 `AttemptTotal`。先读[用例](../go/learn/384_retrytotal_test.go)，再对照[参考实现](../go/learn/384_retrytotal.go)。

## 动手跟一次状态变化

1. **同一次只取末值**。找到 `total += samples`。流里面的中间值可能已经包含先前计数。第一行看到一和三时贡献三，不能贡献四。
2. **检查每次是否都报告**。找到 `if len(samples) == 0`。缺少一次记录表示合计未知，明确回报零表示这次计数为零。这两种情况需要不同分支。
3. **按步骤独立结算**。找到 `return total, len(attempts)`。在步骤结束才公布完整合计。下一步需要从空状态重新累计，不能带入本步的缺失标志。

## 原版 DSH 在哪里做这件事

- [`streamUsage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L190-L193) 一次尝试取流里最后一个用量块，同一次请求的中间累计值不能再相加。
- [`addUsage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L206-L225) 先处理整次缺失，再将共同报告的可选计数相加，不能把缺失当成零。
- [`stepUsage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L267-L287) 失败尝试与最后助手消息都参与累计，步骤结束后先归零再按完整度输出。

## 进阶实作　校验每个可选字段的完整性

```sh
go run ./cmd/learn -deep 384
go test -overlay=./_deep384/overlay.json -v ./internal/headless -run '^TestDeep384'
```

在 `_deep384/projection.go` 重建 [`addUsage`](../go/internal/headless/projection.go)，用[进阶测试](../go/internal/headless/deep384_test.go)检查。

第一行末值取 3，第二行取 9，正确合计 12。再删掉第一行样本，检查步骤结束行没有 `usage` 字段，下一步重新统计。进阶测试还要求只保留各次均有报告的可选计数。

对照 [TypeScript 的 `addUsage`](../ts/headless-output.ts) 和 Go 的 `addUsage`，每次尝试只看末次样本，缺失时保留未知状态。

[383 一条消息里哪些块能成为最终答案](383-answertext.md) ← [全书目录](README.md) → [385 截断一条中文进度时边界该落在哪](385-utf8budget.md)
