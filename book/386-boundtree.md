# 386 嵌套的工具输入怎样限制大小和深度

工具请求有个很长的键，值是一层数组，里面还可能嵌套对象。只限制最外层的正文，键和深层字段仍会无限变长。

在 `go` 目录运行

```sh
go run ./cmd/learn 386
go test -v ./_work -run '^Test386'
```

在 `_work/386_boundtree.go` 补全 `PreviewTree`。先读[用例](../go/learn/386_boundtree_test.go)，再对照[参考实现](../go/learn/386_boundtree.go)。

## 动手跟一次状态变化

1. **键也是字符串**。找到 `out[cut(k)]`。对象有时把很长的名称放在键上。这里键和值采用相同的字节限制，原对象留给真正的处理者。
2. **容器消耗一层预算**。找到 `if depth <= 0`。容器深度和字符串字节是不同限制。累计到允许的层数后，用标记代替更深的数组或对象。
3. **保留值的原有类型**。找到 `return out`。按原始形状构造新的预览对象。未被裁剪的数字仍然是数字，不能为了显示方便把所有值都改成字符串。

## 原版 DSH 在哪里做这件事

- [`boundKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L59-L66) 键也是字符串，超长的字段名同样会让行预算失效，并且需要标记。
- [`MAX_DEPTH`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L75-L83) 到达深度阈值的数组替换成标记，其他数组保持元素出现的原始顺序。
- [`Object.create`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/json-stream.ts#L85-L99) 采用没有原型的容器复制对象的每一项，同时递归处理键和值。

## 进阶实作　递归处理对象键与多层数组

```sh
go run ./cmd/learn -deep 386
go test -overlay=./_deep386/overlay.json -v ./internal/headless -run '^TestDeep386'
```

在 `_deep386/bound.go` 重建 [`bounded`](../go/internal/headless/bound.go)，用[进阶测试](../go/internal/headless/deep386_test.go)检查。

把练习里的深度从二改成一，确认数组整个被标记替换。真实实现的阈值是 64，进阶测试还用一个名为 `__proto__` 的普通字段检查 TS 能否如实保留它。

对照 [TypeScript 的 `boundLine`](../ts/headless-output.ts) 和 Go 的 `bounded`，把超长键、中文值、数字和过深数组放入同一个对象。

[385 截断一条中文进度时边界该落在哪](385-utf8budget.md) ← [全书目录](README.md) → [387 每个字段都不长为何整条记录还会超限](387-linebudget.md)
