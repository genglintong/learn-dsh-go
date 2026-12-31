# 200 分支再分支，哪一条划出本代起点

## 再分一次就能暴露的错误

以只有六条记录的小例子代替完整会话。`inherited` 表示 `session/end-seed` 的数据里有 `inherited=true`，`resume` 表示同名事件只有空数据。

| 序号 | 0 | 1 | 2 | 3 | 4 | 5 |
| --- | --- | --- | --- | --- | --- | --- |
| 历史 | 入篮 | inherited | resume | 加价 | inherited | resume |

第一代继承了一条事件。第二代拷贝的是已有四条的前缀，里面自然还留着祖先的标记。第二代的分界应该在 4，最后一个空标记也不能替代它。

在 `go` 目录运行

```sh
go run ./cmd/learn 200
go test -v ./_work -run '^Test200'
```

在 `_work/200_lastseed.go` 补全 `BranchCut`。先读[用例](../go/learn/200_lastseed_test.go)，再对照[参考实现](../go/learn/200_lastseed.go)。

## 先写一个只在第一代正确的实现

遇到第一个带继承标志的事件就返回。初次分支时能通过，第二次还是得到 1。把返回改为记录下序号并继续遍历。只有确定这是最后一个带标志的事件，再把序号当作继承条数。零基编号为 4 的标记前刚好有四条，标记自己属于分支。

## 进阶实作　把本代继承长度交给缓存

```sh
go run ./cmd/learn -deep 200
go test -overlay=./_deep200/overlay.json -v ./cmd/dsh -run '^TestDeep200'
```

在 `_deep200/sdk_projection_cache.go` 重建 [`bindCache`](../go/cmd/dsh/sdk_projection_cache.go)，用[进阶测试](../go/cmd/dsh/deep200_test.go)检查。

在 [Go 的缓存接线](../go/cmd/dsh/sdk_projection_cache.go) 先把内部从 1 开始的事件编号转换成文件的零基编号。再看 [TS 的 bindCache](../ts/sdk-timeline.ts) 为什么要用 `findLast`。[SDK 用例](../tests/sdk-projection-cache.mjs) 连续运行两次离线 `fork`，每代都恢复后再提问。一次失败中 TS 取到 13，Go 和原版取到 23。验收按实际日志找最后一个带标志的位置，避免把某次运行的数字误写成协议。

## 原版 DSH 双重检查

[`needsInheritedSeedMarker`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/validation.ts#L470-L476) 在给定位置检查分支是否还要追加标记。V4 的 [`lastInheritedMarker`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-format-v3-to-v4/src/validation.ts#L52-L78) 按顺序查出最后一个带标志的位置，检查它和继承条数是否一致。[`identityOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L416-L425) 把条数写进投影身份。即使两份缓存的创建时间和起始目录一致，继承长度不合也不能混用。

本实验的分支文件由课程 Go 命令制作，三种 SDK 都用相同方法打开。它检验的是读取与继续写入，原版在线创建分支另见[第 24 章](24-followup.md)。

[199 只有一行坏了，另外一行还能信吗](199-poisonrow.md) ← [全书目录](README.md) → [201 重开后没有新提问，进度为何加一](201-resumemark.md)
