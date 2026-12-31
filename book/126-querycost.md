# 126 为什么七个范围会超出查询上限

## 我只传了七个条件，为什么还会报错

要查报价记录，限定七个时间范围。每个范围的左端是 1，右端是 50。范围重复只是为了准确控制数量。跨会话查询成功，改成只查 `alpha`，原版却返回 `SESSION_QUERY_INVALID_FILTER`。把数组长度打印出来，两次都是 7。

在 `go` 目录运行

```sh
go run ./cmd/learn 126
go test -v ./_work -run '^Test126'
```

在 `_work/126_querycost.go` 补全 `FitsWhere`。先读[用例](../go/learn/126_querycost_test.go)，再对照[参考实现](../go/learn/126_querycost.go)。

## 先当一次 SQL 编译器

1. 把 `from` 写成 `time >= ?`，把 `to` 写成 `time <= ?`。每一个范围变成两次比较，七组正好是 14。这个查询形状允许的外层条件到此为止。限定会话还要加 `session_id = ?`，变成 15。
2. 去掉一个范围的一侧。现在单会话又能查。再传入同时选择在线与已保存两种来源的可用性筛选，它对结果没有约束，所以不会再生成一条比较。
3. 看另一个方向。`id IN (?,?,?)` 占一条条件，却会绑定三个值。若把筛选值一口气放到三万多个，先触及的是另外一个上限。

| 调用 | 选文档 | 分页 | 固定会话 | 还可绑定的枚举值 |
| --- | --- | --- | --- | --- |
| `searchSessions` | 10 | 2 | 0 | 32,754 |
| `searchEvents` | 10 | 2 | 1 | 32,753 |

表中只加一条列表条件，没有别的范围。每一行都从原版选用的可移植上限 32,766 扣除常量。不要把 14 当成任意数据库的通用限制。

## 原版 DSH 怎样计算真实开销

看 [`addRange`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/query.ts#L417-L433) 里的两次独立判断，跟着 [`selectedDocumentsParams`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L855-L870) 数到最后两个匹配计数参数。再把 [`assertFts5OuterPredicateCount`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/query.ts#L45-L56) 与 [`_queryEvents`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query-sqlite/src/index.ts#L685-L704) 放到一起，单会话额外的 1 在查询外层才加上。

[Go 的 Fits](../go/internal/sessionquery/filters.go)和 [TS 的 fits](../ts/query-index.ts) 也会在查找前按这组规则检查。原版把元数据条件放进 SQLite，我们目前在取回候选后执行同义判断，再排序。能验证这组输入的接受和拒绝边界，不能据此推断两边处理百万条候选的代价相同。

## 进阶实作　同时检查条件和参数的预算

```sh
go run ./cmd/learn -deep 126
go test -overlay=./_deep126/overlay.json -v ./internal/sessionquery -run '^TestDeep126'
```

在 `_deep126/filters.go` 重建 [`Fits`](../go/internal/sessionquery/filters.go)，用[进阶测试](../go/internal/sessionquery/deep126_test.go)检查。

先用七个双端范围完成功能，再在枚举里把一个值换成 `null`。允许为空的父项可用 `IS NULL`，它不消耗一个绑定值。回仓库根运行 `node --test --test-name-pattern='session query Go charges ten' tests/contract.mjs`，尝试两个上限各自再加一。

[125 哪些内容应该进入检索文档](125-extracttext.md) ← [全书目录](README.md) → [127 在线文档为什么不能留在磁盘索引](127-mirrorindex.md)
