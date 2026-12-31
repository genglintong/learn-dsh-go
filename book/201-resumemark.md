# 201 重开后没有新提问，进度为何加一

## 同一套代码为什么少了一条

原版写完第一轮，缓存中最后的回合结束在第 12 号。关掉它，在测试临时目录里把单独的缓存文件换成一段不完整的 JSON，保留原始会话日志。启动另一个进程，只恢复，不再提问。先想想它的缓存应该停在 12 还是 13。

[三方重建测试](../tests/sdk-projection-cache.mjs)最初比较了 14 个单元的值，Go 和 TS 都能复算出来。加入原版自己重开自己的对照，却发现所有单元都前进了一条。查看新增事件的类型才发现，恢复过程本身会留下一个空的 `session/end-seed` 标记。

在 `go` 目录运行

```sh
go run ./cmd/learn 201
go test -v ./_work -run '^Test201'
```

在 `_work/201_resumemark.go` 补全 `CreatedThrough`。先读[用例](../go/learn/201_resumemark_test.go)，再对照[参考实现](../go/learn/201_resumemark.go)。

## 画出四个时点

1. 先得到已经校验过的日志，最后序号为 12。
2. 若有中断要修复，先把修复事件写进日志。本例没有修复。
3. 对普通恢复，末尾还没有结束标记，就追加一个空标记。此时末尾为 13。
4. 让负责写缓存的组件看到已经准备好的会话。没有后续输入也应能读到 13。

再连续打开一次。尾部仍是同一个标记，没有额外修复，就不会再追加。将修复数改成 2，原来的标记后面多了新事件，最后仍要收口。

## 原版 DSH 在创建前做了什么

构造器里的 [`firstLiveSeq`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L409-L432) 记录已有日志和新活动的分界，接着按种子类型补上必要标记。[`announce`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L1033-L1047) 在进入会话存储后通知各组件。缓存监听 [`session/created`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L332-L341)，即刻尝试写入。

## 进阶实作　让创建时的缓存包含修复

```sh
go run ./cmd/learn -deep 201
go test -overlay=./_deep201/overlay.json -v ./cmd/dsh -run '^TestDeep201'
```

在 `_deep201/sdk_projection_cache.go` 重建 [`cacheCreated`](../go/cmd/dsh/sdk_projection_cache.go)，用[进阶测试](../go/cmd/dsh/deep201_test.go)检查。

旧版课程在修复前就挂接缓存，虽然后续已经提交标记，计时器还没刷新。现在 [Go 恢复入口](../go/cmd/dsh/sdk_recover.go) 先暂存新提交的事件，拼到原有前缀末尾再交给缓存。[TS 的启动流程](../ts/sdk.ts) 和 [时间线](../ts/sdk-timeline.ts) 同样处理。验收会从日志读出标记，再要求所有缓存行的位置与内容都正确。

[200 分支再分支，哪一条划出本代起点](200-lastseed.md) ← [全书目录](README.md) → [202 重开后再报一次用量，账单加多少](202-retrybill.md)
