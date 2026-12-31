# 443 同一个模型为什么看见不同的工作说明

上一组让编辑器替人提交问题、等候审批。现在换成一个使用 `--profile sdk` 的宿主。保持模型、店铺和问题不动，第一条请求多了文件引用、计划任务和交付文件三段说明。它们从哪里来？

先在仓库根运行 `node --test --test-name-pattern='^DSH sdk .*assembles the three' tests/contract.mjs`。观察固定模型的请求和提交过的系统消息。下文把这三段长文缩成三个名字，方便专心推演开关。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 443
go test -v ./_work -run '^Test443'
```

打开 `_work/443_appsection.go`，补全 `SelectGuides`。先读[测试输入和预期](../go/learn/443_appsection_test.go)，再核对[参考实现](../go/learn/443_appsection.go)。

## 从启动配置推到第一条请求

1. 打开 [SDK 应用清单](../go/profiles/catalog/sdk-app.yml)，圈出 `file-reference-local`、`tool-schedule` 和 `deliverable-file-references`。三行属于不同组件。
2. 给 `SelectGuides` 一个禁用集合。空集合代表按默认装配。按顺序加入文件引用、计划、交付三条标签。
3. 第二条有额外条件。没有 `schedule` 服务，计划工具无法完成操作，管理计划的说明也失去依据。让两个停用条件都能单独移除它。
4. 切换到运行时，对照事件里的 `name`、`order` 和 `contentIndex`。排序位置分别为 900、2500、9000。`order` 是与其他段落比较的值，真正读正文用 `contentIndex`。

## 用反例检查实现

写一个看起来合理的错误实现，把三个开关合并成 `if sdk`。启动默认配置会全部通过。一旦店主关闭计划管理，模型还被告知可以创建计划。只校验默认请求就发现不了它。

另一个常见错误是直接从共享 map 删除文字。第二个店铺随后启动，即使没有打补丁，也拿不到默认说明。进阶题故意在返回值上再写一个键，用它检查两个 map 是否共用底层对象。

## 原版 DSH 怎样处理这一步

- [`installPrompt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/file-reference-local/src/index.ts#L58-L70)　文件引用插件按 Agent 安装说明。看说明标识和所在位置，别误把文字当成读取文件的操作。
- [`registerScheduleTools`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/schedule/tool-schedule/src/index.ts#L357-L370)　原版要先取得 schedule 服务，创建和编辑才共享相同指导。一次判断应同时考虑哪两个组件？
- [`FILE_REFERENCE_PROMPT`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/deliverables/deliverable-file-references/src/index.ts#L24-L31)　这段说明在系统提示中的排序单独指定。观察禁用它是否应该影响其他文件读取能力。

原版通过上下文注入分别注册和撤销说明。Go 在 `sdk_system_prompt.go` 组装当前会话的系统段落，TS 同样从静态内容挑选适用项。这里演示启动配置和依赖同时决定是否加入，原版任意插件在运行中的热替换还要另测。

## 进阶实作　同一个模型为什么看见不同的工作说明

```sh
go run ./cmd/learn -deep 443
go test -overlay=./_deep443/overlay.json -v ./internal/appspec -run '^TestDeep443'
```

编辑 `_deep443/rows.go` 中的 `Sections`。检查[进阶断言](../go/internal/appspec/deep443_test.go)，再对照 [Go 运行时](../go/internal/appspec/rows.go)和 [TypeScript 的 `desktopSections`](../ts/app-rows.ts)。

对照 `present` 和 `deliverable-file-references` 的名字。一个负责执行交付，一个负责如何在回复里引用文件。分别关闭，记录影响发生在工具表还是系统消息。运行 `node --test --test-name-pattern='^DSH sdk .*removes configured' tests/contract.mjs`，模型还会主动请求一个已经撤下的工具，验证确实没有产生交付事件。

[442 点了取消以后何时可以交出会话](442-acpdrain.md) ← [全书目录](README.md) → [444 推荐关掉以后还能打开办公技能吗](444-appskills.md)
