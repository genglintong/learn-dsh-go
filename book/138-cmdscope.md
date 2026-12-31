# 138 同名命令为什么会失去中文别名

## 两个窗口看到的 goal 一样吗

全局注册了一个叫 `goal` 的命令，身份写作 `builtin.goal`。给窗口 A 的 Agent 再注册一个同名本地命令，窗口 B 保持原样。现在在两个窗口分别输入 `/目标`。如果直接把中文替换成字符串 `goal`，A 里那个本地命令就意外获得了中文入口。

在 `go` 目录运行

```sh
go run ./cmd/learn 138
go test -v ./_work -run '^Test138'
```

在 `_work/138_cmdscope.go` 补全 `VisibleGoal`。先读[用例](../go/learn/138_cmdscope_test.go)，再对照[参考实现](../go/learn/138_cmdscope.go)。

## 用两张表构造当前视图

在 Go 中，一个 `map[string]string` 就能模拟名字到身份的映射。先把全局表复制到空表，然后覆盖同名局部项。不要在传入的全局表上直接赋值，另一个窗口仍在使用它。

| 时刻 | A 可见的 goal 身份 | B 可见的 goal 身份 | 中文别名在 A |
| --- | --- | --- | --- |
| 注册全局命令 | `builtin.goal` | `builtin.goal` | 命中 |
| A 注册同名命令 | `custom` | `builtin.goal` | 找不到 |
| 释放 A 的注册 | `builtin.goal` | `builtin.goal` | 恢复 |

1. 英文精确命中时保留该条目。它可以是自定义命令。第 139 章还会判断 SDK 是否接收这类定义。
2. 找不到同名条目时，用身份找原版。把全局名字换成 `aim`，保留身份，输入 `目标` 应返回 `aim`。
3. 用两个名字指向相同身份。Go 遍历 map 的顺序没有保证，保留最小名字就能复现按名称排序后取第一项的行为。

## 原版 DSH 把作用域放在哪里

[`register`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L284-L291) 返回一个释放函数。调用 [`view`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L469-L472) 时再针对接收者合并定义。沿 [`resolveCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/builtin.ts#L38-L49) 看精确查找和别名后备，最后由 [`builtinCommandName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/builtin.ts#L24-L30) 检查真实的 `definitionId`。练习里的短字符串对应正式实现的 `@deepseek-ai/dsh-command-goal`。

## 进阶实作　沿有效目录解析命令身份

```sh
go run ./cmd/learn -deep 138
go test -overlay=./_deep138/overlay.json -v ./internal/commands -run '^TestDeep138'
```

在 `_deep138/registry.go` 重建 [`resolve`](../go/internal/commands/registry.go)，用[进阶测试](../go/internal/commands/deep138_test.go)检查。

试着把释放函数改成无条件按名字删除。注册、释放、再注册、再次调用旧释放函数，新命令就消失了。Go 保留本次登记的对象指针，比较一致才删除。[TS 的 register](../ts/commands.ts) 对同一个定义对象做身份比较。[原版组件实验](../tests/commands-official.mjs) 真的创建了一个 Agent 作用域再释放。课程控制器只公开查询和执行，动态注册由进程内代码负责。

[137 斜杠后面到底读到哪里](137-slashline.md) ← [全书目录](README.md) → [139 为什么斜杠文字也能发给模型](139-queryroute.md)
