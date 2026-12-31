# 285 同一个模型为什么不显示两页

读到这里，表单已经能从插件的模式自动生成控件。默认模型插件有三个可改字段，另一个页面又专门做了模型搜索和强度选择。两页都显示会有什么问题？用户在一页选完模型，另一页可能还显示一张已经过期的表单。

在 `go` 目录运行

```sh
go run ./cmd/learn 285
go test -v ./_work -run '^Test285'
```

在 `_work/285_autopage.go` 补全 `PagePolicy`。先读[用例](../go/learn/285_autopage_test.go)，再对照[参考实现](../go/learn/285_autopage.go)。

## 谁拥有这次登记

`Auto` 表示是否要自动绘制通用页面，`Owner` 在练习里代表一次具体登记的身份。让下面的操作依次发生。

1. 默认允许自动绘制。实例 1 已经有专门的选择器，登记 `Auto=false`。重复登记时不得覆盖第一份策略。
2. 实例 1 离开，调用释放函数。自动页面恢复。接着实例 2 又把它关掉。
3. 旧的释放函数因为清理流程重试，再执行一次。如果它只凭插件名称删除登记，实例 2 的专用页面旁边又会多出一页。

只有当“登记时保存的对象”和“当前生效的对象”仍然是同一个时，才允许撤销。读者熟悉的 Go 指针就能表达这个关系。

## 进阶实作　让展示策略跟随注册实例

```sh
go run ./cmd/learn -deep 285
go test -overlay=./_deep285/overlay.json -v ./internal/settings -run '^TestDeep285'
```

在 `_deep285/forms.go` 重建 [`Configure`](../go/internal/settings/forms.go)，用[进阶测试](../go/internal/settings/deep285_test.go)检查。

## 到原版 DSH 查看真实使用者

先看默认模型插件对 [`configure`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts#L52-L62) 的调用。它声明了 `provider`、`model`、`reasoningEffort` 三个在线字段，同时要求关闭自动生成。再到 [`presentations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L266-L277)，检查用哪个运行实例作为键，释放时比较了什么。最后沿 [`autoGenerate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L311-L318) 看通知逻辑。

Go 的 `Configure` 把登记与撤销都放进短临界区。[TypeScript 的 configure](../ts/settings.ts) 保存同一个策略对象。在两端运行 `Policy` 场景，应该看到页面开关变动，版本仍保持 0。课程通过下一次描述或显式刷新交付变更，原版还会把短时间内的多次失效通知合并成一个微任务。

[284 一批修改应该在哪一步校验](284-formcheck.md) ← [全书目录](README.md) → [286 内容看起来相同版本也会变吗](286-formversion.md)
