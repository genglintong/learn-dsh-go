# 388 终端已经有答案为什么命令仍会失败

库存任务已经输出“七件”，这时服务端报告达到长度上限。脚本需要保留可见内容供检查，也需要知道这次执行没有正常完成。

在 `go` 目录运行

```sh
go run ./cmd/learn 388
go test -v ./_work -run '^Test388'
```

在 `_work/388_runexit.go` 补全 `RunExit`。先读[用例](../go/learn/388_runexit_test.go)，再对照[参考实现](../go/learn/388_runexit.go)。

## 动手跟一次状态变化

1. **等任务树稳定**。找到 `line := answer`。先等根任务和子任务都完成，再取最后的可见回答。小实验从这个时刻给出的字符串开始。
2. **正文独立交付**。找到 `return line, 0`。即使最后一步无法完整执行也要保留已经生成的可见内容，不能用退出状态直接替换它。
3. **按停止原因退出**。找到 `if reason == "completed"`。只有明确完成时才能让脚本进入成功分支，达到长度限制或没有终态都要返回失败。

## 原版 DSH 在哪里做这件事

- [`waitForTreeWork`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L409-L416) 先等根任务空闲，再等子树工作，醒来后复查状态与序号都没有改变。
- [`finish`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L323-L329) 最后一行绕过进度裁剪，原样交付完整正文和结束原因。
- [`io.exit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L420-L429) 刷新会话并检查错误，输出答案后再依据停止原因决定进程是否成功。

## 进阶实作　只结算一次并保留完整答案

```sh
go run ./cmd/learn -deep 388
go test -overlay=./_deep388/overlay.json -v ./internal/headless -run '^TestDeep388'
```

在 `_deep388/projection.go` 重建 [`Finish`](../go/internal/headless/projection.go)，用[进阶测试](../go/internal/headless/deep388_test.go)检查。

比较 `completed` 和 `max-tokens`。两次都有完整输出，只有第一次返回成功。原版等待整棵任务树并刷新会话，课程通过各自的等待与关闭逻辑收尾。不要凭文件非空判断成功。

对照 [TypeScript 的 `finish`](../ts/headless-output.ts) 和 Go 的 `Finish`，用同一段答案分别配上完成、达到上限和没有结束原因。

[387 每个字段都不长为何整条记录还会超限](387-linebudget.md) ← [全书目录](README.md) → [389 启动就失败时还该输出哪些信息](389-startupfail.md)
