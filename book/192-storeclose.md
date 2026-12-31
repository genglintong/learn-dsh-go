# 192 还有两笔改价，关闭要等到什么时候

## 两笔已经接收，第三笔赶在关闭时进来

把整个过程写成 `写入 7 → 加 1 → 关闭 → 写入 9`。如果关门时直接关文件，第二笔可能写到一个已经失效的句柄。若等队列排空之后才停止接单，第三笔又可能悄悄进来。关闭需要两个时刻，一个决定是否接受新工作，一个决定什么时候真正释放资源。

在 `go` 目录运行

```sh
go run ./cmd/learn 192
go test -v ./_work -run '^Test192'
```

在 `_work/192_storeclose.go` 补全 `DrainWrites`。先读[用例](../go/learn/192_storeclose_test.go)，再对照[参考实现](../go/learn/192_storeclose.go)。

## 先算真正到过后端的次数

基础练习按入队次序读取动作。`ok` 代表写入成功，`fail` 代表失败后可以确定旧状态仍然有效，`unknown` 表示连旧状态都不能确认。后两种失败都应该算一次实际尝试。区别体现在它们之后的工作。

1. 对 `fail、ok、close`，后端被调用两次。第一笔失败交回调用者，第二笔仍可以计算。
2. 对 `unknown、ok、close`，后端只被调用一次。第二笔即使已经排队，也不能再使用这份状态。
3. 对 `ok、close、ok`，关闭之前受理的第一笔有结果，最后一笔直接被拒绝。

## 原版 DSH 在哪条线上等

[`runClose`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L251-L264) 先设置正在退出的标志，等到写链结束，再关闭介质并释放名称。[`enqueue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L283-L300) 分别在入队和真正执行前做检查。[`assertReadable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L303-L309) 还要阻止读者在状态未知后继续读旧数据。结束使用之后再次调用关闭，不能把后来重新打开的句柄移掉。

## 进阶实作　关闭入口并排空已接收的写入

```sh
go run ./cmd/learn -deep 192
go test -overlay=./_deep192/overlay.json -v ./internal/storage -run '^TestDeep192'
```

在 `_deep192/domain.go` 重建 [`Close`](../go/internal/storage/domain.go)，用[进阶测试](../go/internal/storage/deep192_test.go)检查。

看 [Go 的 Close](../go/internal/storage/domain.go) 怎样在锁内记住队尾，再解锁等待。持锁等待会阻止最后一个写入者更新状态。[TS 的 close](../ts/storage.ts) 保存同一份结束承诺。

```sh
go test -race -count=1 ./internal/storage -run '^Test(SerialClose|UncertainState|Deep192Release)$'
```

## 关两次 A 会不会把 B 关掉

把测试再向下推一层。在 [文件后端](../ts/storage-json.ts) 打开句柄甲，关闭甲，重新打开同名的乙，再执行一次甲的关闭。此时第三次申请必须失败。早期实现每次都按名字清理，第二次关闭甲会把乙从占用表里移走。原版单元的 [`close`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/single-unit.ts#L128-L136) 只会归还一次。课程的 TS 后端让重复调用等待同一个清理结果。Go 用 `go test -count=1 ./internal/storage -run '^TestCloseOldUnitTwice$'` 重做同一场景。

至此我们有了一个能在重启后重读、能隔离坏行的存储服务。下一步若把“上次看到的标题”存在这里，还得回答一个新的问题。这个标题来自哪次会话，已经看过日志的哪一行？

[191 删到第二个文件失败，怎样还原第一个](191-storeundo.md) ← [全书目录](README.md) → [193 价签没写过，怎样保存这个事实](193-rowstamp.md)
