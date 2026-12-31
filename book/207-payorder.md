# 207 两条授权路线该先尝试谁

## 哪一方会承担这次请求

现在假设同一台主机既能使用账号，也能使用单独提供的 API 密钥。有人把这两个名字直接塞进数组，按数组顺序挑第一个可用的。这会让本来要求走密钥的请求改用账号。确定顺序之前，先分清三个输入。

| 输入 | 例子 | 解决的问题 |
| --- | --- | --- |
| `billing` | auto | 是否明确指定计费来源 |
| `route` | 一个已登记的模型路线 | 自动选择时应优先考虑什么 |
| `accepts` | 只接受 api-key | 当前请求适配器能处理哪种授权 |

在 `go` 目录运行

```sh
go run ./cmd/learn 207
go test -v ./_work -run '^Test207'
```

在 `_work/207_payorder.go` 补全 `AuthOrder`。先读[用例](../go/learn/207_payorder_test.go)，再对照[参考实现](../go/learn/207_payorder.go)。

把 `accepts` 从密钥在前换成账号在前。只要两者都在，自动顺序就不应该随它变化。再把路由指定成密钥专用，并限制为只接受账号，结果应当是空数组。这里没有做网络尝试，连实际值都还不该去取。

## 把不同优先级写成四行

明确指定时只给一个候选。自动模式匹配账号路由时，先账号再密钥。自动模式匹配密钥路由时只给密钥。自动模式没有匹配到已登记的路由时，才先看密钥再看账号。最后用 `accepts` 去掉不支持的方式。

## 进阶实作　决定授权顺序

```sh
go run ./cmd/learn -deep 207
go test -overlay=./_deep207/overlay.json -v ./internal/credentials -run '^TestDeep207'
```

在 `_deep207/router.go` 重建 [`order`](../go/internal/credentials/router.go)，用[进阶测试](../go/internal/credentials/deep207_test.go)检查。

读 [Go 的 Candidates](../go/internal/credentials/router.go)，它复制登记信息后才调用读取部署配置的函数，避免在持锁期间调用扩展逻辑。对照 [TS 的 order](../ts/deepseek-auth.ts)，看相同请求怎样走到相同候选。

## 原版 DSH 把选择和取值分开

[`connect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L113-L119) 按方式登记部署。[`order`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L168-L178) 只计算偏好顺序，[`candidates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L140-L142) 再根据调用方能力过滤。[共同输入](../tests/fixtures/routes.json)里的 `official`、`account` 和 `unsupported` 分别检验这三种分支。授权来源列表不会在这一步读取任何密钥。

[206 查到一个值就可以发给模型吗](206-wirevalue.md) ← [全书目录](README.md) → [208 服务地址换了一个端口怎么办](208-targetsite.md)
