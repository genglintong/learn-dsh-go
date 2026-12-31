# 215 账号服务可以把请求发给谁

## 把一项授权拆成三段路

上一章已经能用环境变量调用模型。现在想给小店助手加一个登录按钮，让人能看用量、收通知、发起推理。三件事都发生在同一个界面，网络请求却可能去三个不同的服务。如果把地址全都从一份项目配置里读出来，打开别人的项目就可能改变登录请求的去向。

先在纸上画三行。登录平台负责交换和资料。通知服务负责列表与操作。推理服务只接收投给模型的请求。这一章只决定服务根地址合不合格，还没有授权任何一条请求。

在 `go` 目录运行

```sh
go run ./cmd/learn 215
go test -v ./_work -run '^Test215'
```

在 `_work/215_serviceorigin.go` 补全 `HostService`。先读[用例](../go/learn/215_serviceorigin_test.go)，再对照[参考实现](../go/learn/215_serviceorigin.go)。

## 先让一个很像正确答案的实现失败

把函数暂时改成只判断字符串是否以 `https://` 开头。测试里的 `https://shop.invalid/x` 就会误过。后续拼上固定接口时，维护者未必知道它会落到根目录还是 `/x` 下。把接口路径留给代码，配置就只需交代协议、主机和端口，这三项合起来叫做来源。

1. 用 `url.Parse` 解析一次，确认有主机，地址中没有内嵌用户信息。检查解析错误后再读字段。
2. 根路径可省略，也可写一个斜线。带业务路径、查询或片段时立即拒绝。
3. 对明文 HTTP 同时要求显式开关与回环主机。回环表示请求回到本机。把 `localhost` 改成 `localhost.invalid`，名字有相同前缀也要拒绝。

在阅读器切换两个回环选项。地址不动，只改允许开关，结果应从拒绝变为允许。切到夹带路径，即使使用 HTTPS 也不能通过。

## 进阶实作　拒绝带路径的服务来源

```sh
go run ./cmd/learn -deep 215
go test -overlay=./_deep215/overlay.json -v ./internal/account -run '^TestDeep215'
```

在 `_deep215/platform.go` 重建 [`platformOrigin`](../go/internal/account/platform.go)，用[进阶测试](../go/internal/account/deep215_test.go)检查。

把 `https://Shop.invalid:443/` 变成 `https://shop.invalid`。先看 [hostOnly](../go/internal/account/platform.go) 如何处理默认端口和 IPv6，再让 `platformOrigin` 返回规范化的字符串。读 [TypeScript 的 Platform](../ts/account-platform.ts)，找出调用三次 `origin` 的位置。Go 和 TypeScript 都在宿主创建服务时完成检查。

## 原版 DSH 在哪里画边界

顺着 [`Config`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L72-L83) 找到三个部署配置，在 [`platformOrigin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts#L26-L35) 读平台与通知的共同约束，再看 [`inferenceOrigin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L139-L148) 单独处理推理地址的分支。原版允许推理使用符合来源格式的 HTTP 地址。课程把三项都限制为 HTTPS 或显式启用的回环 HTTP。这是课程附加的限制。

下一章再加第四个地址。它由本机的回调监听器提供，恰好要求写明端口。

[214 为什么终端看不到模型用的变量](214-shellnames.md) ← [全书目录](README.md) → [216 浏览器返回时要找哪个端口](216-returnport.md)
