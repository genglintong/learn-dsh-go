# 249 先把一行模型配置读对

你给商店助手接上自己的模型，名字叫 `store-small`。供应方只承诺能读文字。你没写 `inputModalities`，同事则写了一个空数组。两份配置都没有列出图片。它们应该都能启动吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 249
go test -v ./_work -run '^Test249'
```

在 `_work/249_catalogentry.go` 补全 `CatalogInputs`。先读[用例](../go/learn/249_catalogentry_test.go)，再对照[参考实现](../go/learn/249_catalogentry.go)。

## 先保护原始输入

在纸上画三列，写上“字段在不在”“声明了哪些类型”“能否送进模型表”。把下面几行分别放进去。Go 里的 `nil` 切片和非空指针指向的零长切片都能做 `len` 运算，结果都是零。只判断长度就会把第一行误判成第二行。

| 本次声明 | 解析结果 | 原因 |
| --- | --- | --- |
| 字段省略 | `text` | 默认只发文字 |
| 空数组 | 拒绝 | 明确提供的能力必须非空 |
| `image, text` | 依次保留 | 两项都已知且不重复 |
| `text, text` | 拒绝 | 重复通常意味着合并有误 |

先写缺省分支，再循环检查每个名字。不要急着把所有项放进集合，集合可能悄悄消掉重复。用一个新切片依次追加，再改动输入的第一个元素。如果结果跟着变了，说明模型快照仍和原始配置共享内存。第一个测试会让这种实现失败。

## 进阶实作　校验完整的模型行

```sh
go run ./cmd/learn -deep 249
go test -overlay=./_deep249/overlay.json -v ./internal/discovery -run '^TestDeep249'
```

在 `_deep249/official.go` 重建 [`ParseModels`](../go/internal/discovery/official.go)，用[进阶测试](../go/internal/discovery/deep249_test.go)检查。

在 [Go 的解析器](../go/internal/discovery/official.go) 看清完整输入。它先分离行的标识，然后交给 [字段校验](../go/internal/discovery/resolve.go)。这里还有一层易错的复用。账号模型的局部覆盖允许空数组表示沿用已有能力，整张替换表没有可继承的那一行，所以必须在复用之前把空数组拦掉。后者显式填 `null` 也应报错。

## 原版 DSH 如何避免给纯文字模型套上图片预算

先看 [`catalogModel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts#L90-L95) 声明每一行接受的字段，再到 [`inputModalities`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts#L166-L178) 看函数直接被调用时如何重新检查。最后读 [`imageTargetBytes`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts#L203-L219) 所在的返回对象。有图片能力时才补目标大小，输入类型会另存一份。若只支持文字却声明图片预算，提前报错可以让问题留在启动阶段。

[TypeScript 实现](../ts/discovery.ts) 的 `parseModels` 也把完整行和局部覆盖分开校验。看[示例表](../examples/api-models.patch.yml)，把第二行的输入删掉仍可得到文字能力，换成显式空数组就不能通过。下一章把检查范围从一行扩展到整张表。

[248 一个会话退出时另一个提问怎么办](248-signouttask.md) ← [全书目录](README.md) → [250 为什么写空表会隐藏选项](250-replacecatalog.md)
