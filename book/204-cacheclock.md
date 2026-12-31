# 204 一连来了十条消息，何时才写盘

## 连续输入会让计时器永远等下去吗

把间隔设为 5 秒，门槛设为 3 条。第 10 秒有一条目录变化，第 14 秒又来一条。如果每次都重置计时器，第一次变更要等到第 19 秒。若一直有新变化且门槛很高，列表就会长期落后。

在 `go` 目录运行

```sh
go run ./cmd/learn 204
go test -v ./_work -run '^Test204'
```

在 `_work/204_cacheclock.go` 补全 `NextFlush`。先读[用例](../go/learn/204_cacheclock_test.go)，再对照[参考实现](../go/learn/204_cacheclock.go)。

第一次未保存的事件负责启动定时器。本批的到期时刻固定在第 15 秒。改成第 14 秒刚好达到三条，或第 14 秒回合结束，这次可以提前保存。计时器回调若到第 17 秒才实际运行，也不能假装它两秒前已经写完。

## 先问日志是否已经提交

对照 [Go 的追加路径](../go/cmd/dsh/sdk_timeline.go) 与 [TS 的时间线](../ts/sdk-timeline.ts)。先追加日志，确认提交，再把事件转换成文件用的编号交给流。缓存落后时可以再读日志。如果提前写出还没提交的数值，掉电后用户就可能看到从未成功的操作。

## 进阶实作　让刷盘跟上已经提交的事件

```sh
go run ./cmd/learn -deep 204
go test -overlay=./_deep204/overlay.json -v ./internal/projection -run '^TestDeep204'
```

在 `_deep204/stream.go` 重建 [`Observe`](../go/internal/projection/stream.go)，用[进阶测试](../go/internal/projection/deep204_test.go)检查。

[进阶测试](../go/internal/projection/deep204_test.go) 通过 Go 的 `testing/synctest` 推进虚拟时间。前两条事件相隔 600 毫秒，再走 410 毫秒就已经写到了第二条。下批靠计数触发，随后一条靠回合结束触发。最后故意漏一个编号，要求流停止写入。这个测试不用真的等一秒。

## 原版 DSH 刷新的五个机会

[`installWritePath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L312-L341) 接受创建、累计条数、定时和回合结束，释放会话也会再尝试一次。[`write`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L257-L273) 先取得状态副本，对仍在管理的会话等待日志刷新，再写入检查点。[`markClean`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L379-L387) 清理旧定时器和计数。[`flushSoft`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L370-L376) 允许缓存失败后会话继续。

[TS 的 ProjectionStream](../ts/projection-cache.ts) 排队保存独立副本。Go 在流锁下顺序保存，慢盘可能延长追加耗时。两端都可以通过[样例配置](../examples/cache.patch.yml)启用，正常教学默认不落这份副本。原版基础配置使用 200 条或 5000 毫秒。实际 SDK 验收还会故意把文件位置变成目录，验证去掉缓存配置后能从日志继续第二次提问。

[203 提示只改一段，重开后怎么接上](203-sectionstate.md) ← [全书目录](README.md) → [205 一笔请求里为什么有两种名字](205-slotname.md)
