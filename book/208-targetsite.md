# 208 服务地址换了一个端口怎么办

## 路由名看起来很对，能直接发送吗

采购服务有一个模型端点，部署在 `shop.example.invalid`。调用方可以只给路径，也可以提供完整地址。遇到完整地址，先验证它属于已选部署，再让组件查凭据。练习里的站点只用来解析字符串，不需要联网。

在 `go` 目录运行

```sh
go run ./cmd/learn 208
go test -v ./_work -run '^Test208'
```

在 `_work/208_targetsite.go` 补全 `SameSite`。先读[用例](../go/learn/208_targetsite_test.go)，再对照[参考实现](../go/learn/208_targetsite.go)。

先比较主机名。将端口换成 8443，主机名没有变化，测试却要求拒绝。再同时比较原始端口。现在缺省端口和写明 443 的 HTTPS 地址又会被误判成两家服务。先把协议、主机和实际使用的端口算清楚。

| 变化 | 能否继续 | 原因 |
| --- | --- | --- |
| 只更换路径 | 能 | 路径不会改变来源 |
| HTTPS 从省略端口变为显式 443 | 能 | 有效端口不变 |
| 同主机改用 8443 | 跳过 | 有效端口变了 |
| 地址带用户信息 | 跳过 | 无须接受另一套身份输入 |

## 在真实解析器上重做

入门函数接收已经拆分的字段，假定协议是 HTTP 或 HTTPS，主机已经规范化。进阶版要用 `net/url` 读地址。取出主机名时留意 IPv6 的括号，组合非默认端口时用 `net.JoinHostPort`。除了比较是否相等，还要拒绝无主机、带用户信息和不支持的协议。

## 进阶实作　只保留可比较的来源

```sh
go run ./cmd/learn -deep 208
go test -overlay=./_deep208/overlay.json -v ./internal/credentials -run '^TestDeep208'
```

在 `_deep208/router.go` 重建 [`originOf`](../go/internal/credentials/router.go)，用[进阶测试](../go/internal/credentials/deep208_test.go)检查。

## 原版 DSH 什么时候比较地址

[`routeKind`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L126-L131) 根据已登记的名字判断偏好。[`candidate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L181-L199) 对相对路径取部署的来源再拼路径，完整地址则比较双方来源和用户信息。[`unconnected`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-auth/src/index.ts#L202-L214) 在没有挂接时决定默认部署。

在 [TS 的候选生成器](../ts/deepseek-auth.ts) 找 `checkedURL`，对照 [Go 的 originOf](../go/internal/credentials/router.go)。两者使用的 URL 库不同。这里覆盖常见域名、端口以及 Go 侧的 IPv6 例子，没有穷尽国际化域名和所有非常规地址。Go 在给具体的 HTTP 请求加头时还会重验最终地址，避免解析之后被换掉。

[207 两条授权路线该先尝试谁](207-payorder.md) ← [全书目录](README.md) → [209 缺少密钥与填错密钥有何不同](209-authpick.md)
