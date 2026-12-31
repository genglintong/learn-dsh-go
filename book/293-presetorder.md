# 293 可选列表的第一项就是默认吗

货架是日常工作，礼品是节日临时入口。想把礼品置顶，又希望按回车创建的会话仍用于盘点。若用列表第一项推断默认选择，运营同事每调一次顺序就会换掉新会话的工具。

在 `go` 目录运行

```sh
go run ./cmd/learn 293
go test -v ./_work -run '^Test293'
```

在 `_work/293_presetorder.go` 补全 `PresetBefore`。先读[用例](../go/learn/293_presetorder_test.go)，再对照[参考实现](../go/learn/293_presetorder.go)。

## 用缺失值逼出比较规则

1. 给 `store` 填 0，`gift` 填 1。先看顺序号，货架靠前。
2. 把礼品也改成 0。两个编号不会相同，取编号较小的 `gift` 放前面。
3. 删除礼品的顺序字段。它排在所有有顺序的条目后，货架重新排到最前。

如果用普通 `int`，输入里没写顺序和明确填 0 都会落在零值上。用 `*int` 可以把未填写保留成 `nil`。先判断指针是否存在，再解引用。两个缺省值也要有次序，否则从映射转成数组后列表会随运行变化。

进阶测试把四个条目交叉比较，包括自己与自己。只测一对正向输入很容易遗漏相等返回正数、逆向仍然说自己更小等错误。

## 进阶实作　排序时区分零和未填

```sh
go run ./cmd/learn -deep 293
go test -overlay=./_deep293/overlay.json -v ./internal/preset -run '^TestDeep293'
```

在 `_deep293/registry.go` 重建 [`compareMetadata`](../go/internal/preset/registry.go)，用[进阶测试](../go/internal/preset/deep293_test.go)检查。

## 默认标签在比较器之外

读原版 DSH 的 [`diagnostic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L161-L171)。生成菜单时坏声明仍然有展示价值，用户需要看见失败的条目才能修。[`list`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L203-L215) 先生成各条记录，再按数字和编号排序。[`remoteExportList`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L220-L224) 才根据默认编号打上标记。

对照 [TypeScript 的 remoteExportList](../ts/preset.ts)与 Go 的 `List`、`compareMetadata`。上游用 `localeCompare` 处理相同顺序，Go 用字符串比较。这里对照的是小写英文编号，对大小写、重音和不同区域设置不能推断完全一致。

核对[公共夹具](../tests/fixtures/presets.json)和 `TestPresetRoster`。`gift` 的顺序是 1，`store` 的顺序是 2。打印列表时默认标记应留在第二行，即使第一行完全可用。

[292 换了语言还找得到同一个预设吗](292-presetlabel.md) ← [全书目录](README.md) → [294 指定一个失效的预设能退回默认吗](294-presetchoice.md)
