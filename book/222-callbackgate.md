# 222 第二个回调为什么返回 410

## 两个回调都已经抵达，谁能唤醒交换

上一章把浏览器送到了正确的等待页。现在浏览器要返回应用。第一次回调通过了校验，平台还没回完交换请求，浏览器又提交了一次。若每次收到 GET 都直接调用平台，一次确认就可能触发两次交换。

先理清两个临时值的分工。登录开始时客户端产生一段随机状态，回调带回来，用于识别它属于哪一次尝试。客户端还会保留一段独立的随机校验值。初始化只发它的摘要，交换时才提交原值。这样平台可以把交换与先前的初始化对应起来。练习只给出匹配结果和字段数量。

在 `go` 目录运行

```sh
go run ./cmd/learn 222
go test -v ./_work -run '^Test222'
```

在 `_work/222_callbackgate.go` 补全 `CallbackDecision`。先读[用例](../go/learn/222_callbackgate_test.go)，再对照[参考实现](../go/learn/222_callbackgate.go)。

## 在输入校验之后消耗名额

在阅读器先点已经领取。请求本身合法，名额已用，所以返回 410。再点重复字段，这次也设为已领取，却返回 400。原因在于字段重复已经让输入不再可信，不能把它解释成某个已识别的旧请求。

1. 先检查方法、字段数量和状态匹配。两个字段都必须恰好出现一次。直接用 `Get` 会隐藏重复项，应先检查完整切片的长度。
2. 合法请求才检查阶段与领取标志。返回零是函数内部的约定，表示可以往下走，浏览器还没有收到最终响应。
3. 把检查和标记放进同一临界区。标记完才唤醒交换任务，然后释放锁，等提交结果。锁内等待会让提交者拿不到更新状态的机会。

## 进阶实作　在同一临界区校验和领取回调

```sh
go run ./cmd/learn -deep 222
go test -overlay=./_deep222/overlay.json -v ./internal/account -run '^TestDeep222'
```

在 `_deep222/login.go` 重建 [`callbackStatus`](../go/internal/account/login.go)，用[进阶测试](../go/internal/account/deep222_test.go)检查。

运行第 219 章的 `TestBrowserGrant`，在 [回调处理器](../go/internal/account/login.go) 找到 `subtle.ConstantTimeCompare`、`claimed` 和 `done`。[TypeScript 对照](../ts/account.ts) 同样在第一次异步等待前设置领取标记。共享实验刻意让平台推迟第一次交换的应答，这时重放原请求必须得到 410。

## 原版 DSH 的三道判断

[`receivedOrigin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L752-L760) 先把无关主机和路径交给其他处理器。[`validState`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L761-L768) 拒绝格式错误或状态不匹配的请求。[`callback`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L769-L774) 记录响应对象并唤醒交换流程。只有后续记录写入成功，第一次请求才得到 302。重复请求的 410 在这里特指第一次仍在处理的窗口，监听器移除后相同路径可能已经无人处理。

[221 谁能指定浏览器打开的页面](221-browserpath.md) ← [全书目录](README.md) → [223 第二次登录怎样认出这台设备](223-devicecycle.md)
