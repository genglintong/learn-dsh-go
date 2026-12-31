# 255 关闭推理后为什么还能重试

门店给这条路线禁用了推理，调用者却在初始化时传入 `high`。如果只是把它强行改成 `off`，调用者从哪里知道自己请求的行为没有生效？如果报错后留下半初始化状态，又会发生什么？

在 `go` 目录运行

```sh
go run ./cmd/learn 255
go test -v ./_work -run '^Test255'
```

在 `_work/255_disabledroute.go` 补全 `ThinkingChoice`。先读[用例](../go/learn/255_disabledroute_test.go)，再对照[参考实现](../go/learn/255_disabledroute.go)。

## 沿一次失败走到第二次成功

把下面的内容想象成一个单独的宿主补丁。它只规定路线能力，不改变模型名字。

```yaml
- id: llm-deepseek
  config:
    thinking: disabled
```

第一次初始化显式指定 `high`。先检查它是不是合法档位，再检查当前模型是否允许它。正常路线认识这个档位，关闭推理的路线只允许 `off`。拒绝的位置必须在保存进程的已初始化状态之前。模型端此时应该没有收到请求。

第二次留在原进程，使用相同的工作目录和模型，去掉强度字段。初始化应成功，第一轮请求头记录 `off` 且保留自动填入的标记。发到回环端的 `thinking.type` 是 `disabled`，也不再携带强度。显式指定 `off` 同样可用，但不会留下强度代填标记。

## 进阶实作　在建立路由前拒绝冲突

```sh
go run ./cmd/learn -deep 255
go test -overlay=./_deep255/overlay.json -v ./cmd/dsh -run '^TestDeep255'
```

在 `_deep255/sdk_request_header.go` 重建 [`parseSDKControls`](../go/cmd/dsh/sdk_request_header.go)，用[进阶测试](../go/cmd/dsh/deep255_test.go)检查。

动手时把 `nil`、空字符串、没有该字段写成三个不同的 JSON 输入。前两个都不能当成用户“没选”。[Go 初始化流程](../go/cmd/dsh/sdk.go)先传递限制给参数解析器。[TypeScript](../ts/sdk-request-header.ts) 对同一组输入执行同样检查。实际回归在[这里](../tests/sdk-official-provider.mjs)，查找 `rejects high`。

## 原版 DSH 先验证部署，再验证请求

部署自身同时写了禁用推理和默认高强度，[`thinking`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts#L241-L248) 所在的配置解析就会拒绝。合法的禁用路线由 [`OFF_ONLY_REASONING_EFFORTS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/model-info.ts#L83-L93) 给出单一可选档位。直到收到具体请求，[`requested`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/index.ts#L915-L935) 所在的调用解析才检查用户的显式选择。

自己引入一个故障，把设置“已初始化”挪到参数检查之前。观察第二次是否会报重复初始化。这个实验说明，先验证完再交付状态，保护的是下一次正常请求。

[254 一次请求里三种长度谁优先](254-modellimit.md) ← [全书目录](README.md) → [256 窗口大小和历史更新能分开吗](256-catalogwindow.md)
