# 260 去掉我的改动之后原价是多少

一个读者把茶的价格改成 15，点了“恢复默认”。程序把价格改回 7，他却说应该是 12。这两个人可能都记对了。7 是部署时已经存在的商品底价，12 是后来在这个配置目录里新增另一种商品时给的价格。我们需要问清楚按钮撤销的是哪一层动作。

在 `go` 目录运行

```sh
go run ./cmd/learn 260
go test -v ./_work -run '^Test260'
```

在 `_work/260_inherited.go` 补全 `InheritedPrice`。先读[用例](../go/learn/260_inherited_test.go)，再对照[参考实现](../go/learn/260_inherited.go)。

## 从最后一次改价往回找

把商品的来历拆成下面三步，再尝试撤销本层所有改价。

| 商品 | 本层引入 | 本层改动 | 恢复后 |
| --- | --- | --- | --- |
| 部署包里的蛋糕 | 无 | 7 改为 9 | 7 |
| 本层新增的茶 | 12 | 先改为 20，再改为 30 | 12 |

先用“上一行的值”作答，第二行会得到 20。再试试“删掉本层所有同名行”，茶会从列表里消失。保留建立商品的插入记录，暂时去掉后来的改价，再从底层重放。小练习只计算一个商品的价格，所以其他商品可以略过。真实实现要让其他行原封不动地继续生效。

## 进阶实作　重算一个条目的继承值

```sh
go run ./cmd/learn -deep 260
go test -overlay=./_deep260/overlay.json -v ./internal/profile -run '^TestDeep260'
```

在 `_deep260/editor.go` 重建 [`inherited`](../go/internal/profile/editor.go)，用[进阶测试](../go/internal/profile/deep260_test.go)检查。

## 为什么表格需要三个字段

在 [Go 编辑器](../go/internal/profile/editor.go) 的 `Configuration` 设断点，查看带同样表面价格的两个条目。`Inherited` 回答“撤销本层修改会剩什么”，`Override` 记录本层最后明确给的配置，`Inserted` 决定本层是否有资格移除整个条目。只保存最终价格无法推出这三个答案。

验收中给 `shelf` 增加一个部署层，再给 `tea` 写本层插入，最后统一改成 `edited`。两个当前值相同，恢复时一个得到 `from bundle`，另一个得到 `new`。把继承值改成当前值会同时破坏两行。

## 原版 DSH 怎样计算这张表

从 [`configuration`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L61-L82) 读表格字段。已有覆盖时走 [`inherited`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L86-L93)，它复制补丁中的目标行并只去掉 `config`，保留 `insert` 与其他属性。最后 [`composeEntries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L88-L93) 重新应用部署层和当前文档。一次性命令行选项不会成为永久底价，它们留给保存前的冲突检查。

[TypeScript 版本](../ts/profile.ts) 用 `structuredClone` 复制输入。Go 版本在 JSON 可表示的数据边界内复制。两端都应该能反复计算继承值而不改变下一次编辑的起点。

[259 同一个名字出现三次能改哪一个](259-editaddress.md) ← [全书目录](README.md) → [261 编辑器为什么不能顺手算个值](261-literalpatch.md)
