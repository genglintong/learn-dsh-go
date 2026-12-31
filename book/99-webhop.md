# 99 跟着跳转之前，先比较哪三个字段

已经选好了直接抓取。模型请求 `https://shop.example:8443/list/pens`，商店回了 302，要求客户端去 `../price`。如果把两个字符串直接拼接，你会得到一个不属于价目表的地址。更麻烦的是，服务器可以要求客户端去另一台机器。

本章地址都用来做字符串与 URL 运算，不会真的建立连接。GET 指读取一个资源，302 是一次要求客户端另找地址的响应。新地址放在 `Location` 里。

## 第一步　展开后再决定

在 `go` 目录运行

```sh
go run ./cmd/learn 99
go test -v ./_work -run '^Test99'
```

在 `_work/99_webhop.go` 补全 `NextWebPage`。先读[用例](../go/learn/99_webhop_test.go)，再对照[参考实现](../go/learn/99_webhop.go)。

先只填 `base.Parse(location)` 那一段。相对路径从当前文档所在目录开始，`../` 退一级，结果是 `https://shop.example:8443/price`。把目标改成 `//other.example/price`。这一条会继承协议，同时替换主机。用“开头是不是斜线”判断安全显然不够。

| 目标 | 同源吗 | 理由 |
| --- | --- | --- |
| `../price` | 是 | 协议、主机、端口都保留 |
| `http://shop.example:8443/price` | 否 | 协议变了 |
| `https://shop.example/price` | 否 | 默认端口 443 与 8443 不同 |
| `//other.example/price` | 否 | 主机变了 |

加上比较后，再插入“只剩零次”和“地址中带身份”的检查。前者防止同站点两个链接循环互跳。后者避免把登录信息塞进会被记录的 URL。练习假定输入已经规范化。进阶题再处理大小写、默认端口和国际化域名。

## 第二步　决定权在谁手里

在 [Go 的 get](../go/internal/web/http.go) 找到 `RoundTrip`。它只完成一跳，调用者看得到每一次响应。收到跳转后关闭这次响应体，检查次数和目标，然后才决定要不要发下一次。普通结果则交给正文读取器，离开时也会关闭。用 [TS 的 get](../ts/web-http.ts) 对照。它在 `finally` 中释放对应响应。

课程只接受宿主列入 `DSH_WEB_ALLOWED_ORIGINS` 的站点。用于发送提供方凭据的 `DSH_WEB_API_ORIGINS` 是另一张清单。示例测试在本地随机端口开两条路由，授权只传给当次子进程。请用自己控制的页面观察访问次数，别把真实登录链接填进练习。

## 原版 DSH 逐跳判断

看 [`requestOnce`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/provider.ts#L113-L124) 里禁用自动跟随的选项，再读 [`followAndRead`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/provider.ts#L66-L108)。它首先处理次数上限和缺失位置，接着把相对地址展开，重新检查 [`parseFetchUrl`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/policy.ts#L26-L40)，最后经 [`isSameOrigin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-fetch-http/src/policy.ts#L65-L67) 决定是否继续。原版中的同源判断针对跳转。课程给首次请求额外加了宿主授权。

## 进阶实作　每次跳转都重新验证

```sh
go run ./cmd/learn -deep 99
go test -overlay=./_deep99/overlay.json -v ./internal/web -run '^TestDeep99'
```

在 `_deep99/http.go` 重建 [`redirect`](../go/internal/web/http.go)，用[进阶测试](../go/internal/web/deep99_test.go)检查。

让入口为 `https://shop.example/catalog/list`，把下一跳写成 `https://SHOP.example:443/next`。规范化以后可以去。再改成 `8443`，应当得到 `WEB_REDIRECT_BLOCKED`。在共享契约里，循环跳转上限为 2 时，服务器能看见最初一次和后续两次，一共 3 次 GET。

[98 有两个网页服务，谁接这次请求](98-webroute.md) ← [全书目录](README.md) → [100 同一段价格，为什么有三种长度上限](100-textcap.md)
