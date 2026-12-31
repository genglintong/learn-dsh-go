# 375 已有任务时不要等一个永不结束的管道

脚本已经提供了 `查库存`，但标准输入没有关闭。如果无条件读到文件末尾，脚本会一直卡在发请求之前。

在 `go` 目录运行

```sh
go run ./cmd/learn 375
go test -v ./_work -run '^Test375'
```

在 `_work/375_taskpipe.go` 补全 `InputTask`。先读[用例](../go/learn/375_taskpipe_test.go)，再对照[参考实现](../go/learn/375_taskpipe.go)。

## 动手跟一次状态变化

1. **终端还是管道**。找到 `if task != "-"`。小实验约定短横线代表管道，命令行已有任务时直接交给后续流程，不去等输入关闭。
2. **检查读者剩余字节**。找到 `raw, err := io.ReadAll`。用带游标的字符串读取器观察数据是否真的被消耗。直接任务不能提前耗尽管道。
3. **正文原样交给模型**。找到 `return text, strings.TrimSpace`。清理首尾空白只用于判空。答案展示引号和换行转义，便于检查末尾是否丢了换行。

## 原版 DSH 在哪里做这件事

- [`stdinIsTty`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L125-L128) 交互终端没有提供正文时直接提示用法，管道输入留给运行器继续处理。
- [`readStdin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L330-L332) 只在没有指定任务或明确用了短横线时等候标准输入，其他任务直接使用。
- [`task.trim`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L330-L337) 读取完成后再拒绝纯空白，模型选择和实际会话创建发生在这一步之后。

## 进阶实作　按需读取并保留输入的换行

```sh
go run ./cmd/learn -deep 375
go test -overlay=./_deep375/overlay.json -v ./internal/headless -run '^TestDeep375'
```

在 `_deep375/args.go` 重建 [`ReadTask`](../go/internal/headless/args.go)，用[进阶测试](../go/internal/headless/deep375_test.go)检查。

给直接任务传一个空的读取器引用，再给管道任务传入多行文本和一个故障读取器。第一个必须完全不读，第二个保留末尾换行，第三个应交还错误。小练习将省略任务归一为 `-`，实际解析还会检查终端。

对照 [TypeScript 的 `readTask`](../ts/headless-args.ts) 和 Go 的 `ReadTask`，在不读正文、读取多行管道和读失败之间选择。

[374 任务里有横线时命令该怎么拆](374-taskwords.md) ← [全书目录](README.md) → [376 能否写文件和能否请求批准分开算](376-policytext.md)
