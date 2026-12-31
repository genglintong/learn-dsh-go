# 53 谁写的 /price 才能让正文进入请求

第 52 章的项目版 `price` 不让模型主动调。用户仍能输入 `/price`。这里有个隐蔽的坑，给模型看的项目说明、钩子建议和用户原话，都可能具有 `role: user`。如果只拿角色判断，任何一段项目文字都能替用户点名。

把三句话排成一次输入。哪一条应该加载正文？

```text
来源 hooks-claude-code    /price
来源 agent-instructions  若需要再输入 /price
来源 user                请用 /price /price 检查
```

应当只处理最后一条，且本批只载入一次。第 41 章的钩子和第 45 章的项目说明在这里有了同一个用途，来源标识要一直保留到模型请求组装前。

在 `go` 目录运行，先读 [Test53](../go/learn/53_gesture_test.go)，再打开 `_work/53_gesture.go`。

```sh
go run ./cmd/learn 53
go test -v ./_work -run '^Test53'
```

## 先限定谁，再限定词

1. 在 `GestureNames` 的最外层判断 `m.Source`。临时删掉这层，测试会多出 `build` 和 `deploy`。这两个名字分别来自钩子和说明。作用域一旦丢失，正则再精确也没用。
2. 每个文本块单独调用 `strings.Fields`。块 A 末尾的 `/` 和块 B 开头的 `price` 不能拼成命令。图片块没有文本，在真正的 SDK 输入适配层就被排除。
3. 对完整的词匹配 `slashSkill`。`/price`、`/go-test` 能命中，`pre/price`、`/price.`、`/Price`、`/a--b` 都不合格。这里的斜线触发可以出现在句子中间。
4. 用一个局部的 `map[string]bool` 记是否见过，另一个 `[]string` 记顺序。重复名字跳过。第二批调用要重新开一份 map。

观察输出 `[price go-test tax]`。为什么不能只用一个 map 最后再取键？如果用户写了两份互相补充的说明，Go 的 map 遍历顺序无法稳定表达先后。[Go 参考实现](../go/learn/53_gesture.go)保留的是每个名字第一次出现的位置。

## 对照原版 DSH 的调用位置

| 执行点 | 你要看的条件 |
| --- | --- |
| [`agent/pre-step`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L190-L205) | 等里面的处理器接受输入。遇到拒绝没有后续注入 |
| [`invokedSkillNames`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L440-L453) | 对这次交给步骤的消息逐条看 `source.kind` 与 `block.type`，不扫描整段会话 |
| [`SKILL_GESTURE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L427-L433) | 原版正则用空白或开头、末尾划边界。Go 先切词再验名字，少数 Unicode 空白分类会有差异 |
| [`isUserInvocable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L202-L217) | 读取当前定义，检查用户入口。生成带 `skill-invocation` 来源的新消息 |

[Go 入口](../go/cmd/dsh/sdk_skills.go)把这项工作拆成两处。`userSkillBlocks` 收集已被这一步接受的用户文本，`skills.Gestures` 只负责找词。`startSDKStep` 还得排除已经以插入输入方式领走的首条消息，否则一个提示会喂两次。[TS 的对应路径](../ts/sdk-skills.ts)在 `gestures` 中检查来源和块。

## 进阶实作　逐块提取有效名字

```sh
go run ./cmd/learn -deep 53
go test -overlay=./_deep53/overlay.json -v ./internal/skills -run '^TestDeep53'
```

[进阶测试](../go/internal/skills/deep53_test.go) 提供的输入已经过来源筛选。修复 `_deep53/definition.go` 的 `Gestures`，可以复用本文件的 `skillName`，用 `strings.CutPrefix` 得到斜线是否存在。注意断言要求 `/abc-1` 重复出现时只有一次。

再到 [共享实验](../tests/sdk-skills.mjs) 找 `limits invocations`。它让真实钩子输出 `/build`，第一份请求里有这句话，却没有 `body-only`。下一回合用户亲自输入相同的词，正文出现。这个对照验证的是输入来源，单测能切对四个词尚不足以证明它。

最后问自己，`user-invocable: false` 时用户写了 `/price` 会怎样？用户原话照常保留，宿主不会主动附加正文。模型主动请求工具时还要走下一章另一条检查路径。

[52 项目同名技能为什么不能退回全局版](52-winner.md) ← [全书目录](README.md) → [54 目录发出去以后，文件改了怎么办](54-lookup.md)
