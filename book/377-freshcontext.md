# 377 目录没变为什么模型还会再收到提醒

恢复同一个项目，目录没动，审批从询问改为自动拒绝。只比较工作目录会让模型沿用过时说明。

在 `go` 目录运行

```sh
go run ./cmd/learn 377
go test -v ./_work -run '^Test377'
```

在 `_work/377_freshcontext.go` 补全 `NeedReminder`。先读[用例](../go/learn/377_freshcontext_test.go)，再对照[参考实现](../go/learn/377_freshcontext.go)。

## 动手跟一次状态变化

1. **读取最后保留的上下文**。找到 `if before.Directory`。旧状态来自当前可见的历史。只保存曾经发给模型的说明，用它来比较新内容。
2. **比较组成说明的各个字段**。找到 `if before.Sandbox`。把审批从询问切换到自动拒绝，目录值仍相同。比较目录字符串无法识别这种变化。
3. **身份变化也算内容变化**。找到 `return before.Identity`。四项全部相同才复用旧提醒。原版比较分段数组，这里只取当前练习关心的四个字段。

## 原版 DSH 在哪里做这件事

- [`RuntimeContextProjection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/runtime-context.ts#L37-L54) 从日志末尾寻找仍在当前模型视野内的那份上下文，提取当时的分段。
- [`deepEqualJson`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/runtime-context.ts#L76-L81) 对比的是整个有序数组，位置、名称或内容改变都可能需要新的快照。
- [`createUserMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/runtime-context.ts#L82-L91) 将最新说明写成结构化用户消息，新提示声明它替代此前的会话信息。

## 进阶实作　回放时只接受已知且有序的说明

```sh
go run ./cmd/learn -deep 377
go test -overlay=./_deep377/overlay.json -v ./cmd/dsh -run '^TestDeep377'
```

在 `_deep377/sdk_directory.go` 重建 [`recordedPolicy`](../go/cmd/dsh/sdk_directory.go)，用[进阶测试](../go/cmd/dsh/deep377_test.go)检查。

把段落顺序换成审批在前、沙箱在后，回放必须拒绝。正常恢复时只从记录复原对比用的文本。Go 的 `contextChanged` 和 [TS 的快照生成](../ts/sdk.ts)在成功追加后才记下已发送的版本，权限仍来自生效配置。

对照 [TypeScript 的 `identityStale`](../ts/sdk-recover.ts) 和 Go 的 `recordedPolicy`，保持目录不变，分别修改审批和身份，观察何时重发。

[376 能否写文件和能否请求批准分开算](376-policytext.md) ← [全书目录](README.md) → [378 允许写入隔壁目录也要守住边界](378-grantroot.md)
