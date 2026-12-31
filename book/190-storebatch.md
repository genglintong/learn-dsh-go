# 190 删除四个键，为什么只发两条通知

## 删除请求和删除结果数量不同

仓库只剩 A 和 B，客户端却传来 `B、X、B、A`。X 早在另一个窗口删掉了，B 出现两次。应该写几次盘，给观察者发几次消息？

在 `go` 目录运行

```sh
go run ./cmd/learn 190
go test -v ./_work -run '^Test190'
```

在 `_work/190_storebatch.go` 补全 `PresentOnce`。先读[用例](../go/learn/190_storebatch_test.go)，再对照[参考实现](../go/learn/190_storebatch.go)。

## 第一遍把请求变成可提交的批次

在写队列里读当前表。拿一张空的 `seen` 表标记已经选中的商品。依次读入四个键。

| 读到 | 理由 | 批次 |
| --- | --- | --- |
| B | 存在且第一次出现 | B |
| X | 当前缺失 | B |
| B | 已经选中 | B |
| A | 存在且第一次出现 | B、A |

此时价格表本身还有两行。若一边筛选一边删，写盘失败以后就得额外还原内存。先收集好准备修改的部分，可以等到后端确认后再做这一步。要保留首次出现的顺序，请按输入遍历，不能在最后遍历 Go 的 map 来产生通知。

## 第二遍切换内存，第三遍通知

先写一个错误版本。删除 B，发送通知，删除 A，发送通知。让第一个回调马上读取表的大小，它会看到 1。可是磁盘已经确认了整批操作。进阶测试要求两个回调看到的都是 0，并且收到的键依次是 B 和 A。

## 原版 DSH 怎样安排这些循环

[`deleteMany`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L360-L372) 用独立循环完成内存修改和通知。整表后端 [`deleteRecords`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-json/src/single-unit.ts#L96-L112) 发布一次新文档，失败时恢复暂时移出的记录。[`emitDeleted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/storage/storage-domain/src/domain.ts#L401-L408) 只带这一次变更标识，监听者不必接触已经删除的内容。

## 进阶实作　先确认一批再逐条发事件

```sh
go run ./cmd/learn -deep 190
go test -overlay=./_deep190/overlay.json -v ./internal/storage -run '^TestDeep190'
```

在 `_deep190/domain.go` 重建 [`DeleteMany`](../go/internal/storage/domain.go)，用[进阶测试](../go/internal/storage/deep190_test.go)检查。

对比 [Go 的 DeleteMany](../go/internal/storage/domain.go) 和 [TS 的 remove](../ts/storage.ts)。两边都会跳过空批次。再请求删除 B，返回数为零，没有新通知。下一章换成分文件后端，再看同一个批次怎样应对第二次改名失败。

[189 一个坏文件会拖住所有会话吗](189-storebad.md) ← [全书目录](README.md) → [191 删到第二个文件失败，怎样还原第一个](191-storeundo.md)
