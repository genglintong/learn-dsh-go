# 373 解析还没成功怎样知道错误写到哪

输入 `--bad --json`，完整解析在第一个词就失败。若到最后才检查 JSON 开关，调用者会收到一行无法解析的普通文本。

在 `go` 目录运行

```sh
go run ./cmd/learn 373
go test -v ./_work -run '^Test373'
```

在 `_work/373_jsonflag.go` 补全 `WantsJSON`。先读[用例](../go/learn/373_jsonflag_test.go)，再对照[参考实现](../go/learn/373_jsonflag.go)。

## 动手跟一次状态变化

1. **从开头预扫选项**。找到 `for i := 0`。完整解析可能在第一个坏选项就失败。先用一遍轻量扫描选择错误应该出现的通道。
2. **辨别值与开关**。找到 `i++`。双横线之后按正文处理。会话标识等选项会消费下一个词，不能把取值再次当开关。
3. **确定参数错误的输出**。找到 `case "--json":`。如果真的请求了机器格式，启动错误也要能按行读取。预扫不负责把非法参数变合法。

## 原版 DSH 在哪里做这件事

- [`jsonRequested`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L84-L90) 在执行完整解析之前查看选项，遇到正文分界符就停止扫描。
- [`argument`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L86-L90) 跳过明确要求取值的选项，避免把一个恰好长得像开关的值当成指令。
- [`program.error`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L105-L115) 机器输出分支接管参数错误，限制错误行的大小并以非零状态退出。

## 进阶实作　解析失败之前选好错误通道

```sh
go run ./cmd/learn -deep 373
go test -overlay=./_deep373/overlay.json -v ./internal/headless -run '^TestDeep373'
```

在 `_deep373/args.go` 重建 [`JSONRequested`](../go/internal/headless/args.go)，用[进阶测试](../go/internal/headless/deep373_test.go)检查。

比较 `--session-id --json` 和 `--session-id=s --json`。前者的第二个词占据取值位置，后者已经在等号后取完值。把循环里的额外递增删掉，观察哪一项先报错。

对照 [TypeScript 的 `jsonRequested`](../ts/headless-args.ts) 和 Go 的 `JSONRequested`，用值位置、正文和未知开关检验机器输出模式。

[372 一条命令如何找到单次任务入口](372-oneshot.md) ← [全书目录](README.md) → [374 任务里有横线时命令该怎么拆](374-taskwords.md)
