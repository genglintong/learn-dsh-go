# 226 一条坏通知会拖垮整个列表吗

## 服务比客户端先升级了

通知列表里有三条消息。一条缺少时间，一条只提供前往账号页和关闭按钮，第三条带着新版本才认识的跳转动作。旧客户端该丢掉整个列表，还是直接把三条都交给界面？

先分清错误的范围。轮询间隔和条目数组属于整批数据，没有它们就无法安全安排下一次读取。动作结构只属于其中一条。这一条不认识，其他两条仍然可以各自判断。

在 `go` 目录运行

```sh
go run ./cmd/learn 226
go test -v ./_work -run '^Test226'
```

在 `_work/226_noticeroute.go` 补全 `NoticeAction`。先读[用例](../go/learn/226_noticeroute_test.go)，再对照[参考实现](../go/learn/226_noticeroute.go)。

## 按钮只有两种可执行含义

把练习临时改成只判断 `style`。切到未知跳转，漂亮的主按钮也能把一个未知意图送到执行层。接下来做三件事。

1. 限制样式为主要或次要按钮。这个字段描述外观，不能决定执行权限。
2. 关闭动作单独通过。应用内路由则必须指定账号页。相同的路由类型配上其他名字仍然要拒绝。
3. 让调用方跳过包含未知动作的整条通知。这里不替服务改写动作和正文，避免一条需要确认的通知变得无法操作。

## 进阶实作　把平台通知转换成允许的动作

```sh
go run ./cmd/learn -deep 226
go test -overlay=./_deep226/overlay.json -v ./internal/account -run '^TestDeep226'
```

在 `_deep226/details.go` 重建 [`parseNotice`](../go/internal/account/details.go)，用[进阶测试](../go/internal/account/deep226_test.go)检查。

[Go 的 GetNotifications](../go/internal/account/details.go) 先确认轮询间隔大于零并且不会超过定时器范围，再将原始数组逐项交给 `parseNotice`。换成单条内容接口，除了结构还要检查返回编号。把请求参数设为含空格、加号和问号的测试值，观察 [共享实验](../tests/account-scenario.mjs) 中本地服务解码后能否得到原值。

最后注意回报接口。`acked` 必须是布尔字段。原版的服务方法返回这次操作是否在当前登录存活期间完成。测试故意返回合法的 `false`，用来区分这两件事。

## 原版 DSH 把错误挡在哪一层

[`action`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/notifications.ts#L6-L19) 限定可执行的目标。[`readNotifications`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/notifications.ts#L53-L67) 在整批校验后逐个尝试解析，无法支持的条目不阻塞其他条目。[`readNotificationContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/notifications.ts#L78-L83) 则把编号不匹配视为整次请求失败。[TypeScript 对照](../ts/account-details.ts) 可以直接沿 `notifications` 和 `notice` 看见批次与单条的分界。

[225 余额多出来的小数位去哪了](225-exactwallet.md) ← [全书目录](README.md) → [227 旧请求被拒绝为什么不能踢掉新登录](227-grantturn.md)
