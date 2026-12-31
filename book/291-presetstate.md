# 291 关掉整组之后子项还能打开吗

货架组里有读文件、查单价两个插件。管理员临时关掉整个组，读文件这一行仍写着允许启用。若遍历到叶子便只看本行，读文件就会偷偷回来。

在 `go` 目录运行

```sh
go run ./cmd/learn 291
go test -v ./_work -run '^Test291'
```

在 `_work/291_presetstate.go` 补全 `PresetEnabled`。先读[用例](../go/learn/291_presetstate_test.go)，再对照[参考实现](../go/learn/291_presetstate.go)。

## 先把真假翻译成一句话

小实验里 `parent` 表示父组是否启用，`disabled` 表示本项是否禁用。一个说“开”，一个说“关”，两个布尔值容易看反。先沿着这三条路径各走一遍。

| 父组 | 本行 | 到达叶子时 |
| --- | --- | --- |
| 已关 | 有条件 | 关 |
| 条件未定 | 明确关闭 | 关 |
| 条件未定 | 没有限制 | 待定 |

第三种常出现在只读配置的界面。比如插件要根据宿主环境决定是否显示，检查工具并没有运行那个宿主。用 `false` 代替未知可能把插件放出来，用 `true` 又会把用户配置误报成手动禁用。

实现时先短路处理肯定关闭的情况，再检查任一层是否待定。最后才返回开。把两次判断交换，第二行就会报错。递归时每个子节点读父节点的结果，走完子树后，旁边另一个组还应拿到它自己的父状态。

## 进阶实作　传递启用状态时保留未知

```sh
go run ./cmd/learn -deep 291
go test -overlay=./_deep291/overlay.json -v ./internal/preset -run '^TestDeep291'
```

在 `_deep291/definition.go` 重建 [`inheritedEnabled`](../go/internal/preset/definition.go)，用[进阶测试](../go/internal/preset/deep291_test.go)检查。

## 对照两种表示方向

原版 DSH 的 [`disabledContribution`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/composition-inventory.ts#L96-L109) 可以把条件交给加载器，缺少求值环境时记成 `conditional`。接着 [`combineDisabled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/composition-inventory.ts#L120-L127) 在**禁用**方向上合并。最后 [`flattenRows`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/composition-inventory.ts#L147-L166) 递归进入组，把每个叶子的结果写成**启用**方向的 `enabled`。

[TypeScript 的 plan](../ts/preset.ts)和 Go 的 `flattenRows` 都保留未知。课程宿主不运行预设中的 JavaScript 表达式。明确关掉的子项可以跳过，剩余的未决条件会阻止挂载，清单仍能解释问题。

回到[公共夹具](../tests/fixtures/presets.json)里的 `mixed`，先算叶子有几行，再算实际贡献几个工具。两次计数可以不同。

[290 插件列表错在第几层](290-presetshape.md) ← [全书目录](README.md) → [292 换了语言还找得到同一个预设吗](292-presetlabel.md)
