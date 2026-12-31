# 216 浏览器返回时要找哪个端口

## 浏览器离开应用后怎么回来

小店助手启动了一个本地 HTTP 服务。浏览器去登录平台完成确认，平台再让它回到这台机器。假设电脑上开着两个课程窗口。一个监听 9100，一个监听 9101。只知道它们都在 `localhost`，能决定这次确认属于哪个窗口吗？

先在阅读器选显式八十，再选没有端口。通用 URL 解析器可能把两者都理解成同一默认端口。登录服务还需要知道调用者有没有明确指定监听位置。这个信息在规范化之后可能已经消失了。

在 `go` 目录运行

```sh
go run ./cmd/learn 216
go test -v ./_work -run '^Test216'
```

在 `_work/216_returnport.go` 补全 `ReplyPort`。先读[用例](../go/learn/216_returnport_test.go)，再对照[参考实现](../go/learn/216_returnport.go)。

## 在原始输入和解析结果之间分工

先试着让空端口默认取 80。`Test216Port` 里的无端口样本会误过。把练习里的零当作没有合规端口，约定它不能用于发起登录。监听器绑定零时可以让操作系统分配空闲端口，分配完必须把真实端口传给调用方。

1. 限定回环 HTTP，主机只接受本地主机名、IPv4 回环和带方括号的 IPv6 回环。整串匹配能排除尾随的路径。
2. 正则只取出十进制数字。用 `strconv.ParseUint` 进行十六位无符号整数转换。65536 必须失败，前面有零的 0031 得到 31。
3. 试 `http://[::1]:9100/`。直接按冒号切分会破坏主机部分，阅读器应给出端口 9100。

## 进阶实作　保留明确填写的回调端口

```sh
go run ./cmd/learn -deep 216
go test -overlay=./_deep216/overlay.json -v ./internal/account -run '^TestDeep216'
```

在 `_deep216/platform.go` 重建 [`loginOrigin`](../go/internal/account/platform.go)，用[进阶测试](../go/internal/account/deep216_test.go)检查。

进阶函数还要交回完整来源。将 `http://LOCALHOST:00080/` 规范成 `http://localhost:80`。跟进 [Go 登录入口](../go/internal/account/login.go)，找到原字符串被替换成规范来源的地方，再看 [TypeScript 的 loginOrigin](../ts/account-platform.ts)。最后跑实际回调实验。

```sh
go test -v ./internal/account -run '^TestBrowserGrant/wrong-host$'
```

测试先把请求的主机改错，监听器交给外层返回 404。紧接着从正确主机再来一次，终点仍是 302。错误请求没有花掉这次机会。

## 原版 DSH 的调用顺序

在 [`startSignIn`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L506-L513) 看来源验证为何排在尝试复用之前。在 [`loginOrigin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/protocol.ts#L269-L279) 同时找显式端口和解析过的 URL。最后的 [`redirectUri`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L775-L781) 把固定回调路径加在来源之后。原版和两端课程都要把同一个返回地址带到初始化与交换中，不能在两次请求之间重新猜端口。

[215 账号服务可以把请求发给谁](215-serviceorigin.md) ← [全书目录](README.md) → [217 账号层覆盖了哪些请求字段](217-fieldscope.md)
