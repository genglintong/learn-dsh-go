# 186 回调读到七元还是八元

## 计算出八元之后，谁能看到它

上一章只留下一个价格表句柄。现在两个请求都从同一个句柄改价。请求甲加一元，乙翻倍。两者分别读取原价七元，再排队写入，会得到 8 和 14。顺序执行的正确结果应该是 8 和 16。

在 `go` 目录运行

```sh
go run ./cmd/learn 186
go test -v ./_work -run '^Test186'
```

在 `_work/186_storecommit.go` 补全 `CommitPrice`。先读[用例](../go/learn/186_storecommit_test.go)，再对照[参考实现](../go/learn/186_storecommit.go)。

## 把读取也放进队列

练习先处理其中一次改价。让 `save` 记录收到的候选价，随后返回空间不足。第一条断言要求它确实尝试过写入，第二条要求仍然能读到 7，第三条要求观察者没有收到任何事件。如果只让函数一律返回旧价格，下一次正常写入就会揭露这个错误。

进阶版本把整个过程放进写队列。取 A 的当前价格，复制交给计算函数，尝试保存，替换内存，发出通知。等结果的先后顺序也很重要。观察者收到通知时如果立即调用 `Get`，必须看到 8。接收回调中的读取若仍然需要写入者手里的锁，就可能永远等下去。

```sh
go test -race -count=1 ./internal/storage -run '^Test(Commit|SerialClose|DetachedChangeAndReentry)$'
```

在 `go` 目录执行。并发用例让 16 次加一从零开始，关闭再重开后仍应是 16。另一个回调故意改动拿到的副本并再次发起写入。Go 的队列允许通知期间再次提交，计算函数本身不能等待同一队列的下一笔写。

## 原版 DSH 如何隔开计算和通知

[`enqueue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L283-L300) 把操作接到前一项结束之后。[`update`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L375-L388) 在队列里查键并运行计算，等介质确认才修改内存。[`emitChanged`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L271-L281) 把监听者抛出的异常限制在通知阶段。监听者失败时，让调用方再加一次价会造成重复写入。

## 进阶实作　让修改与保存共用一条队列

```sh
go run ./cmd/learn -deep 186
go test -overlay=./_deep186/overlay.json -v ./internal/storage -run '^TestDeep186'
```

在 `_deep186/domain.go` 重建 [`Update`](../go/internal/storage/domain.go)，用[进阶测试](../go/internal/storage/deep186_test.go)检查。

在 [Go 的 write](../go/internal/storage/domain.go) 找到 `prepare`、`Apply` 和 `deliver` 三处。在 [TS 的 enqueue](../ts/storage.ts) 中找出同样的先后关系。原版表直接返回存储的值，课程通过复制减少外部回调改坏已提交状态的机会。

[185 同时打开两次，第二个句柄从哪来](185-storeowner.md) ← [全书目录](README.md) → [187 文件里有版本一，程序已经到版本四](187-storestamp.md)
