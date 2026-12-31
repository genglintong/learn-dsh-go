# 55 技能清单空了，还要发给模型吗

第一次打开空项目，技能目录没有内容，省略这条消息很自然。现在从有 `price` 的项目切换到空项目。如果继续省略，模型看到的最后一份清单是什么？

还是那份写着 `price` 的旧清单。模型的历史里没有“变量被赋值为空”这件事，只有已经收到的消息。所以要给它一份**完整的替换清单**，哪怕条目为零。

在 `go` 目录运行，先读 [Test55](../go/learn/55_catalogue_test.go)，再打开 `_work/55_catalogue.go`。

```sh
go run ./cmd/learn 55
go test -v ./_work -run '^Test55'
```

## 拆开两个常被放进同一个指针的问题

`published` 记录会话历史里是否出现过有效目录，`visible` 指向当前模型上下文里仍能看到的最后一份。可见的空清单用 `&SkillList{}` 表达。`nil` 表示当前看不到清单。压缩后这两个量可能是 `true, nil`。

| 场景 | 发过 | 可见 | 本次扫描 | 应做什么 |
| --- | --- | --- | --- | --- |
| 新会话没有技能 | 否 | 无 | 完整，空 | skip |
| 新增 price | 否 | 无 | 完整，有 price | first |
| 只改正文 | 是 | price | 同样的名字和摘要 | skip |
| 最后一项撤下 | 是 | price | 完整，空 | replace |
| 再次确认空 | 是 | 空清单 | 完整，空 | skip |
| 目录已被压缩掉 | 是 | 无 | 完整，有 price | replace |
| 唯一来源暂时失败 | 否 | 无 | 不完整，空 | first |
| 刚刚恢复 | 是 | 不完整，空 | 完整，空 | replace |

## 按反例写三个分支

1. 编辑 `PublishSkills`，先把“看得见且条目相同”放到最前面，用 `slices.Equal` 比较有序的 `[][2]string`。数组元素可比较，恰好可以表达名字与描述。
2. 在相等条件中加上 `Incomplete`。试着去掉它跑测试，观察从“不知道有没有”走到“确定没有”时少了哪条更新。暂时失败时还会继续重试，原版会提示有些来源未能确认。
3. 已发过且没有命中上面的相等条件，返回 `replace`。尚未发布时，仅在完整且空时跳过。其余返回 `first`。

检查[Go 参考实现](../go/learn/55_catalogue.go)。如果第一行就写 `if len(next.Rows)==0`，你会同时漏掉撤销、不可用提示和故障恢复。

## 从原版 DSH 的日志往模型上下文看

原版在 [`catalogDescription`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L413-L416) 做空白归一化，再按 JS 字符串长度截断。限制为 6 时，`出😀口价格测试` 保留 `出😀...`。汉字占一个 UTF-16 单位，表情占两个，末尾三点占三个。第 47 章用的是 UTF-8 字节预算。不要把这两个计数器拿来混用。

[`digestCatalogEntries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L349-L368) 对条目和完整性计算比较值。[`catalogHistory`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L383-L400) 从最近事件往前走，先确认发布历史，再判断消息序号是否还在可见节点里。[`renderCatalogMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L235-L257) 对照这两个状态决定是否首次展示，[`renderCatalogUpdate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L291-L329) 则区分空清单、未知和正常更新。

Go 沿 [sdkSurface.apply](../go/cmd/dsh/sdk_compact.go) 正向回放，目录出现就置位 `publishedCatalog`。旧节点被压缩替换时，这个标记保留。再由 [restoreCatalogLocked](../go/cmd/dsh/sdk_skills.go) 取剩余节点中的最后一份。SDK 只在事件成功提交后更新会话记忆。[TypeScript 版本](../ts/sdk-compact.ts)也分开维护历史标记和可见节点。原版还会合并同一处理链里已经暂存的目录，课程只让一个提供者负责生成一份消息。

## 进阶实作　比较真正可见的目录

```sh
go run ./cmd/learn -deep 55
go test -overlay=./_deep55/overlay.json -v ./internal/skills -run '^TestDeep55'
```

[进阶测试](../go/internal/skills/deep55_test.go) 编辑 `_deep55/content.go` 的 `Catalog`。把每项按模型权限和排除表筛选，排序，调用 `summary`。`Entries` 初始化成空切片才会编码成 `[]`。默认零值的切片编码成 `null`，接手进程无法当作有效的清单使用。

试着用 `map` 迭代次序直接发目录，或比较未截断的原文。前者可能让相同条目反复更新，后者让模型看不见的变化也触发发送。对照 [Go 运行时](../go/internal/skills/content.go) 后，在[原版进程对照](../tests/sdk-skills.mjs)搜 `hidden catalog`。检查压缩事件确实遮住了第一份目录的序号，再验下一步是 `update: true`。

[54 目录发出去以后，文件改了怎么办](54-lookup.md) ← [全书目录](README.md) → [56 回执被拦住，技能为什么仍然更新了](56-rescan.md)
