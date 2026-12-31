# 231 问价格之前去哪里找模型

第 230 章的宿主已经能确认一份登录是否还有效。现在要给商店助手选一个能回答价格的模型。假设宿主给了 `https://shop.invalid/anthropic/v1`，把 `/models` 直接拼在后面会得到什么？先在纸上写出答案。这里用的域名只供推演，练习不会访问它。

在 `go` 目录运行

```sh
go run ./cmd/learn 231
go test -v ./_work -run '^Test231'
```

在 `_work/231_listingpath.go` 补全 `DirectoryURL`。先读[用例](../go/learn/231_listingpath_test.go)，再对照[参考实现](../go/learn/231_listingpath.go)。

## 从两个请求倒推地址

同一次选择里有两次不同的网络动作。目录读取用 `GET /models`，确认后才用 `POST /anthropic/v1/messages`。前者属于整个部署，后者属于 Messages 协议。端口一旦丢失，两个请求甚至可能落在不同进程。

1. 用 `url.Parse` 拆开输入。相对路径也可能解析成功，接着检查 `Hostname()` 和 `User`。只写了 `/anthropic` 时，函数应返回空串。
2. 只允许 HTTP 与 HTTPS。把 `http://127.0.0.1:8040/test?q=1` 填入测试。确认问号后面的内容不会带到目录。
3. 用 `Host` 组装地址。换成 `Hostname()` 再测一次，观察端口断言。这是两个方法名看起来相似却最容易用错的地方。

## 进阶实作　先定地址再请求

```sh
go run ./cmd/learn -deep 231
go test -overlay=./_deep231/overlay.json -v ./internal/discovery -run '^TestDeep231'
```

在 `_deep231/listing.go` 重建 [`ModelListingURL`](../go/internal/discovery/listing.go)，用[进阶测试](../go/internal/discovery/deep231_test.go)检查。

进阶版本额外返回错误。把本机 IPv6 测例中的方括号和端口圈出来，再读 [TypeScript 的 modelListingURL](../ts/discovery.ts)。浏览器的 URL 实现会规范化主机和默认端口，Go 的这个辅助函数保留输入中的主机写法。比较结果时要区分本例的地址构造和发送前的部署校验。

## 对照原版 DSH

从 [`resolveAccountOptions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/config.ts#L84-L96) 进入 [`modelListingURL`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L24-L26)。注意用的是部署的来源，路径从根开始。接着读 [`requestModelListing`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L241-L251)，它禁止跟随重定向。课程的 [RequestListing](../go/internal/discovery/cache.go) 也不跟随跳转，并把明文 HTTP 限在回环地址，响应最多读取 4 MiB。这两个边界在接入自建服务时要单独验证。

下一章从响应已经到手的地方继续。先别急着为每一行画按钮，同一个模型可能在列表里出现两次。

[230 打开用量页前最后一次检查什么](230-hostsession.md) ← [全书目录](README.md) → [232 同名模型的第二行能覆盖第一行吗](232-firstrow.md)
