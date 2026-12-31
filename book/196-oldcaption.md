# 196 升级日志时为什么还能看见旧标题

## 升级后先让用户认得自己的会话

假设磁盘上的日志已经从第三版升级到第四版。存储服务留下了一份老缓存，其中的标题是“周末采购”。新版本改变了怎样记载继承历史。直接拿旧队列继续执行可能重复消费任务，可用户在列表里仍希望看到原有标题，便于找到正确的会话。

把这个要求拆成两个入口。普通查询只接受当前格式。标题回退只在同一会话的旧格式中找一个可展示的名字。它不会帮恢复入口通过身份校验。

在 `go` 目录运行

```sh
go run ./cmd/learn 196
go test -v ./_work -run '^Test196'
```

在 `_work/196_oldcaption.go` 补全 `AllowFormerTitle`。先读[用例](../go/learn/196_oldcaption_test.go)，再对照[参考实现](../go/learn/196_oldcaption.go)。

先固定当前版本为 4。把左边的记录依次改成 3、4、5。只有第一种有资格走回退。再把来源改成另一份同名会话，版本仍为 3，这次连标题都不能借。练习用 0 代指比当前早的记录，原版还允许缺失格式字段的历史文件。

## 在真实表里制造一次跨代读取

[进阶用例](../go/internal/projection/deep196_test.go)先写入同代的购物篮数据，里面既有标题也有价格。让读取者的头版本加一，保持来源字段不变。预期只取到 `basket`，进度 0。即使价格已经合法地算到 7 元，本次也不能把它交给调用者。

## 进阶实作　只从前代读取标题

```sh
go run ./cmd/learn -deep 196
go test -overlay=./_deep196/overlay.json -v ./internal/projection -run '^TestDeep196'
```

在 `_deep196/cache.go` 重建 [`Predecessor`](../go/internal/projection/cache.go)，用[进阶测试](../go/internal/projection/deep196_test.go)检查。

实现时请把 `"title"` 作为明确的键传给注册表。若先展开所有公开字段，再由界面删掉价格，其他调用者仍可能拿到错误的旧信息。取到的标题还需要通过标题行本身的版本和类型检查。

## 原版 DSH 的两条路径

[`cachedPredecessorTitle`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L187-L192) 把键限制在标题。[`predecessorIdentityMatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L453-L460) 要求同源并且格式缺失或更旧。[`currentLifecycleMatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L447-L450) 对普通列表要求当前格式相等。两者使用共同的来源判断，不允许未来版本假装自己是前代。

在 [TS 服务](../ts/projection-cache.ts) 的 `predecessor` 和 [Go 的 Predecessor](../go/internal/projection/cache.go) 重做这三个输入。课程开放的是组件方法。本章没有把完整桌面列表、排序和分页一起算作已验证。

[195 同屏两列数字能保证新到哪一条](195-publiccut.md) ← [全书目录](README.md) → [197 为什么恢复要多读一条旧事件](197-overlap.md)
