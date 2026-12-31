# 219 连续点两次登录会发生什么

## 两个窗口都想发起登录

想象第一轮已经打开浏览器。用户没找到页签，又点了一次登录。如果第二次点击把第一轮的回调状态覆盖掉，刚刚完成的确认就会莫名其妙失效。解决办法从状态归属开始。窗口可以有多个，同一账号正在执行的登录尝试由宿主统一持有。

在 `go` 目录运行

```sh
go run ./cmd/learn 219
go test -v ./_work -run '^Test219'
```

在 `_work/219_onebrowser.go` 补全 `LoginAction`。先读[用例](../go/learn/219_onebrowser_test.go)，再对照[参考实现](../go/learn/219_onebrowser.go)。

## 画一条有入口也有出口的状态线

从四个连续阶段画起。`initializing` 正在初始化，`waiting-browser` 等用户操作，`exchanging` 正在交换，`committing` 正在写入。第二次点击落在任一阶段都返回 `join`，表示复用当前尝试。若已经成功、失败、取消或过期，则可以创建新一轮。

先把 `committing` 故意归为已结束。切到阅读器的正在提交。此时写入可能还没有完成，新的尝试却会认为自己拿到了名额。修复只要把提交也列入占用阶段，真正的并发实现还要保证检查和创建之间没有空隙。

## 进阶实作　实现登录尝试的占用条件

```sh
go run ./cmd/learn -deep 219
go test -overlay=./_deep219/overlay.json -v ./internal/account -run '^TestDeep219'
```

在 `_deep219/login.go` 重建 [`active`](../go/internal/account/login.go)，用[进阶测试](../go/internal/account/deep219_test.go)检查。

在 [Go 的 StartSignIn](../go/internal/account/login.go) 里依次找生命周期锁、当前尝试和新建的后台任务。接着读 `cancelActive`。取消请求带有尝试的编号，旧窗口发给旧尝试的取消不会影响当前轮。进入提交之后，取消方只能等最终结果。

```sh
go test -count=1 -v ./internal/account -run '^TestBrowserGrant/(withdraw|commit)$'
```

看两行 `phase`。交换时取消得到 `cancelled`，浏览器得到 204。写入过程中取消仍会得到 `succeeded` 和 302。两条测试通过通道控制时序，不需要调整等待秒数。

## 原版 DSH 怎样处理并发入口

顺着 [`startSignIn`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L507-L518) 找第一道阶段检查。再看 [`attempt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L519-L529)，等待上一轮清理后还要确认当前尝试有没有被别人换掉。最后读 [`cancelSignIn`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L561-L570)，注意提交阶段的分支。[TypeScript 对照](../ts/account.ts) 用串行队列安排生命周期操作，Go 用锁把检查和切换连起来。用户操作在这两端都能共享一次进行中的尝试。

[218 为什么网络成功仍可能登录失败](218-replylayers.md) ← [全书目录](README.md) → [220 初始化花掉的时间还能再用吗](220-smallerclock.md)
