# 146 工具参数为什么不能直接缩进

## 先在 Go 里丢一次顺序

打开工具详情时，读者想按模型传参的次序检查输入。用下面这个参数串做实验。

```json
{"z":1,"11":2,"a":3,"8":4,"z":5}
```

把它解到 `map[string]any` 再调用 `json.MarshalIndent`，会看到按键名排列的 `11,8,a,z`。如果改用 `json.Indent`，两次 `z` 又会原封不动地留下来。原版 DSH 显示的是 `8,11,z,a`，其中 `z` 的值为 5。这三个结果都能被解析，肉眼看起来也都很整齐，真正的差异发生在格式化之前。

在 `go` 目录运行

```sh
go run ./cmd/learn 146
go test -v ./_work -run '^Test146'
```

在 `_work/146_argorder.go` 补全 `DisplayKeys`。先读[用例](../go/learn/146_argorder_test.go)，再对照[参考实现](../go/learn/146_argorder.go)。

## 拆成存值和排队两个问题

1. 顺着词法顺序读入键。`seen` 第一次遇到 `z` 才把它放进切片，第二次只替换值。现在队列为 `z,11,a,8`。
2. `ParseUint` 能读出 `01` 的值，却无法告诉你原键是否为规范索引。把数值用十进制格式化回去，与原字面量逐字比较。把 `4294967295` 留给非索引这一组，它也是合法的普通属性名。
3. 用稳定排序把索引挪到前面，其余名字在比较时都相等，于是 `z` 仍排在 `a` 前面。把测试里的对象放进数组，每个新对象都需要自己的一组位置和值。

## 原版只用了几行，为什么 Go 要分层

[`renderEntry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L178-L192) 把工具参数交给 [`jsonArguments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L258-L266)。解析失败保留原文，解析成功交给 [`JSON.stringify`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/markdown.ts#L263-L266)。这一步已经带有 JavaScript 的对象枚举规则。[TS 版本](../ts/export-markdown.ts) 可以直接使用同类操作，Go 需要一边读 token 一边保存键序。

## 进阶实作　还原格式化时的字段枚举顺序

```sh
go run ./cmd/learn -deep 146
go test -overlay=./_deep146/overlay.json -v ./internal/sessionexport -run '^TestDeep146'
```

在 `_deep146/arguments.go` 重建 [`pretty`](../go/internal/sessionexport/arguments.go)，用[进阶测试](../go/internal/sessionexport/deep146_test.go)检查。

在 `pretty` 里检查无效输入能否完整退回。再给数字换成负零、给字符串加尖括号，观察格式化是否改变它们的含义。对过深的结构，课程 Go 选择退回原文。这里做的是人可读的展示，不把格式化后的参数再交给工具执行。下一章将把这一页通过本机连接发给读者。

[145 一段工具输出如何截断后面的回答](145-mdfence.md) ← [全书目录](README.md) → [147 下载前先问一句文件在不在](147-exporthead.md)
