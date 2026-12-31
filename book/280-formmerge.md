# 280 为什么替换会让主题色变回蓝色

店铺原来的颜色是蓝色。你上周把它改成绿色，今天只想把分数改为 7。按下保存后颜色变回蓝色，该先查哪个函数？

在 `go` 目录运行

```sh
go run ./cmd/learn 280
go test -v ./_work -run '^Test280'
```

在 `_work/280_formmerge.go` 补全 `MergeSetting`。先读[用例](../go/learn/280_formmerge_test.go)，再对照[参考实现](../go/learn/280_formmerge.go)。

## 把两次保存并排写

| 操作前的三份对象 | 颜色 | 分数 |
| --- | --- | --- |
| 店铺继承值 | 蓝 | 4 |
| 当前配置 | 绿 | 6 |
| 这次提交 | 缺席 | 7 |

先用 `current` 复制出新 map，再把提交覆盖进去。得到绿、7，这是 `update`。第二次改用 `base` 作为复制来源，得到蓝、7，这是 `replace`。同一份请求内容，按钮表达的意图不同。

再让请求变成空对象。前者继续沿用全部当前键，后者撤销原来的在线覆盖。小练习里两份输入不应被修改。直接复用 `current` 做结果，第一次运行很可能对，接着再用同一份数据，才会发现“保存前”已经被改过。

## 进阶实作　按配置层合并对象

```sh
go run ./cmd/learn -deep 280
go test -overlay=./_deep280/overlay.json -v ./internal/settings -run '^TestDeep280'
```

在 `_deep280/path.go` 重建 [`Merge`](../go/internal/settings/path.go)，用[进阶测试](../go/internal/settings/deep280_test.go)检查。

## 真正的合并会遇到嵌套数据

进阶测试给商品加上名称和数量，再放入一个两项的列表。只提交数量和一个单项列表。名称应该保留，原来列表的第二项应该消失。对所有东西只做一层复制会丢名称，把列表也逐项合并则会多留一件商品。

原版 DSH 的 [`mergeLayers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L175-L186) 只在两边都是普通对象时递归。[`update`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L348-L351) 把当前值交给它，[`replace`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L358-L361) 则明确跳过当前值，让继承层接手。对照 [TypeScript 合并](../ts/settings-path.ts) 与 [设置服务](../ts/settings.ts)，注意原版传入的是经过筛选的原始配置。显示出来的缺省值还没写进用户补丁，不能顺手把每一项都抄回去。

以后看到“只改一项却重置了别的控件”，先打印本地假数据中所选的操作名，再查合并的第一份输入。只追最后那个 `map` 很难反推起点。

[279 只写输入框怎样表示已填写](279-secretslots.md) ← [全书目录](README.md) → [281 为什么数组末尾有时可以写](281-slotindex.md)
