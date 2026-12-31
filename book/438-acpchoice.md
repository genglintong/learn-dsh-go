# 438 切换模型后推理档位该跟谁走

编辑器显示两个下拉框。第一个切换模型，第二个选择推理强度。用户原先在 flash 上选了 `low`，现在改用 pro。直接覆盖结构体里的一个字段，看起来改对了模型，却可能把前一个模型的特殊档位一起带过去。

把界面动作拆成两条可以独立失败的协议请求。先练模型选择，进阶再处理第二个下拉框。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 438
go test -v ./_work -run '^Test438'
```

打开 `_work/438_acpchoice.go`，补全 `PickDeskModel`。先读[测试输入和预期](../go/learn/438_acpchoice_test.go)，再核对[参考实现](../go/learn/438_acpchoice.go)。

## 第六步　从当前有效状态推导新状态

令当前值为 `{api flash low}`，目录只返回 `pro`。将下面三种选择逐个放进同一个函数，每次都从原值开始。

| 客户端交回的值 | 应用后的状态 | 原因 |
| --- | --- | --- |
| `["api","pro"]` | api、pro、未指定 | 新模型稍后决定默认强度 |
| `["account","pro"]` | api、flash、low | 来源不在候选中 |
| `["api","flash"]` | api、flash、未指定 | 当前项仍能在界面表示 |

Go 的候选切片用了三下标表达式 `models[:len(models):len(models)]`，把容量收窄到长度。随后追加当前模型必然获得独立空间。传入 `rows[:1]` 时，原始数组第二格的哨兵 `reserved` 不应被覆盖。

## 用反例检查实现

先把失败分支改成返回零值。第二条错误选择之后，编辑器不能再显示之前的可用路由。只要把校验和安装分开，失败时直接返回原值，就不需要补偿写。接着删掉提供商这一维，看看同名选项如何穿过检查。

## 原版 DSH 怎样处理这一步

- [`modelValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/model-control.ts#L193-L195)　观察模型编号与提供商被放进同一个数组。只比较模型名字会把哪两个选择混淆？
- [`state`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/model-control.ts#L102-L134)　查找目录和当前值如何汇合。调用期间目录发生变化，也要能表示当前的选中状态。
- [`set`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/model-control.ts#L61-L91)　模型变更与档位变更各自依据哪组约束？跟到 resolveSelection，验证失败前不应提交新值。

原版从模型服务取可选项，还对同一连接上的修改排队。Go 在 `Select` 产生候选，`acpAgent.Select` 解析路由，最后持会话锁安装。TS 在 `choices` 里生成可选值及解析逻辑。练习的单提供商列表只覆盖这组固定目录，未囊括所有第三方模型动态发布的推理档位。

## 进阶实作　切换模型后推理档位该跟谁走

```sh
go run ./cmd/learn -deep 438
go test -overlay=./_deep438/overlay.json -v ./internal/acp -run '^TestDeep438'
```

编辑 `_deep438/model.go` 中的 `Select`。检查[进阶断言](../go/internal/acp/deep438_test.go)，再对照 [Go 运行时](../go/internal/acp/model.go)和 [TypeScript 的 `choices`](../ts/acp-input.ts)。

进阶题加入只允许 `off` 的情况。将合法和非法变更交错，检查拒绝后下一条合法请求仍能完成。从仓库根执行 `node --test --test-name-pattern='^DSH acp .*persists a selected' tests/contract.mjs`，再看下一次 HTTP 请求中的模型、思考开关，以及换进程恢复后的选择。仅检查下拉框会漏掉请求构造时又读了旧值的错误。

[437 文字、链接和图片怎么排回原位](437-acpblocks.md) ← [全书目录](README.md) → [439 这次打开店铺才挂载库存工具](439-acpmount.md)
