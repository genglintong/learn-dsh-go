# 211 两次点授权会弹出两个流程吗

## 一个提供方，一次进行中的申请

上章让记录能按顺序提交。现在用户对同一个入口连点两次授权。排队等前一次结束再弹出第二个窗口，仍会让用户重复操作。更合适的反馈是告诉第二个请求，这个键已经在处理。

先分清两张表。一张保存有哪些流程，谁能为 `shop/price` 提供授权。另一张保存当前正在运行的申请。前一张可能一整天都不变，后一张会随一次次点击而变化。

在 `go` 目录运行

```sh
go run ./cmd/learn 211
go test -v ./_work -run '^Test211'
```

在 `_work/211_flowowner.go` 补全 `AcceptFlow`。先读[用例](../go/learn/211_flowowner_test.go)，再对照[参考实现](../go/learn/211_flowowner.go)。

按这个顺序试。还没登记时得到 `missing`。登记两种方式但没指定时选第一种。指定陌生的方法得到 `unknown`。输入有效且已有另一笔在运行时得到 `busy`。试试同时指定陌生方法和运行中，结果仍应是 `unknown`，因为方法在前面核对。

## 让登记也有自己的生命周期

[Go 进阶测试](../go/internal/credentials/deep211_test.go) 把同一个键登记两次，第二次应失败。释放第一次登记后允许新提供方接手。此时再次调用旧的释放函数，不能误删后继者。Go 比较槽里的指针，TS 比较登记对象本身。把判断改成只比键名，就能复现问题。

## 进阶实作　给每个流程分配独立的键

```sh
go run ./cmd/learn -deep 211
go test -overlay=./_deep211/overlay.json -v ./internal/credentials -run '^TestDeep211'
```

在 `_deep211/authorization.go` 重建 [`Register`](../go/internal/credentials/authorization.go)，用[进阶测试](../go/internal/credentials/deep211_test.go)检查。

## 原版 DSH 的客户端能看到什么

[`registerFlow`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L209-L225) 给每个键一个定义，并把清理动作绑定到组件生命周期。[`entry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L240-L253) 面向调用方公开名字、方法和运行状态。[`begin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L283-L307) 校验流程、方法和是否正在运行，最后开始申请。

对读 [Go 的 Begin](../go/internal/credentials/authorization.go) 与 [TS 的 begin](../ts/authorization.ts)。Go 必须把查占用和登记本次申请放在同一个互斥区间里。等用户操作却不能占着这把锁，因为取消也需要它。下一章就从这个等待处制造一次迟到回调。

[210 两次同时修改会丢掉哪一次](210-recordcopy.md) ← [全书目录](README.md) → [212 点了取消，旧窗口却刚好返回](212-authcommit.md)
