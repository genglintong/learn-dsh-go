# 125 哪些内容应该进入检索文档

## 为什么有六行事件，只有五份搜索文档

上一章靠序号找到了被替换的消息。现在从相反方向出发，把每行变成可以搜索的文本。第一版很容易写成 `json.Marshal(event)`。试着预测用户搜 `pending`、`sourceEventSeqs`、`app` 时，哪些命中真的有帮助。

```sh
go run ./cmd/query --demo <<'END'
{"method":"filterEvents","params":{"sessionId":"alpha","filters":[{"kind":"text","text":"app"}]}}
{"method":"searchEvents","params":{"sessionId":"alpha","query":"app"}}
END
```

在 `go` 目录运行。第一行是文本包含，得到 `[0,2,3,4,5]`。第二行走全文分词，没有一个独立词项叫 app，命中为空。第 4 行待办虽然不在屏幕上，仍然能搜到内容。第 1 行种子结束标记只有元数据。

在 `go` 目录运行

```sh
go run ./cmd/learn 125
go test -v ./_work -run '^Test125'
```

在 `_work/125_extracttext.go` 补全 `IndexWords`。先读[用例](../go/learn/125_extracttext_test.go)，再对照[参考实现](../go/learn/125_extracttext.go)。

## 从一条消息拿出需要的三行

1. 给回答放入三个块。推理块里有一小段内部草稿，文字块里是 ` apple `，工具块是 `read` 和 `{}`。先用白名单只收文字，你会看见一行 apple。
2. 让工具调用分两行贡献名字和参数。对每一项去掉首尾空白，过滤空行再拼。此时能找到 read，又不会把所有结构字段误收为正文。
3. 删除文字和工具块。正确结果是空字符串，跳过索引写入。`listEvents` 仍能找到那次回答，`readEvent` 还能按需返回原始内容。能拿到原始事件的人仍须被授权。

## 原版 DSH 选择哪些材料

[`buildSessionEventSearchDocuments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/documents.ts#L36-L55) 先保留回去的地址，再交由 [`extractSessionEventText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/extraction.ts#L15-L43) 按事件类型选择字段。[`blockText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-query/src/extraction.ts#L70-L83) 处理具体内容块。工具错误名和错误码有排查价值，整段内部错误对象不会被一股脑写入。结束原因为异常时，部分错误消息仍会参与索引。

查看 [Go 的 Extract](../go/internal/sessionquery/projection.go) 与 [TS 的 extract](../ts/query-projection.ts)，分别圈出 `tool/result` 和 `todo/write`。参数本身可能含用户数据，所以「没有收推理块」不等于「索引可以公开」。带 `--index` 的持久文件仍然要和原始会话一样妥善保管。

## 进阶实作　按事件类型选取语义文本

```sh
go run ./cmd/learn -deep 125
go test -overlay=./_deep125/overlay.json -v ./internal/sessionquery -run '^TestDeep125'
```

在 `_deep125/projection.go` 重建 [`Extract`](../go/internal/sessionquery/projection.go)，用[进阶测试](../go/internal/sessionquery/deep125_test.go)检查。

在测试里给未知事件附上一个形状正确的 `content` 字段。若它出现在结果里，检查兜底分支是否直接序列化了整个事件。再用 `go test ./internal/sessionquery -run '^TestDeep125'` 单独核对参考答案。

[124 被谁替换和被谁引用是两种问题](124-causechain.md) ← [全书目录](README.md) → [126 为什么七个范围会超出查询上限](126-querycost.md)
