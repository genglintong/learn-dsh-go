# 151 文件只差最后一个字节还能交付吗

## 差最后一块时发生了什么

上一章只证明了附件引用与路径合规。现在把一个 170000 字节的文件分段读取。前两段各 65536 字节，最后一段还有 38928 字节。修改最后一个字节，文件长度完全没变。若你只靠文件大小决定是否成功，读者会收到一份看似完整、实际已变的归档。

在 `go` 目录运行

```sh
go run ./cmd/learn 151
go test -v ./_work -run '^Test151'
```

在 `_work/151_zipfinish.go` 补全 `ArchiveDecision`。先读[用例](../go/learn/151_zipfinish_test.go)，再对照[参考实现](../go/learn/151_zipfinish.go)。

## 画出真正能交付的分支

| 发生的事 | 写完当前项了吗 | 下一步 |
| --- | --- | --- |
| 一开始就找不到对象 | 尚未开始 | 把路径放入缺失清单，继续处理其他项 |
| 已经写了一段，后面读取失败 | 否 | 中止整个包 |
| 长度正确，最后校验失败 | 否 | 中止整个包 |
| 接收方取消 | 不再保证 | 停止读取和交付 |
| 所有条目与结尾都写完 | 是 | 允许出现最终文件 |

把“对象缺失”的条件挪到取消之前，构造同一次调用既缺对象又已取消的情况，练习就会走错分支。先处理取消，再问是否已经动笔，最后判断完整性。

## 原版 DSH 把哪些错误留在清单

[`isUnreadableReference`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L439-L453) 限定了可以跳过的错误。[`headOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L466-L484) 在正式写入前探测内容流。[`pushStreamChunks`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L568-L584) 分段推进压缩，并观察消费者是否还能接收。底层文件读取会在结束时核验长度和摘要，[`ATTACHMENT_CORRUPT`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/file-store.ts#L160-L183) 可能到最后一刻才出现。此时无法收回已送往网络的部分数据，只能让传输明确失败。

## 进阶实作　边传输边校验并及时响应中断

```sh
go run ./cmd/learn -deep 151
go test -overlay=./_deep151/overlay.json -v ./internal/sessionexport -run '^TestDeep151'
```

在 `_deep151/attachments.go` 重建 [`copyFile`](../go/internal/sessionexport/attachments.go)，用[进阶测试](../go/internal/sessionexport/deep151_test.go)检查。

对比 [TS 的压缩迭代器](../ts/export-archive.ts) 与 [Go 的文件交付](../go/cmd/export/main.go)。前者在一次产出前后都看取消信号，后者先写同目录私有临时文件，成功同步和关闭后才以硬链接创建目标名。用同一个 `--out` 连跑两次，第二次必须失败，第一次的内容保持不变。

在 `go` 目录运行 `go test -count=1 -run 'Test(Deep151|Stop|ExportFlush)' ./internal/sessionexport`。看测试如何在第一块写完就取消，以及如何让子任务写盘失败。检查失败路径时还要试着打开 ZIP，确认它没有被误当成完整文件。

[150 两份同内容的附件要留几份](150-assetkey.md) ← [全书目录](README.md) → [152 模型只看到一个工具，读文件的能力去了哪里](152-ptcroot.md)
