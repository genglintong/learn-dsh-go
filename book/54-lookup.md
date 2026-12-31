# 54 目录发出去以后，文件改了怎么办

让模型读到“有个技能叫 `price`”，先停住。把它的文件改成仅供用户点名，现在放行模型的 `skill({"name":"price"})`。如果只相信刚才发出去的目录，这个请求会越过最新设置。

换一个改法。把文件内的 `name` 改成 `tax`，文件路径没动。此时直接把新正文当作 `price` 的答案同样是错的。**目录回答去哪儿找，加载时再确认找到的是谁、允许谁使用。**

在 `go` 目录运行，先读 [Test54](../go/learn/54_lookup_test.go)，再打开 `_work/54_lookup.go`。

```sh
go run ./cmd/learn 54
go test -v ./_work -run '^Test54'
```

## 先写一个能数清读了几次的函数

`LookupSkill` 传入胜出的 `SkillSummary`、按位置读文件的 `read` 和让索引失效的 `forget`。这个练习复用第 52 章的类型。回调的好处是可以精确断言“没读过”，不用从最终字符串反猜。

| 索引 | 重读结果 | 读几次 | 让索引失效几次 | 对外结果 |
| --- | --- | --- | --- | --- |
| 允许 | 原名、允许、正文变了 | 1 | 0 | 新正文 |
| 已禁止 | 文件后来改成允许 | 0 | 0 | 本次拒绝 |
| 允许 | 原名、禁止 | 1 | 0 | 本次拒绝 |
| 允许 | 文件改名为 tax | 1 | 1 | 旧名不存在 |

1. 从测试第二行入手，读之前检查 `index.Model`。用户授权和模型权限在这里不混用。
2. 用 `read(index.From)` 读所选位置。已经删掉时返回 `SKILL_NOT_FOUND`，不在本次请求里换来源。
3. 比较 `doc.Name` 和 `index.Name`。若不同，调用 `forget(index.From)` 并返回缺失。试着先注释掉 `forget`，旧名得到的错误码仍正确，失效次数却从 1 变成了 0。
4. 文件仍是同一项时，检查 `doc.Model`，最后才交出 `doc.Body`。对照[Go 参考实现](../go/learn/54_lookup.go)。

为什么两次查权限？第一次限制本次目录中可选的范围，第二次允许文件拥有者收紧权限。关闭监听且没有主动失效时，原先禁止、后来开放的文件可能仍被旧摘要挡住。刷新时机留到第 56 章。

## 原版 DSH 如何在三处传递位置

- 工具的 [`isModelInvocable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts#L145-L160) 先在 `list` 的摘要里找名字。未知或管理员排除的名字返回 `SKILL_NOT_FOUND`，明确禁止模型的名字返回 `SKILL_NOT_MODEL_INVOCABLE`。参数类型或名称语法错则是 `INVALID_ARGS`。
- 技能服务的 [`provider.get`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L503-L521) 将胜出候选交给它的提供者。文件提供者用 [`parseSkillFile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L217-L233) 重新解析，返回正文及资源基目录。服务会比较名称，不匹配时走 [`invalidateEntry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L631-L634)。
- 工具再验新策略，通过后按 [`renderSkillContent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L173-L200) 渲染。`price/SKILL.md` 里写的 `rules.md` 相对 `price/` 解释。正文和资源提示一起进入工具结果，引用的文件不会被打包发出。

[Go 工具入口](../go/internal/skills/tool.go)处理参数和错误类型，[Registry.Load](../go/internal/skills/registry.go)重读选中位置，[Load.Text](../go/internal/skills/content.go)构造正文外框。[TypeScript 对照](../ts/skill-files.ts)使用自己的文件访问实现。原版提供者还支持 URL 和不透明资源提示，本单元只处理本地目录。

## 进阶实作　重读选中的位置

```sh
go run ./cmd/learn -deep 54
go test -overlay=./_deep54/overlay.json -v ./internal/skills -run '^TestDeep54'
```

[进阶测试](../go/internal/skills/deep54_test.go) 将 `watch` 设为假，先持有快照，再直接改动测试文件。这样第二次读来自加载器，不会被监听器碰巧刷新所掩盖。

在 `_deep54/registry.go` 从 `s.selected[name]` 取候选，复用 `openDirectory`、`readAt` 和 `r.Observe`。先处理取消与排除，再分别处理模型和用户策略。留意 `defer dir.Close()` 归谁负责。切勿用调用者传来的名字直接拼接新路径。

这是我们实际遇到的故障。早期版本已经正确拒绝 `price`，接着查 `tax` 却依然失败。补上名称变化时的失效通知后，前一个请求保持失败，下一次取快照能够看到新名字。同一个测试还覆盖正文更新、权限收紧、用户禁用、取消与删除。

[53 谁写的 /price 才能让正文进入请求](53-gesture.md) ← [全书目录](README.md) → [55 技能清单空了，还要发给模型吗](55-catalogue.md)
