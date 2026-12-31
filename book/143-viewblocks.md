# 143 导出一份能读的会话记录

## 先生成只有三行的笔记

上一章我们收到了命令回执。要交给另一位读者，回执本身还不够。读者需要知道最初的问题和最后的判断，日志里还有许多他根本用不到的内部记录。本章先写一个能在终端打开的导出器。

在 `go` 目录开一块临时空间。下面的演示只创建固定的练习数据，退出时清理那份输入，留下你指定的输出文件。

```sh
demo=$(mktemp -d)
go run ./cmd/export --demo --out "$demo/notes.md"
cat "$demo/notes.md"
```

你会看到 `# Untitled Session`、一个空行和 `> 6 × 7 = 42`。打开[演示数据](../go/cmd/export/main.go)的 `demoFiles`，还有一条反馈事件。直接遍历所有 `data` 并打印，就会连它一起交出去。先在纸上写下哪几类事件可以进入笔记，再往下做。

在 `go` 目录运行

```sh
go run ./cmd/learn 143
go test -v ./_work -run '^Test143'
```

在 `_work/143_viewblocks.go` 补全 `ExportBlocks`。先读[用例](../go/learn/143_viewblocks_test.go)，再对照[参考实现](../go/learn/143_viewblocks.go)。

## 为什么需要两个返回值

给 `ExportBlocks` 三个块。第一块显示 `price`，第二块是内部推理，第三块是附件 `unit.txt`。把切片里的每个类型写在左边，右边记下处理后留下的片段。

1. 文字非空才追加。遇到推理，不把任何字段拷进正文。
2. 把文件改写成 `[unit.txt]`，让读者知道当时有一个附件。最后用两个换行拼接，得到两个段落。
3. 把第三块换成工具请求。现在正文只剩 `price`。删除第三块再跑一次，文字完全相同。后一个场景可以结束回答，前一个还要等工具。用第二个返回值 `called` 保留这点差异。

## 原版 DSH 怎样选材

从 [`formatSessionMarkdown`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L65-L75) 看最后一个标题和可选路径，再到 [`visibleContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L205-L222) 找工具调用标记。[`labelName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L245-L255) 会把多余空白并起来，并转义右方括号。[`quote`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L240-L243) 逐行生成用户引用，连中间的空行都保留引用标记，否则第二段看起来就像助手在回答。

## 进阶实作　把不同类型的内容块投影成文字

```sh
go run ./cmd/learn -deep 143
go test -overlay=./_deep143/overlay.json -v ./internal/sessionexport -run '^TestDeep143'
```

在 `_deep143/markdown.go` 重建 [`visible`](../go/internal/sessionexport/markdown.go)，用[进阶测试](../go/internal/sessionexport/deep143_test.go)检查。

把 [TS 里的 content 与 turns](../ts/export-markdown.ts) 和 Go 的 `visible` 并排读。一个在上层判断是否发起调用，一个把标记随文字一起返回。正式版本还显示图片尺寸和字节数。试给名字放一个换行和右方括号，确认不会意外换段。课程默认省去本机路径，正文和工具参数仍可能含隐私。只对合成输入做练习，分享真实导出前要逐项检查。

[142 收到命令回执后还要不要等](142-cmdreceipt.md) ← [全书目录](README.md) → [144 先返回的结果为什么排在后面](144-toolpairs.md)
