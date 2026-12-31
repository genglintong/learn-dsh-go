# 264 看到锁文件该等还是接管

上章的删除动作会读文件、计算新列表、再写回。两个终端同时这样做，会发生后写的人抹掉先写的人的情况。我们给写者设一把锁。新的问题随即出现，前一个进程还没来得及清理锁就退出了。第二个进程该等多久，才能认定旧锁没人管？

在 `go` 目录运行

```sh
go run ./cmd/learn 264
go test -v ./_work -run '^Test264'
```

在 `_work/264_lockowner.go` 补全 `ExpiredOwner`。先读[用例](../go/learn/264_lockowner_test.go)，再对照[参考实现](../go/learn/264_lockowner.go)。

## 先分清时间和证据

锁文件里写一个正整数进程号和一个换行符。练习把当前进程设成 15，用函数参数代替真实系统查询。观察它被调用了几次。

| 读到的记录 | 是否查询 | 结论 |
| --- | --- | --- |
| `31` 缺结尾换行 | 否 | 可能还没写完 |
| `15` 加换行 | 否 | 可能是自己另一个协程持有 |
| `31` 加换行，查询仍在运行 | 是 | 等待 |
| `31` 加换行，系统确认不存在 | 是 | 可以竞争接管 |

先去掉结尾的一个换行。若用 `TrimSpace`，前导空格、重复换行也会误过检查。再逐字符确认只有十进制数字，然后限定范围，排除零和自己。最后才把进程号交给探测函数。这样测试既能断言结果，也能断言什么时候根本不该去问操作系统。

## 进阶实作　识别谁仍可能持有文件锁

```sh
go run ./cmd/learn -deep 264
go test -overlay=./_deep264/overlay.json -v ./internal/atomicwrite -run '^TestDeep264'
```

在 `_deep264/lock.go` 重建 [`holderExited`](../go/internal/atomicwrite/lock.go)，用[进阶测试](../go/internal/atomicwrite/deep264_test.go)检查。

## 退出证明也可能过期

想象两个写者同时读到同一份旧记录。甲接管成功，乙慢一步，若乙直接删除路径，可能把甲的锁删掉。[Go 的接管逻辑](../go/internal/atomicwrite/lock.go) 先按原记录创建一个排他的临时声明，再读一次目标。如果内容变了就离开。对照 [TS 的 takeOver](../ts/pid-lock.ts)，找到再次检查旧持有者的那一行。

```sh
go test -v ./internal/profile -run '^TestProfileLock$'
```

## 原版 DSH 只接受哪一种系统回答

[`holderExited`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write/src/index.ts#L113-L127) 限定格式、范围与自身。再看 [`ESRCH`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write/src/index.ts#L120-L127)，零号信号用于询问进程状态，权限不足不能当作已退出。[`takeOverExitedLock`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write/src/index.ts#L151-L165) 要求取得接管资格并重查旧记录。等待时长只决定何时报告忙，不能赋予删除别人的锁的权力。

课程测试在本机验证活锁和已退出记录。不同系统对进程查询的支持有差别，其他系统上的权限和进程号复用仍要分别验证。

[263 关掉功能和卸掉功能有何不同](263-ownentry.md) ← [全书目录](README.md) → [265 同一个进程为什么会误删自己的锁](265-lockrelease.md)
