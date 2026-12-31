# 105 上一秒发满了，谁能拿到下个名额

模型找到了便宜的铅笔，又要比较几家店的发货时间。假设每秒最多发两次查询。第一次在 0 毫秒发出，第二次在 20 毫秒发出。两次都在 50 毫秒之前返回。80 毫秒时第三个查询能不能发？

还不能。这里限制的是过去一秒的发送次数。第 81 章的作业名额是另一种约束，作业一旦结束就可以让出位置。把两者都实现成同一个信号量，会让响应快的服务收到一串超额请求。

## 第一步　只记录真正发出的时刻

在 `go` 目录运行

```sh
go run ./cmd/learn 105
go test -v ./_work -run '^Test105'
```

在 `_work/105_webslot.go` 补全 `RequestSlot`。先读[用例](../go/learn/105_webslot_test.go)，再对照[参考实现](../go/learn/105_webslot.go)。

先让 `starts` 等于 `[0, 20]`。纯函数接收一个整数时钟。它不会真的睡眠，会告诉调用者应当立即发送、再等多少毫秒，或者已经撤销。

| 当前时刻 | 仍在计数的起点 | 这一步的结果 |
| --- | --- | --- |
| 80 | 0、20 | 等 921 毫秒 |
| 1000 | 0、20 | 再等 1 毫秒 |
| 1001 | 20 | 发出并记下 1001 |
| 1300，沿用最初的输入 | 无 | 发出并记下 1300 |

仔细看等号。原版清除的是严格早于 `now - 1000` 的起点。最早那次在 1000 时仍然计数。按毫秒演示，能走的第一刻是 `0 + 1001`。再试试在 80 毫秒取消。此时第三个查询没有被发送，列表里不应该多一条记录。

## 第二步　从演算变成线程安全的实现

在 [Go 的 reserve](../go/internal/web/provider.go) 里，多个会话共用一个服务对象。先拿锁，取一次 `time.Now`，清掉过期记录，检查容量。有位置时在同一把锁内追加起点再解锁。这样两个同时醒来的调用不能拿走同一个名额。

没有位置时，算出差值就解锁。持锁等待会让其他调用被一道堵住。用定时器与 `ctx.Done()` 竞争，醒来后重新检查条件。对照 [TS 的 ProviderClient](../ts/web-http.ts)，在一次同步执行片段里完成检查和登记，只有等待才让出控制权。

## 原版 DSH 把窗口放在哪里

[`dispatchDeepSeekWeb`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-deepseek-api/src/search.ts#L98-L112) 通过发送前的回调接入 [`waitForRequestSlot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-deepseek-api/src/search.ts#L119-L134)。这个窗口属于专用搜索服务。直接读取网页、原生模型搜索各走自己的传输。[`abortableDelay`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/web-deepseek-api/src/search.ts#L136-L155) 在撤销时清掉定时器，再由外层检查信号。回到 [`runSearchQueries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web/tool-web/src/search.ts#L267-L293) 看为什么一个失败会唤醒同批还没拿到名额的任务。

## 进阶实作　撤销等待时不预扣名额

```sh
go run ./cmd/learn -deep 105
go test -overlay=./_deep105/overlay.json -v ./internal/web -run '^TestDeep105'
```

在 `_deep105/provider.go` 重建 [`reserve`](../go/internal/web/provider.go)，用[进阶测试](../go/internal/web/deep105_test.go)检查。

进阶题用虚拟时钟。让两个名额先占满，第三个调用阻塞，撤销它，再让第四个调用到来。第三个不应发送，第四个等待到第 1001 毫秒就能继续。最后运行 `go test -race -count=20 ./internal/web`。它能检查这些并发路径上的数据竞争，不能代替上游服务的实际限额验证。

## 把八章连起来

回到仓库根目录，运行下面的命令。先从本地网页读价签，再看恢复会话时记录的请求路径。

```sh
npm run build
node --test --test-name-pattern='SDK web ' tests/contract.mjs
```

[共享场景](../tests/sdk-web.mjs)使用回环站点和合成模型。默认覆盖 Go 和 TS。加上[原版运行方法](../docs/original-dsh.md#网页搜索与抓取的三方对照)后，三种实现可以互相接手。恢复前只请求一次价目表，恢复后只发出新查询，旧结果直接进入下一步上下文。

[104 模型看到的摘要，为什么和界面不同](104-webquote.md) ← [全书目录](README.md) → [106 哪条消息有资格给会话起名](106-firstprompt.md)
