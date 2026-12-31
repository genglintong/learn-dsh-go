# 195 同屏两列数字能保证新到哪一条

## 列表里的 7 元到底算到哪儿

重新运行[购物篮演示](../go/internal/projection/example_test.go)。第一行写着共同进度 0，金额却是第 1 号事件才加进去的 7 元。这两件事可以同时为真。共同进度是每一列至少已经看到的位置。一列可以走得更远，列表没有为它做时间倒退。

| 已存的行 | 已观察到的序号 | 候选值 | 列表怎样处理 |
| --- | --- | --- | --- |
| `title` | 0 | basket | 可看 |
| `price` | 1 | 7 | 可看 |
| `hidden` | -1 | 0 | 不提供公开视图 |
| `foreign` | 0 | x | 当前没有注册 |

在 `go` 目录运行

```sh
go run ./cmd/learn 195
go test -v ./_work -run '^Test195'
```

在 `_work/195_publiccut.go` 补全 `VisibleCut`。先读[用例](../go/learn/195_publiccut_test.go)，再对照[参考实现](../go/learn/195_publiccut.go)。

先写一个有意犯错的版本，给最小序号赋初值 0，每看见一列就取较小值。对上表似乎可行。现在只选金额，正确答案应为 1，那个初始 0 却永远赶不走。增加一个 `found` 表示是否已经读到第一列。第一列直接赋值，后面的才做比较。

## 三次查询验证三个决定

同时显示标题和金额，取 0。只选金额，取 1。再把金额行版本从 2 改为 1，仍只选金额，这次没有值。返回一个独立的布尔量可以区分未命中和合法进度 0。连 -1 也有合法含义，不能用它表示未命中。

## 原版 DSH 怎样隐藏内部状态

[`cachedSnapshot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L162-L170) 先检查记录和头。[`viewCheckpoint`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src/index.ts#L661-L683) 过滤不活跃的单元、没有公开视图的单元和当前没选的键，跳过版本失配或内部值无法解析的行。[`viewRecord`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L201-L212) 只对真正得到的键取最小序号。

## 进阶实作　选择列表真正展示的结果

```sh
go run ./cmd/learn -deep 195
go test -overlay=./_deep195/overlay.json -v ./internal/projection -run '^TestDeep195'
```

在 `_deep195/registry.go` 重建 [`View`](../go/internal/projection/registry.go)，用[进阶测试](../go/internal/projection/deep195_test.go)检查。

在 [TS 的 Registry](../ts/projection-cache.ts) 找 `view`，对照 [Go 的单元定义](../go/cmd/dsh/sdk_projection_units.go) 里的 `View`。标题直接给字符串，模型选择会把待选项和上次用过的模型换算成下一次要用的路线。系统提示没有列表视图。这里约束的是 API 给调用者展示哪些值，磁盘上的内部行仍可能含有文本。

[194 同名的购物篮还是昨天那个吗](194-sameborn.md) ← [全书目录](README.md) → [196 升级日志时为什么还能看见旧标题](196-oldcaption.md)
