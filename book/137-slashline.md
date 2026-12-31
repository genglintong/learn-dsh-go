# 137 斜杠后面到底读到哪里

## 一个字符就能改变接收者

终端里的 `pwsh` 是模型可以调用的工具。输入框中的 `/goal` 则可能是用户交给宿主的指令。宿主指承载 Agent 的程序，例如编辑器或命令行。如果两条路径都做成“看到斜杠就执行”，模型回复里的一段示例也可能被当作用户操作。

这次只处理用户明确提交的命令行。先在纸上把 `"/goal\t42 "` 切成两段。注意开头的斜杠、制表符和最后一个空格。你希望处理器收到 `"42"` 还是 `"\t42 "`？

在 `go` 目录运行

```sh
go run ./cmd/learn 137
go test -v ./_work -run '^Test137'
```

在 `_work/137_slashline.go` 补全 `RawSlash`。先读[用例](../go/learn/137_slashline_test.go)，再对照[参考实现](../go/learn/137_slashline.go)。

## 一次扫描和两次切片

1. 先看第 0 个字节，要求它就是 `/`。若先 `TrimSpace`，原本带前导空格的文字会越过这道检查。
2. 从第 1 个字节起检查名字。首位只能是 `a` 到 `z`。后面还可以有数字、短横线和下划线。这部分只认 ASCII，逐字节检查就够了。
3. 碰到空格、制表符、换行或回车就停。设停下的位置是 `i`，名称取 `line[1:i]`，参数取 `line[i:]`。后者保留分隔符，参数里的汉字仍然完整。

| 输入的 Go 字面量 | 得到的名字 | 得到的参数 |
| --- | --- | --- |
| `"/goal"` | `goal` | 空串 |
| `"/goal\t42 "` | `goal` | `"\t42 "` |
| `"/goal\u300042"` | 无 | 无 |
| `"/目标 42"` | 无 | 无 |
| `"/x-1_b 价格"` | `x-1_b` | `" 价格"` |

故意换成 `strings.Fields` 再跑一次。它会合并空白，切掉末尾空格，还会认全角空格。调用方此后无从知道原文用了哪一种分隔符。把裁剪推迟到具体命令的处理器里。

## 原版 DSH 的三个关口

在 [`parseCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L125-L132) 找只消费名字的正则表达式。向下读 [`normalizeDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L179-L196)，插件登记时也检查名字，避免注册无法输入的条目。最后跟到 [`execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands/src/index.ts#L360-L374)，读出名字以后仍要查询当前目录、检查取消状态。名字合法且未知时，原生服务返回未命中，不会先写一条失败记录。

## 进阶实作　逐字切开原始命令行

```sh
go run ./cmd/learn -deep 137
go test -overlay=./_deep137/overlay.json -v ./internal/commands -run '^TestDeep137'
```

在 `_deep137/registry.go` 重建 [`Parse`](../go/internal/commands/registry.go)，用[进阶测试](../go/internal/commands/deep137_test.go)检查。

正式 Go 版用正则校验名字，练习用字节循环，向 [TS 的 raw](../ts/commands.ts) 核对五组输入。再试 `/x-1_b 价格`，即使解析成功，课程默认也没有这个命令。下一章负责判断它是否存在。

[136 失败、截断和重开终端是三个决定](136-shellresult.md) ← [全书目录](README.md) → [138 同名命令为什么会失去中文别名](138-cmdscope.md)
