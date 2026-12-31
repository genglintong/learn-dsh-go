# 52 项目同名技能为什么不能退回全局版

接着上一章，在家目录也放一份 `price`。项目里按整数分计算，用户目录里的旧版本按浮点元计算。项目版本写着 `disable-model-invocation: true`，要求人先点名。此时模型自己请求 `price`，你会把哪份给它？

先写下答案，再试两种写法。**过滤掉模型不可用的定义，再选第一名**会把旧的计价方式送出去。**先确定 `price` 指哪一份，再判断模型能不能用它**才保住项目的限制。这个顺序就是本章要实现的行为。

在 `go` 目录运行，先读 [Test52](../go/learn/52_winner_test.go)，再打开 `_work/52_winner.go`。

```sh
go run ./cmd/learn 52
go test -v ./_work -run '^Test52'
```

## 手算一次选择

测试把扫描结果打乱，好让你看到优先级是独立的输入。`Rank` 越小越靠前，同分时保留先遇到的那一项。

| 到来的候选 | 暂存谁 | 这时还不能做什么 |
| --- | --- | --- |
| price · home · 400 · 可用 | home | 后面还可能有更高优先级 |
| tax · other · 100 · 可用 | home | 不同名字不能互相覆盖 |
| price · project · 100 · 仅用户 | project | 暂时不能过滤掉它 |
| price · second · 100 · 可用 | project | 同分的后来者不能抢位置 |

1. 在起步的 `PickSkill` 中找到第一个 `return`。初始实现找到可用项就返回了。运行测试能看见它给出了 `home`。
2. 先声明一个 `var best SkillSummary`。上一章已经拒绝空名字，因此 `best.Name == ""` 在这个函数里可以表示“尚未选中”。真正的注册表则通过 `value, exists := m[key]` 判断。
3. 只在名字匹配且当前还没有胜者，或这份排名严格靠前时替换 `best`。把 `<` 改成 `<=` 跑一次。最后的 `second` 会盖掉 `project`，这个失败证明相等时也有约定。
4. 循环结束后，查无此名返回 `SKILL_NOT_FOUND`。有同名但模型不可用返回 `SKILL_NOT_MODEL_INVOCABLE`。重新运行，应该看到 `project SKILL_NOT_MODEL_INVOCABLE`。只保留前两条时，`home` 才能胜出。

[Go 参考实现](../go/learn/52_winner.go)在一次查询内扫描。真实 SDK 会重复查询很多名字，把工作前移到建立索引的阶段更合适。

## 在原版 DSH 里找到两次筛选

先跟着 [`PROJECT_DSH_RANK`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L36-L42) 和 [`roots`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L251-L272) 核对一组前提。这里讨论**同一个作用层的本地文件**，`.git` 所在目录决定项目根。默认按以下顺序处理。

| 数字 | 去哪里找 |
| --- | --- |
| 100 / 200 | 项目下的 `.dsh/skills`、`.agents/skills` |
| 300 | 配置的 `customSkillDirs` |
| 400 / 500 | 两处用户目录下的 `skills`。其中 DSH 用户目录的 `.system` 跳过 |
| 600 | 配置的随包目录 |

- [`discoverRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L738-L761) 只取目录第一层的 `*.md`，或第一层子目录里的 `SKILL.md`。`price/references/tax.md` 只是资料。胜者的索引里有位置，正文没有进模型请求。
- [`compareIndexedCandidates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L810-L814) 按来源排名、提供者注册次序和来源内部次序比较。[`collectLayer`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L570-L585) 排序后用 `seen` 保留每个名字的第一个。动态提供者和父子作用层会引入别的顺序，本地练习没有模拟它们。
- 到 [`isModelInvocable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L145-L160) 时，查询取得的已经是该名字的胜者。这里判断“模型能否用”，再看正文。顺序错误的后果正是开头那份旧计价手册。

[Go 根列表](../go/internal/skills/config.go)把排名编码进有序切片。[Registry.Snapshot](../go/internal/skills/registry.go) 顺次扫描、按名合并，不依赖 map 的遍历顺序。[TypeScript 扫描器](../ts/skill-files.ts) 独立建立 Map。原版同一目录用 `localeCompare` 排序，Go 使用稳定的大小写折叠字典序。复杂字符文件名的平局不能据此宣称完全一致。

## 进阶实作　保留最先中选的版本

```sh
go run ./cmd/learn -deep 52
go test -overlay=./_deep52/overlay.json -v ./internal/skills -run '^TestDeep52'
```

[进阶测试](../go/internal/skills/deep52_test.go) 在临时项目和用户目录创建四份文件。打开 `_deep52/registry.go`，修复 `addRoot`。这里输入已经按根目录优先级排好，无需重排。循环中只做一次“名字是否已经存在”的检查，把模型权限留给目录生成和加载工具。

重跑应该看到 `4 份声明 → 2 个名字 → 模型只见 tax → /price 读取项目版本`。试着把优先级最高的文件改成语法错误再推演一次。坏文件在第 51 章就退出候选集合了，和本章那份**合法、但限制了调用方**的定义会带来不同结果。

[51 一份 Markdown 怎么变成一个技能](51-front.md) ← [全书目录](README.md) → [53 谁写的 /price 才能让正文进入请求](53-gesture.md)
