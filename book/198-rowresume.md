# 198 已经加过的七块钱不能加第二遍

## 多读一条会不会多收七元

第 1 号事件给篮子加 7，检查点中金额也是 7。第 2 号再加 1，第 3 号改标题。为了检查文件长度，读取方带回了第 1 号。把整段循环相加会得 15。先自己在纸上算出下面两个坐标，再敲代码。

| 事件序号 | 切片下标 | 金额变化 | 对已观察到第 1 号的行做什么 |
| --- | --- | --- | --- |
| 1 | 0 | 7 | 读到它，跳过计算 |
| 2 | 1 | 1 | 加到原值 |
| 3 | 2 | 0 | 金额不变，位置推进 |

在 `go` 目录运行

```sh
go run ./cmd/learn 198
go test -v ./_work -run '^Test198'
```

在 `_work/198_rowresume.go` 补全 `Reprice`。先读[用例](../go/learn/198_rowresume_test.go)，再对照[参考实现](../go/learn/198_rowresume.go)。

写出 `next = seen + 1 - base`。这里是 `1 + 1 - 1`，第一笔参与计算的变化在下标 1。下标恰好等于长度，表示本行已经追上末尾。下标为负，表示中间漏了一段。下标大于长度，表示这一行宣称看过比手中日志更新的内容。

## 为什么每行有自己的起点

在[真实测试](../go/internal/projection/deep198_test.go)里，标题只到 0，价格到 1。相同切片里标题从下标 0 开始，价格从下标 1 开始。把切片的第一条也拿走，标题就需要比当前最早事件更老的记录。此时返回 `ErrRewind`，由调用者提供完整历史。若输入本身缺了第 1 号，返回 `ErrGap`。

## 进阶实作　逐行恢复到相同末尾

```sh
go run ./cmd/learn -deep 198
go test -overlay=./_deep198/overlay.json -v ./internal/projection -run '^TestDeep198'
```

在 `_deep198/registry.go` 重建 [`Restore`](../go/internal/projection/registry.go)，用[进阶测试](../go/internal/projection/deep198_test.go)检查。

## 原版 DSH 如何交回两种结果

[`identityMatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L436-L439) 先检查精确的分支身份。[`restore`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src/index.ts#L719-L752) 给每个单元分别计算 `startIndex`，成功后返回新的检查点和能够展示的快照。[`coldSnapshot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L288-L307) 用前者尝试回写，后者交给查询调用方。

[TS 逐行计算](../ts/projection-cache.ts)与 [Go 的 Restore](../go/internal/projection/registry.go) 都先确认提供的事件连续。教学函数只收整数数组，默认下标连续。真实实现还会校验版本、状态类型与事件本身的编号。

[197 为什么恢复要多读一条旧事件](197-overlap.md) ← [全书目录](README.md) → [199 只有一行坏了，另外一行还能信吗](199-poisonrow.md)
