# 220 初始化花掉的时间还能再用吗

## 先从九百毫秒里扣掉初始化

小店助手给一次实验登录留了 900 毫秒。第一个 HTTP 请求花掉 400 毫秒，响应说接下来 1200 毫秒内可以确认。这个时候若重新启动一个 1200 毫秒的定时器，用户能在开始后的第 1600 毫秒才被判过期。原先说好的 900 毫秒就没有约束力了。

在 `go` 目录运行

```sh
go run ./cmd/learn 220
go test -v ./_work -run '^Test220'
```

在 `_work/220_smallerclock.go` 补全 `LoginWindow`。先读[用例](../go/learn/220_smallerclock_test.go)，再对照[参考实现](../go/learn/220_smallerclock.go)。

## 两条时钟用同一个起点

画一条从 0 到 1600 的轴。宿主截止点在 900，平台截止点在 400 加 1200 的位置。拿较早的点减去当前时间，得到 500。切到平台较早，把 1200 换成 50，结果变成 50。第三个选项让初始化花掉 901 毫秒，平台再给多长时间也不能让本次尝试复活。

动手时先算 `remaining`。对已经越过截止线的情况返回零。再在两个正时长中选小的那一个。到这里你能解释为何 `min(limit, offered)` 会算错，两个值对应的起点不同。

## 进阶实作　合并两条绝对截止线

```sh
go run ./cmd/learn -deep 220
go test -overlay=./_deep220/overlay.json -v ./internal/account -run '^TestDeep220'
```

在 `_deep220/login.go` 重建 [`loginDeadline`](../go/internal/account/login.go)，用[进阶测试](../go/internal/account/deep220_test.go)检查。

真正的服务用 `time.Time` 表达两个时刻，平台给出的有效期却是用秒表示的浮点数。先比较剩余秒数，再把较短的有效期乘上 `time.Second`。这能处理 `0.125` 秒，也能让异常巨大的数值在转换为整数时长之前就被排除。测试里的 `1e30` 不应把时钟转到过去。

沿着 [Go 的 run](../go/internal/account/login.go) 看初始化时的截止上下文和后面更窄的上下文。[TypeScript 的交换过程](../ts/account.ts) 保存绝对时刻，重新计算余量。两端都还要在写入记录之前检查一次实际时间，定时器回调有可能尚未得到调度。

## 原版 DSH 从何时开始计时

先读 [`attemptTimeout`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L741-L750)，宿主定时器先于初始化请求启动。接着读 [`expiresAt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L785-L791)，平台只能缩短窗口。最后读 [`deadline`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L807-L817)，交换结果在截止前到达才会进入提交阶段。写入阶段另有自己的完成规则，可以回看上一章的提交实验。

[219 连续点两次登录会发生什么](219-onebrowser.md) ← [全书目录](README.md) → [221 谁能指定浏览器打开的页面](221-browserpath.md)
