# 69 改完最后一项，为什么要重发整张任务清单

价格修复有三步，找定义、改公式、跑测试。第一步刚完成，模型只发来 `[{"content":"找定义","status":"completed"}]`。面板上还剩几行？按原版 DSH 的约定，答案是一行。改公式和跑测试都消失了。

这件事跟第 68 章有个有趣的联系。上次我们要保留多份历史结果，这次希望用户只看见最新的一份。日志里可以有很多次写入，当前清单却只取最近一次。

## 第一步　从一次错误更新开始

在 `go` 目录运行，先读 [Test69](../go/learn/69_checklist_test.go)，再打开 `_work/69_checklist.go`。

```sh
go run ./cmd/learn 69
go test -v ./_work -run '^Test69'
```

打开测试，`Todo.Task` 在真实接口里叫 `content`。先让旧清单只有一项 `keep`，给两行新输入，第一行是 `read`，第二行是带空格的 `" read "`。先预测用 `append(old, proposal...)` 会发生什么。

| 做到哪一步 | 临时清单 | 现在能给用户看的清单 |
| --- | --- | --- |
| 收到输入 | 空 | keep |
| 第一项通过 | read | keep |
| 第二项去空白后重复 | 丢弃 | keep |
| 改第二项为 test，重新提交 | read、test | read、test |

写 `ReplaceList` 时用 `make([]Todo, 0, len(proposal))` 存候选结果。Go 里 `old[:0]` 虽然长度也是零，后续追加却可能覆盖同一个底层数组。把测试末尾对 `old[0]` 的检查保留下来，试一次就知道这和业务正确性有什么关系。

## 第二步　把建议和硬限制分开

1. 逐项去掉首尾空白，拒绝空串。用处理后的文本当 `map` 键，状态不同也不能把同一项写两次。
2. 遇到 `in_progress` 累加，先不返回。全部看完再判定是否允许多个进行中的任务。这样前两项超额、第三项重复时，会先收到第三项的错误。
3. 成功时直接返回新表。提交空数组的意思是清空。判断测试中 `nil` 和 `[]Todo{}` 的区别，后者序列化后保留 `[]`。
4. 只提交一条 `pending`，预测是否成功。原版 [`describe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L85-L107) 建议串行工作时保持一个进行中，[`toTodoList`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L120-L140) 实际只拦下超过一个的情形。原版基础配置允许并行，[课程配置](../examples/todo.patch.yml)先把 [`allowParallelInProgress`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L68-L82) 设为假，方便观察拒绝路径。

对照[Go 参考实现](../go/learn/69_checklist.go)。练习假定字段类型和枚举合法，使用 Go 的 `TrimSpace`。运行时补上 JavaScript 去空白的细节。比如 `U+FEFF` 出现在最前面也要去掉。

## 第三步　把数据接到工具上

原版 [`parameters`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L174-L195) 声明每项需要 `content` 和 `status`。先跟 [`violations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/json-schema.ts#L560-L583)，形状错误会一起交付。比如第一项缺 `content`，第二项状态写成 `done`，修一次就可以一起改掉两处。再读 [`todo/write`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src/index.ts#L225-L248)。顺序是验证、写事件、按状态计数、产生回执。

[Go 的 Parse 和 Normalize](../go/internal/progress/list.go) 和 [工具注册](../go/internal/progress/tool.go) 刻意分开。前者在内存里验证，后者由宿主注入写入函数。看 [TS 实现](../ts/sdk-todo.ts) 时找到相同的 `await write(items)`。如果后置检查拒绝回执，写入依然存在，和[第 40 章](40-redact.md)的文件修改有同样的先后关系。

## 进阶实作　先验证再替换

```sh
go run ./cmd/learn -deep 69
go test -overlay=./_deep69/overlay.json -v ./internal/progress -run '^TestDeep69'
```

[进阶测试](../go/internal/progress/deep69_test.go)

补全 `Normalize`，在测试里分别打开和关闭并行开关。让前两项都在进行中，再给第三项首尾加空白，使它与第一项重复。先看到 `todos[2].content duplicates "A"`，修掉重复后才会收到并行限制。接着只发 `[]`，旧任务应全部消失。最后打开[三端同题](../tests/sdk-todo.mjs)，看一次写入如何同时留下完整事件和一行只含数量的模型回执。

[68 搜索结果存好以后，重启还能接着读吗](68-reopen.md) ← [全书目录](README.md) → [70 新回合面板空了，提醒为什么还记得上次的任务](70-turnscope.md)
