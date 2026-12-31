# 254 一次请求里三种长度谁优先

打开[商店补丁](../examples/api-models.patch.yml)，路线声明 `maxTokens` 为 2048，`store-fast` 又写了 1200。调用者显式要求 3360。你会选三个数字中最小的那个，还是按字段归属决定？

在 `go` 目录运行

```sh
go run ./cmd/learn 254
go test -v ./_work -run '^Test254'
```

在 `_work/254_modellimit.go` 补全 `OutputCap`。先读[用例](../go/learn/254_modellimit_test.go)，再对照[参考实现](../go/learn/254_modellimit.go)。

## 先别让三个数字挤在同一层

在练习里用零代表某一层没有提供长度。实际 SDK 用字段存在性区分，显式提供零会直接报错。先从路由默认值开始，再查选中模型是否有自己的默认值，最后看用户有没有为本轮提供长度。把得到的数填在纸上，旁边再加一列“是否代填”。

| 模型 | 显式请求 | 实际发送 | 代填 |
| --- | --- | --- | --- |
| `store-small` | 无 | 2048 | 是 |
| `store-fast` | 无 | 1200 | 是 |
| `store-fast` | 1200 | 1200 | 否 |
| `store-fast` | 3360 | 3360 | 否 |

第二行和第三行发出的数相同，只有在配置变化后才看得出差别。删除你的来源标记，再让测试检查第三行。即使数字算对了，恢复时也没有足够的信息知道哪项应该重算。

## 进阶实作　把默认值的来源写进请求头

```sh
go run ./cmd/learn -deep 254
go test -overlay=./_deep254/overlay.json -v ./cmd/dsh -run '^TestDeep254'
```

在 `_deep254/sdk_request_header.go` 重建 [`requestHeader`](../go/cmd/dsh/sdk_request_header.go)，用[进阶测试](../go/cmd/dsh/deep254_test.go)检查。

阅读 [routeDefaults](../go/cmd/dsh/sdk_official.go)。它按当前提供方与模型查找默认值。再进入 `requestHeader`，记录两个独立开关。即使显式长度覆盖了默认长度，推理强度仍可能是默认的。二者都明确指定时，整个 `adapterDefaults` 就可以省略。

## 原版 DSH 在哪里作决定

先看 [`defaultMaxTokens`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/model-info.ts#L68-L82)，模型行的声明优先于连接默认值。接下来 [`resolveCallWithInfo`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/index.ts#L907-L916) 只给缺失项填入候选。最后对照 [`adapterDefaults`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm/src/index.ts#L965-L981)，它根据解析前后字段的有无记录来源。

打开 [TS 的 requestHeader](../ts/sdk-request-header.ts) 和[回环测试](../tests/sdk-official-provider.mjs)。沿 `uses store-fast off` 顺序核对事件里的 `maxTokens` 和 HTTP 正文里的 `max_tokens`。二者都应该是 3360。这里验证的是请求组装，服务方仍可能有自己的硬限制。第 236 章的远端目录上限裁剪属于更早的目录解析步骤。

[253 空目录能说明服务离线吗](253-catalogoffer.md) ← [全书目录](README.md) → [255 关闭推理后为什么还能重试](255-disabledroute.md)
