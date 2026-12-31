# 242 网络超时与缓存过期为什么要分开

同事把“模型目录要尽量新”理解成把两个时间值全设为零。服务一启动就报配置错。先把调用方等待一次网络请求的上限和目录保存多久写在纸的两边，然后分别改一次。

在 `go` 目录运行

```sh
go run ./cmd/learn 242
go test -v ./_work -run '^Test242'
```

在 `_work/242_accountoptions.go` 补全 `ReadTiming`。先读[用例](../go/learn/242_accountoptions_test.go)，再对照[参考实现](../go/learn/242_accountoptions.go)。

## 两个时钟从不同的位置开始

| 字段 | 默认值 | 计时起点 | 零的行为 |
| --- | --- | --- | --- |
| `modelsTimeoutMs` | 5000 毫秒 | 发起目录请求 | 拒绝配置 |
| `modelsMaxAgeMs` | 600000 毫秒 | 上一次加载结束 | 下次读取可立刻刷新 |

先只判断两个数是否非负，这会放过零超时和半毫秒的缓存寿命。测试里还放了一个半毫秒的网络等待值，这个输入是允许的。把网络等待限制在正的计时器范围，再单独检查缓存寿命是不是整数。运行阅读器里的“每次刷新”，看看它为什么仍然可以启动。

## 进阶实作　验证账号插件配置

```sh
go run ./cmd/learn -deep 242
go test -overlay=./_deep242/overlay.json -v ./internal/account -run '^TestDeep242'
```

在 `_deep242/provider_config.go` 重建 [`ParseProvider`](../go/internal/account/provider_config.go)，用[进阶测试](../go/internal/account/deep242_test.go)检查。

真实函数还负责解析单模型覆盖和文件清理批次。打开 [账号插件样例](../examples/account.patch.yml)，先定位 `modelOverrides`，再看同一缩进下可以增加的时限字段。主机和授权由宿主给出。即使用户把它们写进项目 YAML，课程配置也要拒绝。[TypeScript 的 accountOptions](../ts/account-provider.ts) 做相同检查。

## 原版 DSH 的零值语义

[`resolveListingTiming`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-config.ts#L55-L64) 验证两个等待参数，[`resolveAccountOptions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/config.ts#L84-L97) 将它们和目录地址组合起来，[`schedule`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L168-L179) 在寿命为零时不安排定时刷新。这样才不会在无人使用时形成忙循环。课程用 Go 的 `time.Duration` 表示毫秒，额外限制了纳秒换算不会溢出的最大寿命。原版接收的安全整数范围更广。配置错误先在启动时暴露，不要靠扩大外层测试超时掩盖它。

[241 为什么慢响应不能覆盖新账号的目录](241-latecatalog.md) ← [全书目录](README.md) → [243 选中模型后为什么还要再取授权](243-accountsend.md)
