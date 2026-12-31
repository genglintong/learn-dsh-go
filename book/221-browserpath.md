# 221 谁能指定浏览器打开的页面

## 服务返回的链接能直接打开吗

登录初始化已经收到响应。服务给出一个页面链接，宿主要把它交给界面打开。假设部署选的是 `shop.invalid`，链接却指向另一台服务。若客户端直接打开这个链接，配置里指定的服务边界就在这一步被绕开了。

更微妙的是，有的测试部署确实会收到指向上游域名的链接。它希望页面仍由测试部署处理，同时保留原来的查询参数。把两种情况放进同一个实验，才能看清重写开关究竟允许了什么。

在 `go` 目录运行

```sh
go run ./cmd/learn 221
go test -v ./_work -run '^Test221'
```

在 `_work/221_browserpath.go` 补全 `PageTarget`。先读[用例](../go/learn/221_browserpath_test.go)，再对照[参考实现](../go/learn/221_browserpath.go)。

## 先检查路径，再选择来源

1. 解析服务端给出的绝对地址。初始化只接受 `/dsh/authorize`。出现内嵌用户信息、片段或不同页面时停止。
2. 比较来源。相同就可以继续。来源不同要同时满足两个条件，宿主显式启用了重写，返回地址使用 HTTPS。
3. 输出用已配置的来源加验证过的路径和查询。试着直接返回 `given`。打开重写模式，测试会发现你仍把浏览器带到了原来的地址。

用阅读器对照来源不同和显式重写。前者拦截，后者的结果以 `https://shop.invalid` 开头，查询 `ui=1` 还在。再换成路径不同，即使开启重写，结果也应当是拦截。

## 进阶实作　在受控来源上重建授权页面

```sh
go run ./cmd/learn -deep 221
go test -overlay=./_deep221/overlay.json -v ./internal/account -run '^TestDeep221'
```

在 `_deep221/platform.go` 重建 [`browserURL`](../go/internal/account/platform.go)，用[进阶测试](../go/internal/account/deep221_test.go)检查。

进阶版把预期页面作为参数传入。找出 [Go 登录流程](../go/internal/account/login.go) 中两次调用 `browserURL` 的位置。初始化是 `authorize`，交换完成后是 `authorized`。第二个多了一个字母，前者请用户确认，后者表示交换已经结束。用字符串前缀比较会混淆两者。

## 原版 DSH 还在哪儿重验

[`browserUrl`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts#L45-L60) 封装共同校验，[`authorizeUrl`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L782-L791) 在进入等待阶段前检查一次，[`completionUrl`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L803-L809) 在提交前再检查一次。对照 [TypeScript 的 browser](../ts/account-platform.ts)，它在两处复用相同规则。把合法页面改成另一个路径，双端都应该在保存授权之前结束。

课程只在模拟服务里构造临时链接，读者实验显示的 `ui=1` 是固定业务参数。不要把真实浏览器确认链接粘进测试。

[220 初始化花掉的时间还能再用吗](220-smallerclock.md) ← [全书目录](README.md) → [222 第二个回调为什么返回 410](222-callbackgate.md)
