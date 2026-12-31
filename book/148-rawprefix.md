# 148 查询补出的结尾能不能装进归档

## 再看一遍三行笔记的原料

第 147 章已经能定位会话。现在读者想把数据带到离线机器做排查。若把笔记直接改成 ZIP，之前滤掉的反馈、工具细节和原始事件都无法找回。回到 `go` 目录运行下面的命令。

```sh
demo=$(mktemp -d)
go run ./cmd/export --demo --format zip --out "$demo/raw.zip"
unzip -p "$demo/raw.zip" session.v4.jsonl
```

第一行是会话头，第二行是用户消息，第三行有 `feedback/record`。从第 143 章的笔记里无法推断第三行。这份文件只适合在明确授权的范围内传递，连头里的工作目录也需要留意。

在 `go` 目录运行

```sh
go run ./cmd/learn 148
go test -v ./_work -run '^Test148'
```

在 `_work/148_rawprefix.go` 补全 `ExportPrefix`。先读[用例](../go/learn/148_rawprefix_test.go)，再对照[参考实现](../go/learn/148_rawprefix.go)。

## 一条还没结束的回合

回到第 120 章以来的查询器。磁盘上已经有完整两行事件 `start,text`，后面还有没写完的半行。恢复层为了给调用者一个能继续操作的视图，可能在内存中补出结束记录。此时 `len(rows)` 等于 3，持久化边界却仍是 2。

1. [读取器](../go/internal/sessionquery/read.go)先找最后一个完整换行，检查序号，调用 `Recover` 之前记下 `committed`。
2. 让 `ExportPrefix` 先检查边界，再取前两条。故意把边界填成 4，应拒绝而非越界崩溃。
3. 改写返回切片的第一项，原切片应当保持不变。正式版读快照期间只读，`Committed` 通过三下标切片限制容量，内容仍共享。要编辑对象得另做复制。

## 原版 DSH 先找谁

[`flushLiveSessionLog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L80-L93) 在宿主能找到活动会话时，先请它把已接收的事件写完。[`readSessionLogText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L148-L170) 取得只读句柄，[`serializeSessionLog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L110-L136) 逐行序列化选定的头字段和已提交事件。这里重建的是记录，压缩格式、字段顺序可以变化。

## 进阶实作　只序列化可移植的会话头

```sh
go run ./cmd/learn -deep 148
go test -overlay=./_deep148/overlay.json -v ./internal/sessionexport -run '^TestDeep148'
```

在 `_deep148/archive.go` 重建 [`Header`](../go/internal/sessionexport/archive.go)，用[进阶测试](../go/internal/sessionexport/deep148_test.go)检查。

对照 [TS 的 serialized](../ts/export-archive.ts)。把一个查询缓存专用字段塞进头里，确认它没有进入结果。课程的离线命令没有正在运行的会话所有者。嵌入程序可注入写盘回调，[写盘次序测试](../go/internal/sessionexport/stream_test.go)让回调先更新数据，再打开 ZIP 核对。

[147 下载前先问一句文件在不在](147-exporthead.md) ← [全书目录](README.md) → [149 一份归档应该带走哪些子任务](149-exporttree.md)
