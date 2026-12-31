# 444 推荐关掉以后还能打开办公技能吗

店主只想核价和处理表格，先把推荐关掉。模型还能取得 Office 的说明吗？要回答这个问题，得认清目录里的四个名字来自谁。

技能是分两步交给模型的。第一步只报告名称和短描述，第二步在明确调用时读取正文。能看到候选，不意味着模型已经读完一套操作手册。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 444
go test -v ./_work -run '^Test444'
```

打开 `_work/444_appskills.go`，补全 `MenuSkills`。先读[测试输入和预期](../go/learn/444_appskills_test.go)，再核对[参考实现](../go/learn/444_appskills.go)。

## 把一张目录拆成三个来源

| 模型看见的名字 | 注册来源 | 受推荐开关影响 |
| --- | --- | --- |
| dsh-doc | 内置文档 | 否 |
| office | 办公资源提供方 | 否 |
| official-plugins | 插件推荐 | 是 |
| personalized-pages | 页面推荐 | 是 |

先把 `cards` 作为共享开关，`off` 记录具体组件是否停用。文档先入队，办公按自己的组件决定。只在后两项之前检查共同条件。这样关闭卡片后返回的仍然是已有列表。

试着从底往上推。模型看见文档、办公和页面，却看不见插件。此时共同开关必然打开，应优先查看插件推荐组件。若页面和插件都不见了，既可能是总开关关闭，也可能是两个来源都被停用。要再查状态才能确定。

## 用反例检查实现

第一次先在函数入口写 `if !cards { return nil }`。关闭推荐的实验会连带丢掉 Office。把这个判断移到独立来源之后。再把两类推荐写在同一个分支里，单独关闭插件推荐的实验仍然会失败。只有来源和总开关分开检查，四种输入才都成立。

## 原版 DSH 怎样处理这一步

- [`registerProvider`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-office/src/index.ts#L110-L125)　原版 Office 独立列出资源目录、调用权限和来源。找出缺一项资源时如何报告完整性。
- [`skillProvider`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/action-cards/src/index.ts#L201-L212)　卡片服务在 list 时读取实时开关。注意列表为空与没有注册提供方的生命周期差异。
- [`registerOfficialPluginsSkill`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/plugin-recommendations/src/index.ts#L96-L101)　插件推荐会注册自己的技能和操作类型。把插件行停用与关闭所有推荐分开实验。

原版允许提供方在运行中刷新候选，`enabled.get()` 在列目录时才读状态。Go 与 TS 在这组测试中按启动行选择默认提供方，之后复用技能目录和调用检查。进阶题验证的是四项内置候选，并未承诺任意外部插件都可实时更新。

## 进阶实作　推荐关掉以后还能打开办公技能吗

```sh
go run ./cmd/learn -deep 444
go test -overlay=./_deep444/overlay.json -v ./internal/appspec -run '^TestDeep444'
```

编辑 `_deep444/rows.go` 中的 `AllowsSkill`。检查[进阶断言](../go/internal/appspec/deep444_test.go)，再对照 [Go 运行时](../go/internal/appspec/rows.go)和 [TypeScript 的 `allowsSkill`](../ts/app-rows.ts)。

将进阶判断接回 [Go 启动入口](../go/cmd/dsh/sdk.go)。寻找 `Definition` 和 `Resources` 哪一个在目录阶段可见，哪一个在调用时才执行。再在仓库根跑 `node --test --test-name-pattern='^DSH sdk .*omits only disabled' tests/contract.mjs`。在关闭 Office 后直接请求它，核对下一次模型请求仍然没有文档工具。

[443 同一个模型为什么看见不同的工作说明](443-appsection.md) ← [全书目录](README.md) → [445 恢复以后怎么知道上次提醒的时间](445-apptime.md)
