# 122 沿父指针找到会话的来处

## 能找到孩子，为什么找不到根

报价任务留了三份会话。根 `lead` 创建 `price`，报价助手又创建 `math`。现在把根的档案移到别处，只从剩下两份开始查询。把 `price` 显示成根会造成什么误会？它可能继承了权限、目录和上下文，界面却暗示这些决定都来自它自己。

在 `go` 目录运行

```sh
go run ./cmd/learn 122
go test -v ./_work -run '^Test122'
```

在 `_work/122_familytrace.go` 补全 `TraceParents`。先读[用例](../go/learn/122_familytrace_test.go)，再对照[参考实现](../go/learn/122_familytrace.go)。

## 写出三次查找的状态

1. 先将 `math` 放入 `seen`。查父指针得到 `price`，确认目录中存在这一项，才追加到祖先列表。此时祖先只有 `[price]`。
2. 在 `price` 读到 `lead`。有记录且不再指向上级，就得到 `[price lead]` 和 `complete`。只有指针、缺少对应记录时，停在 `[price]`，另报未解析标识 `lead`。
3. 把 `lead` 的父亲改成 `math` 再走一遍。起点早已在集合里，必须报 `INVALID_LINEAGE`。不要让树形界面无限递归。也不要把它吞成「未找到」，因为添加一份缺失文件不能修好这条环。

## 从原版 DSH 看反向查询

[`traceSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/tracing.ts#L119-L151) 一次建立按标识查找的目录，向上按由近及远的顺序走。若要回答「price 派出了谁」，根本不用重复扫每个孩子的整条祖先链。观察 [`childrenByParent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/tracing.ts#L153-L164) 把边反向分组，兄弟按创建时间从早到晚，同刻再比较标识。[`buildDescendants`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/tracing.ts#L226-L249) 把每个孩子应写入的位置挂到栈帧上，保留树的形状。

在 [Go 的 Corpus.trace](../go/internal/sessionquery/service.go) 对比 `ancestors` 和 `stack`。前者只有一条路，后者可能同时有很多岔路。再看 [TS 的 Corpus.trace](../ts/query-source.ts)。两端都根据会话头组织家谱。第 115 章的控制路径还要检查有权操作谁，家谱中出现某人并不授予控制权。原版按本地化方式比较标识，课程的 Go 排序按字符串字节，非 ASCII 同刻标识需另验。

## 进阶实作　从目录构造来路与分支

```sh
go run ./cmd/learn -deep 122
go test -overlay=./_deep122/overlay.json -v ./internal/sessionquery -run '^TestDeep122'
```

在 `_deep122/service.go` 重建 [`trace`](../go/internal/sessionquery/service.go)，用[进阶测试](../go/internal/sessionquery/deep122_test.go)检查。

让 tax 的创建时刻早于 math，却晚加入映射。测试要求 tax 仍排在前面。再把根移走，看看向上不完整时向下还能读到哪些后代。到仓库根运行 `node --test --test-name-pattern='session query Go reads Go SDK tree' tests/contract.mjs`，复查 SDK 退出后留下的真实 V4 树。

[121 进程退出后查询能补写日志吗](121-readtail.md) ← [全书目录](README.md) → [123 为什么序号五排在序号三前面](123-surfaceorder.md)
