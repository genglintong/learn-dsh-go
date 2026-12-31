# 230 打开用量页前最后一次检查什么

## 用量页拿到访问对象之后，用户退出了

把前面几章连起来。店员登录成功，界面准备打开用量页。它请求了访问对象，随后用户退出。排队的 HTTP 请求过了一会儿才真正发出。这时只要对象还在内存里就能用吗？

把展示数据和发请求的能力分开。页面可以知道用量页在哪里，账号信息留给宿主处理。访问对象要在真正设置请求头之前再检查一次。这样，排队时间再长也不能让旧页面继续代表已经退出的用户。

在 `go` 目录运行

```sh
go run ./cmd/learn 230
go test -v ./_work -run '^Test230'
```

在 `_work/230_hostsession.go` 补全 `HostDelivery`。先读[用例](../go/learn/230_hostsession_test.go)，再对照[参考实现](../go/learn/230_hostsession.go)。

## 先判断能否交付，再修改请求

1. 阅读器用 `shop` 代替已经验证的来源。先检查这份登录的生命周期。若已经退出，其他条件即使都对也不能继续。
2. 对照原来源与请求 URL 的实际来源。协议、主机和显式非默认端口都会影响比较。把目标改成另一台服务，不能附带原来的授权。
3. Go 的 `http.Request` 还有一个单独的 `Host` 字段。只改这个字段，地址栏看上去仍然相同。若它非空并且与 URL 主机不一致，拒绝整个操作。

## 进阶实作　在交付前核对当前目标和存活期

```sh
go run ./cmd/learn -deep 230
go test -overlay=./_deep230/overlay.json -v ./internal/account -run '^TestDeep230'
```

在 `_deep230/identity.go` 重建 [`Apply`](../go/internal/account/identity.go)，用[进阶测试](../go/internal/account/deep230_test.go)检查。

阅读 [Go 的 GetPlatformSession](../go/internal/account/identity.go)，它只在当前登录下取资料里已经确认的身份。用于校验的来源保存在私有字段里。试着把它改成可写字段，调用者就有机会同时改校验依据和实际目标。回到 `Apply`，所有检查都要先于第一行设置请求头的代码。

```sh
go test -race ./internal/account -run '^Test(Deep230Session|PlatformSessionOriginIsImmutable|AccountIsOpaque|BrowserGrant)$'
```

检查输出中是否只有测试名、阶段与状态。没有个人资料也能验证正常交付、主机改写和过期拒绝。[TypeScript 对照](../ts/account.ts) 用闭包持有当前快照，访问对象的内部字段不参与普通 JSON 枚举。

## 回到原版 DSH 看清最后一层

[`getPlatformSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L424-L435) 提供宿主内部所需的部署资料，[`readCurrentGrant`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L438-L447) 核对当前记录与签发来源。[`invalidateDetails`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L718-L723) 处理记录变化，取消原有读取。课程把原版交给可信宿主的部分数据改成受限的交付方法，进一步限制误打印和错误目标。这里验证的是宿主服务及本地回环操作，真实账号网站和桌面内嵌页面仍需另行验证。

[229 按下退出后还要等网络吗](229-revokebackoff.md) ← [全书目录](README.md) → [231 问价格之前去哪里找模型](231-listingpath.md)
