# 59 一行 JSON 什么时候才算一次命中

试着在这个字符串里找出路径、行号和代码。

```text
a:1.go:9:  return "x:y"
```

如果路径和文本都可能带冒号，按 `:` 分割后很难知道数字 1 到底属于哪一段。上章启动 `grep` 时特意加了 `--json`。这一章看看付出的额外字节换来了什么。

在 `go` 目录运行，先读 [Test59](../go/learn/59_record_test.go)，再打开 `_work/59_record.go`。

```sh
go run ./cmd/learn 59
go test -v ./_work -run '^Test59'
```

## 第一步　先数记录，再数命中

下面用缩小的输入保留一次搜索的骨架。一行是一个 JSON 值。

```json
{"type":"begin"}
{"type":"match","data":{"path":{"text":"a:1.go"},"line_number":9,"lines":{"text":"  return 7\r\n"}}}
{"type":"end"}
{"type":"summary"}
```

先写一个循环，给每行分类。期望依次得到 `skip → keep → skip → skip`。如果直接把四行作为一个 JSON 对象解码，第一行后还有其他值。若看到 `begin` 没有行号就报错，任何正常文件都会失败。

原版 DSH 的 [`parseGrepMatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L171-L179) 在行之间循环，[`parseRecord`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L136-L161) 先看类型，只有 `match` 需要完整的命中载荷。Go 基础练习把两类非成功情形写成不同状态。`skip` 可以继续，`invalid` 要整次报错。删除中间那行最后一个右花括号再跑，不能退化为“找到 0 项”。

## 第二步　空文本也有证据

打开 [Go 参考实现](../go/learn/59_record.go) 的局部结构体。为什么把 `Text` 写成 `*string`？

| `lines` | 解码后 | 应交付什么 |
| --- | --- | --- |
| `{"text":""}` | 指针非空，指向空串 | 合法的空行 |
| `{"text":"  return 7\r\n"}` | 指向带换行的字符串 | 只去掉最后的 CRLF，保留两个缩进空格 |
| `{"bytes":"//8="}` | 只有字节字段 | `(line is not valid UTF-8)` |
| `{}` | 两个指针都为空 | 数据损坏，拒绝整次查询 |

把 `strings.TrimSpace` 换入你的实现，缩进会消失。改成先检验末尾有没有换行符 `\n`，有才去掉它和它前面的一个 `\r`。单独以回车结尾的内容要保留。二进制占位文本也不应该被拿去做精确的旧串替换。

## 第三步　区分命中总数和预览长度

真实检索只保留有限行。原版 [`retainGrepMatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L317-L324) 会统计收到的每个命中，然后保留最前面的若干行。每一行又有自己的字节上限。沿 [`previewLine`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L297-L307) 看一次 `X中😀end` 的前六字节。

| 读完 | 累计字节 | 六字节内可否完整保留 |
| --- | --- | --- |
| `X` | 1 | 可以 |
| `中` | 4 | 可以 |
| `😀` | 8 | 放不下，停在上一个边界 |

结果是 `X中 (line truncated)`。后面的说明额外添加，预算约束的是命中内容。三行只显示两行时，标题还需要告诉模型总共有三行。截掉单行末尾和省略整条命中是两件不同的事。

原版 [`formatGrepMatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L193-L207) 按文件组织模型正文。Go 的 [Group 与 grepBody](../go/internal/search/render.go) 用切片保留文件首次出现顺序，用 map 把后续命中放回对应下标。不能简单遍历 Go 的 map 决定展示次序。对照 [TS 实现](../ts/search-format.ts)，看看 JS 的 `Map` 在哪里同时承担了这两个职责。

## 进阶实作　解码真正的命中行

```sh
go run ./cmd/learn -deep 59
go test -overlay=./_deep59/overlay.json -v ./internal/search -run '^TestDeep59'
```

[进阶测试](../go/internal/search/deep59_test.go) 要求补 [parseMatch](../go/internal/search/render.go)。先解码记录类型和 `json.RawMessage`，跳过非命中事件，再解码具体字段。分别返回“保留吗”和“失败原因”。测试会用带冒号的路径、单独的回车、空串、字节行以及缺字段的对象检查每一处。

试着把坏记录放在两条好记录后面。检查外层 `grep` 在何处返回 `SEARCH_FAILED`。即使前两条已经入切片，也不能把它们作为完整答案交给模型。

**对照的限度**　基础题把缺少 `type` 的记录视为无效。原版会跳过类型不等于 `match` 的对象，Go 进阶版也这么处理。真实 `rg` 输出的整数行号是本课的输入范围。任意手造的非整数或错误类型字段，两个解码器给出的细分错误文字未逐种核对。

[58 没搜到、搜失败和结果不完整怎么分](58-exitcode.md) ← [全书目录](README.md) → [60 只有四个位置，怎样让更多目录被看见](60-sample.md)
