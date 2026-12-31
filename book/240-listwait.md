# 240 第一次等待与第二次刷新有什么区别

点开模型选择器时，加载需要两秒。两个窗口同时打开，要发两个请求吗？十分钟后用户重新点开，必须再等两秒吗？回答之前先问一个更具体的问题，当前手里有没有一份已经完成过读取的结果。

在 `go` 目录运行

```sh
go run ./cmd/learn 240
go test -v ./_work -run '^Test240'
```

在 `_work/240_listwait.go` 补全 `ListingAction`。先读[用例](../go/learn/240_listwait_test.go)，再对照[参考实现](../go/learn/240_listwait.go)。

## 用一条时间线拆开读操作

假设缓存寿命为 10，第一次在时刻 2 完成。先把时钟拨到 11，年龄为 9，直接读取。再拨到 12，年龄等于寿命。此时返回现有结果，后台启动更新。检查条件要用 `>=`，否则在边界上会错过一次刷新。

再回到启动前。没有授权的读者只得到空目录。有授权但尚未完成过第一次读取的读者没有旧结果可用，要等待。用 `settled` 记录“首轮是否结束”，因为一次失败也算结束。若用“列表是否为空”代替它，持续离线的用户每次点开都要重新等待。

## 进阶实作　让多个等待者共用一次加载

```sh
go run ./cmd/learn -deep 240
go test -overlay=./_deep240/overlay.json -v ./internal/discovery -run '^TestDeep240'
```

在 `_deep240/cache.go` 重建 [`View`](../go/internal/discovery/cache.go)，用[进阶测试](../go/internal/discovery/deep240_test.go)检查。

在 [Go 并发测试](../go/internal/discovery/cache_test.go) 找 `lifetime`。两个等待者共用一个请求，其中一个取消，另一个还需要结果。真正加载的上下文要属于缓存本身，等待者用 `select` 在自己的上下文和共享的完成通知之间选择。返回给两个读者的值还要隔离。尝试修改第一次取得的模型编号，第二次仍应该读到原值。

```sh
go test -race -count=20 ./internal/discovery -run '^TestRefresh/lifetime$'
```

## 原版 DSH 如何共用一次工作

[`abandonable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L37-L47) 只让当前等待者离开，[`view`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L83-L96) 决定要不要等，[`start`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L126-L139) 检查正在进行的任务。对照 [TypeScript 的 ModelListingCache](../ts/model-listing-cache.ts)，把 Promise 对应到 Go 的完成通道。释放锁之后再等，才能让完成回调拿到锁并发布结果。

[239 切换账号后为什么不能复用旧目录](239-listscope.md) ← [全书目录](README.md) → [241 为什么慢响应不能覆盖新账号的目录](241-latecatalog.md)
