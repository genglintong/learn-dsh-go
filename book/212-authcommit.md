# 212 点了取消，旧窗口却刚好返回

## 先取消，再让旧请求返回

上章让键只允许一个进行中的申请。若提供方等待远端应答时，用户取消了这次操作，我们会释放这个键。用户马上重试并成功。此时第一笔申请终于返回一个结果。键名还在，授权方式也相同，怎样防止过时的提交覆盖新记录？

在 `go` 目录运行

```sh
go run ./cmd/learn 212
go test -v ./_work -run '^Test212'
```

在 `_work/212_authcommit.go` 补全 `CommitGate`。先读[用例](../go/learn/212_authcommit_test.go)，再对照[参考实现](../go/learn/212_authcommit.go)。

用整数 1 和 2 代指两笔申请。先检查回调里的 1 是否与当前的 2 相同。不同就返回过期。再考虑同一个申请的两种时间次序。

| 先发生 | 后发生 | 应有结果 |
| --- | --- | --- |
| 收到取消 | 提供方试图开始写入 | 不开始写 |
| 进入提交 | 调用方取消等待 | 等写入返回，再报告结果 |

## 用通道控制先后

在 `go` 目录运行

```sh
go test -race -count=3 -v ./internal/credentials -run '^Test(Withdraw|CommitWins)$'
```

[测试](../go/internal/credentials/authorization_test.go)用通道告诉主测试，流程已经进入等待。收到取消后，先让另一笔授权落地，再放行旧请求。第二个测试在已经开始写入时暂停，确认这时取消不会释放名额。把其中的通道改为猜测等待若干毫秒，测试就无法保证自己覆盖了希望检查的顺序。

## 进阶实作　提交前再核对这一次申请

```sh
go run ./cmd/learn -deep 212
go test -overlay=./_deep212/overlay.json -v ./internal/credentials -run '^TestDeep212'
```

在 `_deep212/authorization.go` 重建 [`Commit`](../go/internal/credentials/authorization.go)，用[进阶测试](../go/internal/credentials/deep212_test.go)检查。

## 原版 DSH 把界线放在哪里

[`cancel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L261-L264) 只停止还没进入提交的申请。[`commit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L393-L401) 核对仍在运行的信号，把 `committing` 置真再交给记录提供方。[`withdrawn`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/authorization/src/index.ts#L417-L430) 负责在申请结束前先返回取消，后到的异步结果也会有人接住。

[TS 用 AbortController](../ts/authorization.ts) 区分两代申请。Go 在 [Attempt.Commit](../go/internal/credentials/authorization.go) 比较实例，持锁切换阶段后才释放锁。流程代码若忽略取消，Go 无法强制结束任意 goroutine。撤销的是写入资格，提供方还应主动监听 `Context`。

[211 两次点授权会弹出两个流程吗](211-flowowner.md) ← [全书目录](README.md) → [213 窗口显示完成就算授权成功吗](213-authproof.md)
