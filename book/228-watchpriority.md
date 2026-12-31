# 228 界面没来得及读的事件去了哪里

## 一个慢窗口漏掉了两次刷新

假设窗口在渲染上次的资料更新。另一边先发生一次普通刷新，然后更换授权，最后再发生一次普通刷新。等窗口终于可以读下一条消息，如果只保留最后一个事件，它就不知道授权已经变过。

把问题分成两个消费者。界面需要最新状态，知道该刷新一次就够。提示用户登录过期的消费者需要知道发生过几次，合并之后就会少报。把所有消息都放进同一根容量为一的通道，会强迫两种需求共用一种丢弃规则。

在 `go` 目录运行

```sh
go run ./cmd/learn 228
go test -v ./_work -run '^Test228'
```

在 `_work/228_watchpriority.go` 补全 `PendingRefresh`。先读[用例](../go/learn/228_watchpriority_test.go)，再对照[参考实现](../go/learn/228_watchpriority.go)。

## 把唤醒和待交付内容分开

设置 `pending` 为凭据变化，再送来一个普通快照。练习刚开始直接返回新值，重要信息会消失。修复时按顺序处理。

1. 身份变化先检查订阅范围。普通界面忽略这类单独变化，宿主可以选择接收并转成刷新。
2. 凭据变化能覆盖普通刷新。已有凭据变化时，普通刷新不能反过来覆盖它。
3. 真正交付时再读状态。多次唤醒只需要占用一个通知槽位，消费者最后一次读到的是现在的快照。

## 进阶实作　给慢订阅者保留关键变化

```sh
go run ./cmd/learn -deep 228
go test -overlay=./_deep228/overlay.json -v ./internal/account -run '^TestDeep228'
```

在 `_deep228/watch.go` 重建 [`changed`](../go/internal/account/watch.go)，用[进阶测试](../go/internal/account/deep228_test.go)检查。

打开 [Go 的 observe](../go/internal/account/watch.go)。读者慢的时候，写入方只更新待交付内容，再尝试往容量一的通道放入信号。已经有信号就直接返回。对于过期事件，额外的计数器在每次到来时累加，交付时逐次扣减。试把非阻塞发送换成无条件发送，第二次变更可能会把生产者堵住，进而拖住拥有同一把锁的操作。

[TypeScript 的 watch](../ts/account.ts) 在异步读取前保存生命周期，读取后检查它有没有过期。Go 在同一把锁内生成快照，交给读者之前释放锁，让读者能安全地发起新的查询。

## 原版 DSH 怎样区分这两种订阅

[`watchExpiry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L628-L644) 保留待交付次数。[`observeUpdates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L666-L677) 只有一个待取的更新类型。找到 [`getState`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L680-L692) 附近的重新检查，思考异步读取一份正在被替换的资料会发生什么。共用测试让订阅者从首次登录之前等到提交之后，下一次读取仍能看见凭据变化。

[227 旧请求被拒绝为什么不能踢掉新登录](227-grantturn.md) ← [全书目录](README.md) → [229 按下退出后还要等网络吗](229-revokebackoff.md)
