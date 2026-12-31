# 290 插件列表错在第几层

上一章让界面改了默认模型。现在有两个同事都用这个模型，一个盘点货架，只能读文件，另一个整理任务，只能写待办。要不要再启动一套服务？

先把这个问题拆成两层。宿主安装了哪些工具是一层，每个会话从中选择哪一组又是一层。这里把可以按名字选择的一组插件称为**预设**。它可以带工具、角色说明和局部服务。本单元先写一张能验证的清单，再把它接进真实的模型请求。

在 `go` 目录运行

```sh
go run ./cmd/learn 290
go test -v ./_work -run '^Test290'
```

在 `_work/290_presetshape.go` 补全 `BrokenPresetRow`。先读[用例](../go/learn/290_presetshape_test.go)，再对照[参考实现](../go/learn/290_presetshape.go)。

## 把外层第二行展开

拿纸画出这份清单。第一行是盘点插件，第二行是一个组。组的第二行只有参数，没有插件名。

```yaml
- name: stock
- name: cordis:group
  group: true
  config:
    - name: price
    - config: {}
```

1. 最外层进入循环时，第一项的下标是 0。把它加一后报告给读配置的人。
2. 第二项有名字，先别判定整行合法。遇到组，再用同一个函数检查子列表。
3. 在里面找到缺名行，带着 `row 2` 回来。外层补上自己所在的行，最后显示 `row 2 row 2`。

把普通行的 `config` 换成数字再试。普通插件可能确实需要一个数字，结构检查不应替它判断参数类型。反过来，组的 `config` 必须是列表。用一条对所有行都生效的规则会在其中一种输入上出错。

## 进阶实作　保留嵌套组里的第一处错误

```sh
go run ./cmd/learn -deep 290
go test -overlay=./_deep290/overlay.json -v ./internal/preset -run '^TestDeep290'
```

在 `_deep290/definition.go` 重建 [`problemAt`](../go/internal/preset/definition.go)，用[进阶测试](../go/internal/preset/deep290_test.go)检查。

## 走进原版的第一道检查

原版 DSH 在 [`PresetDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/definition.ts#L5-L12) 分开规定外层编号和子项。[`entryListProblem`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/definition.ts#L18-L28) 从未知输入开始，先排除非列表和非对象，再检查名字。组内的 [`nested`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/definition.ts#L29-L38) 一旦得到错误就原路返回。Go 的小实验用结构体让编译器替你排除部分情况，进阶版故意改用 `any`，重现从配置读到杂乱形状的情况。

对照 [TypeScript 的递归检查](../ts/preset.ts)和[公共输入](../tests/fixtures/presets.json)。把 `broken` 的内层补上合法名字，原来的结构错误会消失。如果名字没有对应插件，下一步挂载仍会失败。记住这两个检查的位置，后面我们会让一条坏声明留在菜单里供人修复。

[289 怎样让调用者知道该刷新还是改输入](289-formremote.md) ← [全书目录](README.md) → [291 关掉整组之后子项还能打开吗](291-presetstate.md)
