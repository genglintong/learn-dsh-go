# 78 两张卡都要写同一个目录，会拦住谁

任务 A 说自己会改 `lib`，任务 B 准备写 `lib/price.go`。B 一定得等 A 吗？再把 B 的路径换成 `library`，你的答案是否改变？

上一章解决的是工作顺序。现在暂时拿掉依赖关系。两个任务各自声明打算修改的路径，Agent 用这个信息决定要不要先与同伴协调。

## 第一步　把路径当成一段一段的名字

在 `go` 目录运行

```sh
go run ./cmd/learn 78
go test -v ./_work -run '^Test78'
```

在 `_work/78_scopes.go` 补全 `RiskyWriters`。先读[用例](../go/learn/78_scopes_test.go)，再对照[参考实现](../go/learn/78_scopes.go)。

先让 `RiskyWriters` 只比较字符串相等。A 写 `lib`，B 写 `lib/price.go`，函数会漏掉父目录。再把判断放宽成 `strings.HasPrefix(a, b)`，它又会把 `library` 算进去。画出斜杠的位置，比解释“前缀”更容易找错。

```text
lib/price.go       lib 之后紧跟 /
library            lib 之后紧跟 r
lib                完全相同要单独处理
```

先比较相等，再分别尝试在两个参数后面接一个斜杠作为前缀。传入参数的顺序不能决定最终答案。

## 第二步　按任务去重，按当前状态重新算

假设 A 同时写 `lib` 和 `lib/price.go`，B 写 `lib/price.go`。两组路径都相交，B 只需要知道联系 A 一次。给外层遍历任务的循环起名 `nextTask`。发现一对相交的路径后，把 A 放入结果，再用 `continue nextTask` 跳到下一个任务。单写一个 `break` 只能跳出最内层循环。

看自己的卡时，只有待办和执行中的卡需要提醒。看其他卡时，跳过自己，且只关心已经开始的写入者。把 A 改成已完成再试一遍，B 的提醒应当消失。

## 第三步　原版 DSH 如何处理输入和输出

先跟 [`writeScope`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/validation.ts#L26-L34)。运行时接收相对工作区的路径，会把反斜杠转为斜杠，去掉一层开头的 `./` 和结尾的斜杠，再拒绝绝对路径、空段、点段和上级目录。直接调用 `filepath.Clean` 会把一些本来该拒绝的写法悄悄修好。小练习从已通过这一步的路径开始。

[`scopesOverlap`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-view.ts#L12-L14) 只比较字符串。[`projectTaskView`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-view.ts#L36-L46) 遍历当前有效的写入者。读到 [`writeScopeWarnings`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src/task-view.ts#L47-L58) 时，问自己这个值应不应该写进 B 的日志。A 的进度随时可能改变。若把旧提醒也存进去，A 完成时就得额外改写其他每张卡。

## 进阶实作　区分路径段和文本前缀

```sh
go run ./cmd/learn -deep 78
go test -overlay=./_deep78/overlay.json -v ./internal/team -run '^TestDeep78'
```

在 `_deep78/board.go` 重建 [`Overlap`](../go/internal/team/board.go)，用[进阶测试](../go/internal/team/deep78_test.go)检查。

对照 [Go 的 View](../go/internal/team/board.go) 和 [TypeScript 的 view](../ts/team-board.ts)。进阶例子再加回一条依赖。B 的第 5 版等 A，A 正在写重叠区域。只改 A 的状态，读 B 两次。

| B 的版本 | A 的状态 | B 的 ready | B 要协调的任务 |
| --- | --- | --- | --- |
| 5 | 执行中 | 假 | A |
| 5 | 已完成 | 真 | 无 |

试着移除 B 对 A 的依赖再回到第一行。B 现在可以开始，仍有重叠提醒。两者可以同时成立。路径声明没有锁住任何文件。真正写入时，仍要接受权限检查和[读取版本检查](29-observe.md)。

[77 前置任务也在等我，怎么找出那个环](77-blockers.md) ← [全书目录](README.md) → [79 翻到第二页，为什么又看到同一张任务卡](79-taskpage.md)
