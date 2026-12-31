# 241 为什么慢响应不能覆盖新账号的目录

上一章取消了读者的等待。如果真正的网络请求没有马上停呢？让 A 先发起读取，临时挡住它的响应。换账号后，B 先拿到新目录。这时再放开 A。最后留在界面上的应该是 B，哪怕 A 的 HTTP 请求成功了。

在 `go` 目录运行

```sh
go run ./cmd/learn 241
go test -v ./_work -run '^Test241'
```

在 `_work/241_latecatalog.go` 补全 `CommitListing`。先读[用例](../go/learn/241_latecatalog_test.go)，再对照[参考实现](../go/learn/241_latecatalog.go)。

## 用代次记录结果属于谁

在基础题中，让 A 记住自己启动时的数字 1，当前活动代次已经是 2。先只凭成功标记写回，观察结果退回到 A。补上代次检查后再验证普通断网。相同代次下刷新失败，应保留 B。新请求返回 C 且属于当前代次时才替换。

| 返回内容 | 请求代次 | 活动代次 | 发布结果 |
| --- | --- | --- | --- |
| A 成功 | 1 | 2 | 保留 B |
| 网络失败 | 2 | 2 | 保留 B |
| C 成功 | 2 | 2 | 更新为 C |

## 进阶实作　在提交结果时再核对代次

```sh
go run ./cmd/learn -deep 241
go test -overlay=./_deep241/overlay.json -v ./internal/discovery -run '^TestDeep241'
```

在 `_deep241/cache.go` 重建 [`startLocked`](../go/internal/discovery/cache.go)，用[进阶测试](../go/internal/discovery/deep241_test.go)检查。

进阶测试用两个通道控制先后，旧加载器故意忽略取消。新加载器完成后才释放旧的，避免依赖某台机器的网络速度。在写入锁内检查请求代次和关闭状态，决定是否替换。通知回调要在解锁之后调用，否则读者在回调里取当前目录会等到自己。

另一个实际故障藏在空闲时。计时刷新发现凭据消失，清空目录时自己就推进了代次。若看到代次变化一律直接返回，界面收不到“已经退出”。运行 `go test ./internal/discovery -run '^TestRefresh/idle$'`，对照 [Go 的 scheduleLocked](../go/internal/discovery/cache.go) 找出单独计算 `lost` 的原因。

## 原版 DSH 的后台路径

[`start`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L126-L157) 负责结果归属与连续失败期间的告警，[`schedule`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L168-L179) 计算下次检查时间，[`refresh`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing-cache.ts#L181-L201) 重新取当前配置。再读 [TypeScript 的刷新器](../ts/model-listing-cache.ts)。只让最新结果生效和通知旧结果失效是两件事，漏掉后者也会显示错误的目录。

[240 第一次等待与第二次刷新有什么区别](240-listwait.md) ← [全书目录](README.md) → [242 网络超时与缓存过期为什么要分开](242-accountoptions.md)
