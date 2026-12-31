# 193 价签没写过，怎样保存这个事实

## 先问一个打开列表时的问题

上一章的存储服务已经能保存商品价格。现在把任务改成打开会话列表。用户只想看标题和用量，仓库里却有几百个会话，每份日志里可能有几千条事件。如果每看一眼标题都要重新处理整段对话，越是老用户等得越久。

我们先用[四条购物篮事件](../tests/fixtures/checkpoint.json)模拟这个问题。打开 [Go 演示](../go/internal/projection/example_test.go)，在 `go` 目录运行。它只读教材的虚构数据，写入测试临时目录。

```sh
go test -v -count=1 ./internal/projection -run '^TestBasketCheckpoint$'
```

第一行的标题是 `basket`，金额 7。第二行的标题变成 `checkout`，金额 8。第三行直接查列表也读到了 8。最后两行先留给第 199 章。

## 从一条变化推出一行记录

这里有两种对象。事件回答发生过什么，例如第 1 号给金额加 7。投影是按某个问题把事件依次算出来的答案，例如金额已经是 7。把答案连同计算到哪儿抄下来，就有了检查点。下次查询可以先读它。原日志仍需保留。

在 `go` 目录运行

```sh
go run ./cmd/learn 193
go test -v ./_work -run '^Test193'
```

在 `_work/193_rowstamp.go` 补全 `HasCheckpointCell`。先读[用例](../go/learn/193_rowstamp_test.go)，再对照[参考实现](../go/learn/193_rowstamp.go)。

写下 `{"ver":1,"seq":-1,"val":null}`。标题算法是第 1 版，第一条事件的编号是 0，因此还没见过任何事件用 -1。`null` 表示算法知道此时没有标题。删掉 `val` 则无法确定写入者有没有给出状态。Go 里可以用 `_, ok := row["val"]` 分辨两者。再把序号改成 -2，检查读取方会不会接受。

先别改函数，给下面两次查表各写一行结果。假设 JSON 解码到了 `map[string]any`。练习通过后，把这段放到自己练习目录的 `Test193Cell` 函数末尾，重跑本章的 `go test -v` 命令。

```go
row := map[string]any{"val": nil}
first, present := row["val"]
delete(row, "val")
second, stillPresent := row["val"]
t.Log(first, present, second, stillPresent)
```

`first` 和 `second` 都是 `nil`。区别藏在第二个返回值里。第一次 `present` 为真，第二次 `stillPresent` 为假。给它们各配上同一组 `version=1, seq=-1`，送入 `HasCheckpointCell`，预期只接受第一行。如果用 `value != nil` 表示“保存过”，每次启动都会把已经算过的空标题当作缺失。

再读[进阶实现](../go/internal/projection/cache.go)里对 `val` 的查找。找到刚才的第二个返回值，然后再看下面原版的 `checkpointRow` 如何要求这一列存在。这里验证的是记录形状。拿到一行有效数据后，还得判断当前的标题算法能不能使用它。

## 原版 DSH 需要三种版本

[`checkpoint`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src/index.ts#L605-L619) 从每个注册单元取出当前值，连同单元自己的算法版本和已观察位置存成一行。[`checkpointRow`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/spec.ts#L29-L34) 检查外形。[`projectionCacheDomainSpec`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/spec.ts#L100-L107) 管理整个缓存文件的版本。这一版的缓存域是 7，当前会话日志是 V4，标题行是 1。改标题算法时，其他单元并不必然失效。

## 进阶实作　验证检查点的外形

```sh
go run ./cmd/learn -deep 193
go test -overlay=./_deep193/overlay.json -v ./internal/projection -run '^TestDeep193'
```

在 `_deep193/cache.go` 重建 [`checkpoint`](../go/internal/projection/cache.go)，用[进阶测试](../go/internal/projection/deep193_test.go)检查。

顺着 [TS 的缓存声明](../ts/projection-cache.ts) 再看 [Go 的存储域](../go/internal/storage/storage.go)。这里的 `price` 是教学用的累加器。原版最小 SDK 加入[缓存配置](../examples/cache.patch.yml)后能写出 14 种状态，其中包含标题、工作目录和用量。缓存也可能保存原始输入和路径。实验只用临时目录，勿把真实目录放进仓库。

[192 还有两笔改价，关闭要等到什么时候](192-storeclose.md) ← [全书目录](README.md) → [194 同名的购物篮还是昨天那个吗](194-sameborn.md)
