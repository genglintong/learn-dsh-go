# 98 有两个网页服务，谁接这次请求

第 97 章里，铅笔店的 MCP 服务已经能算出总价。今天多了一个问题。**网页上写的单价，和店里登记的 7 元一致吗？**

先把“上网查查”拆成两种输入。用户发来一条商品链接时，模型可以请求 `web_fetch`。用户只知道品牌，想找官网和另一家店的报价时，模型可以请求 `web_search`。工具名描述要做的事，负责完成这件事的模块叫提供方，原版写作 provider。同一个工具可以有多个提供方。

## 第一步　在纸上推断请求会去哪里

装入两个可以抓取网页的服务。`http` 直接访问目标站，`api` 把网址交给一个单独的抓取服务。后者也能看到用户给的网址。要是配置写错，随手换一条路线可能把本来只给商店看的地址交给别人。

| 明确指定 | 当前偏好 | 已就绪 | 预期 |
| --- | --- | --- | --- |
| api | http | http、api | api |
| old | http | http、api | 指定的服务缺失 |
| 空 | http | http、api | http |
| 空 | 空 | http、api | 选择有歧义 |
| 空 | api | http | http |

在 `go` 目录运行

```sh
go run ./cmd/learn 98
go test -v ./_work -run '^Test98'
```

在 `_work/98_webroute.go` 补全 `ChooseWeb`。先读[用例](../go/learn/98_webroute_test.go)，再对照[参考实现](../go/learn/98_webroute.go)。

第一版只返回 `preferred`。先运行第二行，观察怎么把写错的配置悄悄变成了一次请求。把第一条判断写成“只要指定非空，就在这个分支里结束”。接下来查偏好，最后数剩余候选。练习用感叹号开头的字符串表示失败，实际调用用带错误码的结构。

## 第二步　把选择放到工具执行之前

读[抓取示例](../examples/web.patch.yml)。`web` 管路由，`web-fetch-http` 提供实际传输，`tool-web` 决定模型能否看见入口。把所有插件名字写到一个数组里，还没有说明一条请求应该由谁接手。

沿 [Service.Registry](../go/internal/web/web.go) 看。构造目录时只发布工具定义。模型真的请求抓取后才进 `resolve`，通过以后才进 `get`。在 [TS 的 WebService](../ts/web.ts) 从 `tools` 顺着 `resolve` 读同一个顺序。课程额外要求宿主明确允许访问的站点，本章不用给任何站点授权。

## 原版 DSH 怎样处理没有偏好的情况

从 [`selectSearchProvider`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web/src/index.ts#L229-L239) 看模型路线怎样影响搜索，再读 [`selectFetchProvider`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web/src/index.ts#L266-L273)。抓取没有那条偏好。这就解释了为什么两个搜索服务能自动分出先后，两个可用的抓取服务却可能需要人选。

[`resolveProvider`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web/src/index.ts#L305-L329) 还区分“没有注册”和“注册了但当前不可用”。练习先把可用候选作为参数。再看 [`selectedProviderReady`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web/src/index.ts#L296-L302)，选择服务时遇到的异常不一定会把工具藏起来。原版允许实际调用把配置故障说清楚。课程复现了找不到指定服务的路径，登录态变化仍需单独验证。

## 进阶实作　只允许一个服务接手

```sh
go run ./cmd/learn -deep 98
go test -overlay=./_deep98/overlay.json -v ./internal/web -run '^TestDeep98'
```

在 `_deep98/web.go` 重建 [`chooseProvider`](../go/internal/web/web.go)，用[进阶测试](../go/internal/web/deep98_test.go)检查。

给一个不存在的名字和一个正常偏好。预期拿不到提供方，错误码为 `WEB_PROVIDER_CONFIGURED_MISSING`。删掉指定名字后再运行，才应该得到偏好服务。保留这条测试，下一章会把“服务能用”和“这个网址能去”继续拆开。

[97 服务过期了，这次调用能再发吗](97-reconnect.md) ← [全书目录](README.md) → [99 跟着跳转之前，先比较哪三个字段](99-webhop.md)
