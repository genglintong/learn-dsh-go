# 435 下一页凭什么从这里继续

编辑器每次显示两条记录。昨天的最后一行是 `b`，创建时间为 20。今天翻到第二页时，库中已经多了一条新记录。若客户端传“跳过两条”，昨天的 `b` 可能再次出现。

先不做分页，先定义下一次请求如何准确指回昨天看到的位置。这个位置称为**游标**，只需要时间和标识两个字段。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 435
go test -v ./_work -run '^Test435'
```

打开 `_work/435_acpkey.go`，补全 `ReadDeskKey`。先读[测试输入和预期](../go/learn/435_acpkey_test.go)，再核对[参考实现](../go/learn/435_acpkey.go)。

## 第三步　手工做一次往返

取 `[20,"b"]`，编码成 UTF-8 字节，再做无填充的 Base64URL 编码。客户端只负责原样保存这个字符串。后端读回时按以下次序拆开它。

1. 使用 `base64.RawURLEncoding.Strict()`。遇到错误立即结束，避免拿解码器给出的部分字节继续处理。
2. 用 `[]json.RawMessage` 保留字段的原始表示，先检查长度再分别解码。换成 `[2]any` 时，Go 的 JSON 解码器会忽略多出的第三个元素。试着运行这个反例。
3. 检查时间在 0 到 `2⁵³−1` 之间。Go 的 `int64` 能装更大的值，另一端的 JavaScript 数值却可能让两个相邻的时间变成同一个数。
4. 按相同顺序重写 JSON 和游标，再与输入逐字节比较。只有返回的布尔值为真时才能使用位置。

## 用反例检查实现

在逗号后加一个空格，再对整串编码。解码器、JSON 解析器和字段校验都会成功。最后一次重写却得到较短的文本。这个差异解释了为什么“能解开”仍不足以当作协议中的可续读位置。

再把时间换成 `null`。Go 对非指针整数解码时可能保留零值。规范化复查会发现原文写的是 `null`，重写出来却是 0。

## 原版 DSH 怎样处理这一步

- [`encodeSessionListCursor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L493-L495)　原版写入时间和标识，顺序不可对调。观察字母表与末尾填充字符。
- [`decodeSessionListCursor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L468-L483)　数组长度、标识类型和安全整数三类条件分别防止什么错误？用不同语言对照数值范围。
- [`canonical`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L484-L490)　把一份能成功解析的 JSON 改成多一个空格。查找原版再次编码的位置和对外统一的错误。

基础题的 `json.Marshal` 对普通编号足够。原版按 JavaScript 字符串规则编码，遇到尖括号时与 Go 默认转义方式有区别。进阶版使用项目的 `wiretext.JSON`，与 TS 的 `JSON.stringify` 核对。游标可以被重新构造，访问范围仍须由下一章的会话筛选决定。

## 进阶实作　下一页凭什么从这里继续

```sh
go run ./cmd/learn -deep 435
go test -overlay=./_deep435/overlay.json -v ./internal/acp -run '^TestDeep435'
```

编辑 `_deep435/session.go` 中的 `decodeCursor`。检查[进阶断言](../go/internal/acp/deep435_test.go)，再对照 [Go 运行时](../go/internal/acp/session.go)和 [TypeScript 的 `position`](../ts/acp.ts)。

给 `decodeCursor` 加断点，跟踪含 `<柜台>` 的例子。先换成普通的 `json.Marshal`，观察两个编码后的字节串在哪里分叉。再把非法位置传给 `session/list`，预期得到 `-32602`，调用方可以清空游标重新翻页。不能悄悄当作第一页，否则列表会反复显示开头两条。

[434 同一间店换了路径还能恢复吗](434-acpdir.md) ← [全书目录](README.md) → [436 插入新会话以后翻页会不会重复](436-acppage.md)
