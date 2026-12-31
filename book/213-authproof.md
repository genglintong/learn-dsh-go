# 213 窗口显示完成就算授权成功吗

## 开始以前就有一条旧记录

用户昨天已经授权，今天打算更换授权。流程的最后一步由于插件疏漏直接返回了。若只在结束时检查记录是否存在，会读到昨天的旧值，错误地宣布今天的操作也成功了。

本章给出两个可以独立检查的问题。刚刚运行的时间段里，目标键有没有更新过？运行结束时，目标键是否仍然有记录？

在 `go` 目录运行

```sh
go run ./cmd/learn 213
go test -v ./_work -run '^Test213'
```

在 `_work/213_authproof.go` 补全 `ProveGrant`。先读[用例](../go/learn/213_authproof_test.go)，再对照[参考实现](../go/learn/213_authproof.go)。

先令 `changed=false`、`present=true` 复现昨天的旧值。再把它们交换，模拟刚写完又被删除。现在两项都设为真，正常完成才能交出成功。再让用户拒绝一次，结果需要单独显示取消。这个结果可以让界面停止等待，无须把用户主动退出描绘成服务故障。

## 观察键和观察值有什么差别

[Go 的 TestProof](../go/internal/credentials/authorization_test.go) 还有第三个反例。当前申请要更新价格，流程只改了税率。即使写入确实完成，只要没有改变价格那条记录，申请就不能得到成功。程序要看目标键的证据，不需要把记录内容复制进日志。

## 进阶实作　为最终结果找提交证据

```sh
go run ./cmd/learn -deep 213
go test -overlay=./_deep213/overlay.json -v ./internal/credentials -run '^TestDeep213'
```

在 `_deep213/authorization.go` 重建 [`outcome`](../go/internal/credentials/authorization.go)，用[进阶测试](../go/internal/credentials/deep213_test.go)检查。

## 原版 DSH 如何得到证据

[`observed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L385-L391) 在本次流程运行期间观察特定键的更新事件。[`NOT_COMMITTED`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L435-L447) 同时检查有过更新和记录依然存在。[`settle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L312-L322) 在释放申请名额以后通知订阅者。因而监听者立即查询时应该看到空闲。

[TS 的 AuthorizationService](../ts/authorization.ts) 同样临时订阅记录更新。[Go 的 Begin](../go/internal/credentials/authorization.go) 在开始时记下该键的版本，完成时仍持有申请名额，检查版本是否变化以及记录是否存在，然后再放开名额。两种证据都要求同键写入由授权流程协调。若另一个写入者绕过流程直接修改相同键，这两个条件本身不能证明写入者身份。

[212 点了取消，旧窗口却刚好返回](212-authcommit.md) ← [全书目录](README.md) → [214 为什么终端看不到模型用的变量](214-shellnames.md)
