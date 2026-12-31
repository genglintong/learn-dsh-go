# 235 模型标签只能放十二个什么

模型旁边需要展示一个“新版”标签。产品限制为十二个字素。可以先把字素理解为人眼认成一个字符的单位。给 `e` 加一个单独编码的重音，屏幕看上去是一个字母。用 Go 的 `len`、逐个遍历 rune 和按字素切分，会得到三种数量。

在 `go` 目录运行

```sh
go run ./cmd/learn 235
go test -v ./_work -run '^Test235'
```

在 `_work/235_modellabel.go` 补全 `SafeBadge`。先读[用例](../go/learn/235_modellabel_test.go)，再对照[参考实现](../go/learn/235_modellabel.go)。

## 先用可复现的输入选计量单位

打开测试中的 `pair`，它包含普通字母和一个组合重音。重复十二次，用 `len(raw)` 做上限判断会误删合法标签，改成 `len([]rune(raw))` 仍会误删。现在用 `uniseg.GraphemeClusterCount` 计数，再在结尾追加一个普通字符，后一个输入应当被丢弃。

过滤顺序也有影响。先检查控制字符，再去掉首尾空白。若先去空白，末尾换行可能被悄悄抹掉。含方向控制符的短文本同样要拒绝。基础题返回空串，表示界面不展示这枚标签。

## 进阶实作　保留模型并丢弃坏标签

```sh
go run ./cmd/learn -deep 235
go test -overlay=./_deep235/overlay.json -v ./internal/discovery -run '^TestDeep235'
```

在 `_deep235/listing.go` 重建 [`badgeText`](../go/internal/discovery/listing.go)，用[进阶测试](../go/internal/discovery/deep235_test.go)检查。

进阶测试还会给出单独的零宽字符、变体选择符和由多段组成的表情。先判断整段是否至少有一处可见内容。不能把每个不可见码点都删掉，连接表情的字符也可能位于一段有效文本中。对照 [TypeScript 的标签处理](../ts/discovery.ts)，它借助运行时的字素切分器。Unicode 数据版本可能不同，遇到新表情时要把具体字符加入同一份测试。

## 原版 DSH 怎样把展示问题局限在展示层

[`badgeText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L118-L125) 检查单个值，[`localizedBadgeText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L127-L145) 检查多语言表和英文回退，[`badgeOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L150-L167) 再给合法的标签配显示色调。读 [metadata 样例](../tests/fixtures/directory.json)。即使这一项出错，模型编号、上下文和可调用性也要保留。把坏标签直接当成坏模型，会让用户因为一行界面文案丢掉工作中的助手。

[234 旧客户端为什么看不见新模型](234-clientgate.md) ← [全书目录](README.md) → [236 模型改成纯文本时要清掉什么](236-modellayer.md)
