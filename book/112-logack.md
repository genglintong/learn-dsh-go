# 112 旧请求最后回来，进度会倒退吗

现在给同一个会话安排两条并发请求。主回答很快，模型标题很慢。它们都带有日志。新一轮主回答返回以后，旧标题才到。假如直接把“最后一张回执上的数字”当作进度，会发生什么？

## 先把三个位置画开

`afterSeq` 表示上次已确认到哪里。`throughSeq` 是这批实际包含的最后一条。回执自己还是一条新事件，也有独立的 `seq`。

| 到达顺序 | 回执自身序号 | 确认至 | 读取后的进度 | 下次从哪里开始 |
| --- | --- | --- | --- | --- |
| 尚未收到 | 无 | 无 | -1 | 0 |
| 第一轮回答 | 10 | 9 | 9 | 10 |
| 第二轮回答 | 19 | 18 | 18 | 19 |
| 迟到的旧请求 | 20 | 9 | 18 | 19 |

在 `go` 目录运行

```sh
go run ./cmd/learn 112
go test -v ./_work -run '^Test112'
```

在 `_work/112_logack.go` 补全 `ConfirmedLog`。先读[用例](../go/learn/112_logack_test.go)，再对照[参考实现](../go/learn/112_logack.go)。

先把 `through = max(through, ack.Through)` 暂时写成直接赋值，看看第三步。改回取最大值以后，再把一张序号更大的子会话回执放进来。先按会话和格式过滤才能取最大值。练习把不可能的未来值忽略，运行时发现损坏则停止追加上传数据，避免错误承认一个缺口。

## 服务端收到数据和模型回答完成是两个时刻

在原版 DSH 的 [`extensions.accept`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/adapter.ts#L164-L179) 观察顺序。HTTP 400 不写回执。HTTP 200 后即使回答流损坏，服务端仍已接收请求，回执要保留。转到 [`throughSeq`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L261-L271) 看回调捕获的是哪一个数字。用此刻的日志末尾会误认发送期间新来的消息。

重启后靠 [`acceptedThrough`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L153-L187) 重新折叠。原版缓存已扫描的位置，课程 [Go](../go/internal/delivery/log.go) 和 [TypeScript](../ts/sdk-delivery.ts) 直接保留未确认前缀之后的事件。回执本身也会进入下一次请求。收到了 HTTP 成功状态却还没来得及把回执落盘就崩溃，重开时仍可能重复发送。

## 进阶实作　把回执折回待发集合

```sh
go run ./cmd/learn -deep 112
go test -overlay=./_deep112/overlay.json -v ./internal/delivery -run '^TestDeep112'
```

在 `_deep112/log.go` 重建 [`Observe`](../go/internal/delivery/log.go)，用[进阶测试](../go/internal/delivery/deep112_test.go)检查。

在仓库根目录运行[交接和并发实验](../tests/sdk-delivery.mjs)。

```sh
npm run build
node --test --test-name-pattern='SDK delivery ' tests/contract.mjs
```

找 `overlapping first-prompt` 的 `release()`。它等第二轮先写入回执，才允许辅助请求返回。按顺序对照三张回执，再看下一次的起点。表格里的数字是推演，实际测试使用从请求读取的序号。另找 `resumes after`，它还检查关机之后读回的创建时间没有漂移。

[111 字节上限为什么会在第十条出错](111-logbatch.md) ← [全书目录](README.md) → [113 怎样列清插件又不暴露安装路径](113-packages.md)
