# 376 能否写文件和能否请求批准分开算

给库存任务加了一个票据目录，又要求 `--approval-policy never`。能在已授权目录写入和能否进一步询问是两个问题。把它们压成同一布尔值会让读者误解权限。

在 `go` 目录运行

```sh
go run ./cmd/learn 376
go test -v ./_work -run '^Test376'
```

在 `_work/376_policytext.go` 补全 `PolicyPreview`。先读[用例](../go/learn/376_policytext_test.go)，再对照[参考实现](../go/learn/376_policytext.go)。

## 动手跟一次状态变化

1. **先取预设再取覆盖值**。找到 `parts := []string{mode}`。权限预设提供一对默认值，额外的审批开关只覆盖审批维度。先把两个维度拆开。
2. **筛选真正展示的目录**。找到 `if mode == "workspace-write"`。重复追加只保留第一次出现。只读会话不应提示有可用的额外写目录。
3. **补上当前审批说明**。找到 `return strings.Join(parts`。这里显示的是政策说明的紧凑版。能否修改文件仍由工具在执行时根据有效策略决定。

## 原版 DSH 在哪里做这件事

- [`setApprovalPolicy`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L375-L379) 先应用预设，再处理独立的审批选项，确定本次输出的序号起点。
- [`renderPolicyContext`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox-policy/src/index.ts#L62-L73) 只在工作区写入模式展示目录清单，说明当前策略而不假定工具一定可用。
- [`NEVER_SENTENCE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-approval/src/index.ts#L189-L201) 会话审批服务读取覆盖值或默认值，决定本次应该给模型的审批说明。

## 进阶实作　按真实策略生成两段提示

```sh
go run ./cmd/learn -deep 376
go test -overlay=./_deep376/overlay.json -v ./internal/headless -run '^TestDeep376'
```

在 `_deep376/policy.go` 重建 [`RenderPolicy`](../go/internal/headless/policy.go)，用[进阶测试](../go/internal/headless/deep376_test.go)检查。

连续传两次同一目录，检查提示里只出现一次。切成只读后再查，目录清单应消失。此时仅改变了模型能读到的说明，第 378 章会检查文件究竟有没有被创建。

对照 [TypeScript 的 `renderPolicy`](../ts/headless-policy.ts) 和 Go 的 `RenderPolicy`，给工作区追加两次同目录，改变沙箱是否影响审批。

[375 已有任务时不要等一个永不结束的管道](375-taskpipe.md) ← [全书目录](README.md) → [377 目录没变为什么模型还会再收到提醒](377-freshcontext.md)
