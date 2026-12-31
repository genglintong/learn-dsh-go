# 261 编辑器为什么不能顺手算个值

你只改默认模型，保存后却发现另一个插件的路径设置坏了。查看原配置，那一行带着 `!!js` 标签。把它读成普通字符串再写回，标签丢了。把表达式当场算出来再保存，又会把运行时才知道的值钉死在文档里。编辑器怎样做到两件事都不发生？

在 `go` 目录运行

```sh
go run ./cmd/learn 261
go test -v ./_work -run '^Test261'
```

在 `_work/261_literalpatch.go` 补全 `ReadSetting`。先读[用例](../go/learn/261_literalpatch_test.go)，再对照[参考实现](../go/learn/261_literalpatch.go)。

## 让数据保留自己的身份

把同一串 `2 + 3` 分别交给普通文本标签和符号标签。不要运行里面的内容。用三个返回值表示原文、是否带符号标记和是否支持该类型。

| 输入 | 原文 | 符号 | 可接受 |
| --- | --- | --- | --- |
| `"2 + 3"` | 2 + 3 | 否 | 是 |
| `!!js 2 + 3` | 2 + 3 | 是 | 是 |
| `!other 2 + 3` | 无 | 否 | 否 |

先让两个第一列都返回字符串，观察测试为何还要检查第二个返回值。读回原文只能说明文字没丢。等下一位操作者重开文档，它还需要知道该把这个值当作哪种节点。

## 进阶实作　安全读写符号表达式

```sh
go run ./cmd/learn -deep 261
go test -overlay=./_deep261/overlay.json -v ./internal/profile -run '^TestDeep261'
```

在 `_deep261/document.go` 重建 [`decodeNode`](../go/internal/profile/document.go)，用[进阶测试](../go/internal/profile/deep261_test.go)检查。

## 从一片叶子到整棵树

在 `decodeNode` 的标量分支把符号包装成只含 `__jsExpr` 的对象。映射节点两两读取键和值，遇到重复键就拒绝。序列节点逐个递归处理。再沿 `encodeNode` 反方向走，只有单独的标记对象才能重建标签。对照 [TS 的文档解析和回写](../ts/profile-document.ts)。

```sh
go test -v ./internal/profile -run '^(TestDeep261Symbol|TestProfileSymbolic)$'
```

第二个用例保留一个与模型无关的路径表达式，只改模型，重读时同时检查标记与内容。完整实验在临时目录进行，不需要拿本机配置试验。

## 原版 DSH 在编辑时读到什么

找到配置编辑器的 [`parseDocument`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L255-L260)，它保留 YAML 节点。[`customTags`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L255-L257) 告诉解析器这里按原文读符号，回写时再由 [`__jsExpr`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L262-L267) 相关分支恢复标签。课程对输入做了更窄的限制，拒绝锚点、未知标量标签和多文档输入。这里验证的是表达式在编辑时可以来回保存，完整插件启动阶段如何求值仍是另一件事。

[260 去掉我的改动之后原价是多少](260-inherited.md) ← [全书目录](README.md) → [262 重置价格为什么旧值又冒出来了](262-resetpatch.md)
