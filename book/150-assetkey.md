# 150 两份同内容的附件要留几份

## 图片和文件真的能共用一种去重规则吗

第 149 章装好了日志。把 ZIP 带到一个空目录，里面的附件引用却可能只是一串摘要。试想用户把同一份内容分别命名为 `unit.txt` 和 `price.txt`。只存一次数据固然节省空间，但以第二个名字读取时还能找到它吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 150
go test -v ./_work -run '^Test150'
```

在 `_work/150_assetkey.go` 补全 `ArchiveKey`。先读[用例](../go/learn/150_assetkey_test.go)，再对照[参考实现](../go/learn/150_assetkey.go)。

## 先决定“相同”指什么

在纸上列出类型、内容标识和名字，给每个引用算一个键。

| 两次出现的内容 | 键包含什么 | 条目数 |
| --- | --- | --- |
| 同一张图片，名字不同 | 类型和内容标识 | 1 |
| 同一个文件，名字不同 | 类型、内容标识和名字 | 2 |
| 同文件同名字 | 类型、内容标识和名字 | 1 |

先把文件名从键里去掉，用第二行复现丢文件，再补回去。练习用空字符分开字段，前提是输入字段里不允许这个字符。键只用在内存中，不能拿它直接做文件路径。若要扩展到更复杂的类型，Go 还可以直接把可比较的结构体作为映射的键。

## 原版 DSH 先收集，再命名

[`collectEventAttachmentRefs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L231-L254) 明确列出了哪些事件可能装有内容块。只扫用户输入会漏掉工具返回、队列消息和压缩摘要。[`collectAttachmentRefs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L204-L226) 分别收集图片和文件。[`fileEntryPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L186-L198) 再把文件排到摘要分层的目录里。读磁盘时 [`ensureFileReference`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local/src/file-store.ts#L60-L66) 还会核对叶名和摘要。

## 进阶实作　构造受约束的附件条目名称

```sh
go run ./cmd/learn -deep 150
go test -overlay=./_deep150/overlay.json -v ./internal/sessionexport -run '^TestDeep150'
```

在 `_deep150/attachments.go` 重建 [`path`](../go/internal/sessionexport/attachments.go)，用[进阶测试](../go/internal/sessionexport/deep150_test.go)检查。

先给 `path` 一个合规的摘要，再把唯一的文件名替换成 `../unit.txt`。拒绝这个名字比取末段再碰运气稳妥。依次换成反斜杠、保留设备名、尾随点与不支持的图片媒体类型。看 [TS 的附件实现](../ts/export-attachments.ts) 哪一步拒绝。正式 Go 读取时还会把访问范围限制在指定目录，拒绝中间的链接。路径合法只表示可以尝试打开，字节是否完整留到下一章判断。

[149 一份归档应该带走哪些子任务](149-exporttree.md) ← [全书目录](README.md) → [151 文件只差最后一个字节还能交付吗](151-zipfinish.md)
