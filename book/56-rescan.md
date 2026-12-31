# 56 回执被拦住，技能为什么仍然更新了

现在把前五章的代码串起来。用户要求把 `price` 改成仅能手动调用。模型刚通过 `skill` 读过全文，接着调用 `edit`。你预计文件会被修改吗？

先直接运行已经接好的 Go SDK。下列命令从 `go` 目录执行，测试使用临时工作区、本地回环模型和两个先后启动的 SDK 进程。没有全局配置要改。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestDeep56'
```

## 跟着八份请求走三回合

打开[测试里的本地模型](../go/cmd/dsh/deep56_test.go)，从 `switch n` 开始读。它按请求序号返回固定动作，逐次检查最后一组模型输入。`n` 不是会话的 turn 序号。一个回合内，工具结果会推动下一次模型请求。

| 进程 / 回合 | 请求 | 模型此次新看到的内容 | 模型接下来做什么 |
| --- | --- | --- | --- |
| A / 1 | 1 | 含 price 摘要的目录，没有正文 | 调 skill |
| A / 1 | 2 | 正文 integer-cents-only | 直接 edit |
| A / 1 | 3 | 失败，要求先读文件 | 回答，进程退出。测试检查磁盘原样 |
| B / 2 | 4 | 新问题，没有重复目录 | 调 read |
| B / 2 | 5 | 目标文件当前版本的读取结果 | edit 添加禁止模型的字段 |
| B / 2 | 6 | 编辑回执和一份**空**替换目录 | 再调 skill |
| B / 2 | 7 | 模型入口已关闭 | 回答 |
| B / 3 | 8 | 用户写了两次 /price，正文出现一次 | 回答 |

想在调试器里停一下，先看 [SDK 启动器](../go/cmd/dsh/sdk_scenario_test.go) 如何传入[课程配置](../examples/skills.patch.yml)。`skill` 维护名字和候选，`skill-filesystem` 提供本地文件，`tool-skill` 暴露模型工具并组装提示。`fs-observation-policy` 维护编辑所需的文件版本。测试关掉目录监听，刻意把是否能更新的责任交给工具写入时的通知。

## 一次编辑里有两个时刻

**文件已写入**和**模型收到成功回执**可以分开。回看[第 40 章](40-redact.md)，让后置钩子拦住回执，磁盘仍然可能留下新文件。先做一个只检查通知时机的小实验。

在 `go` 目录运行，先读 [Test56](../go/learn/56_rescan_test.go)，再打开 `_work/56_rescan.go`。

```sh
go run ./cmd/learn 56
go test -v ./_work -run '^Test56'
```

初始 `RescanSkills` 返回 `w.ReceiptOK`。运行后找 `Committed:true ReceiptOK:false` 那一行。把判断移到 `Committed`，再用 `filepath.Rel` 与 `filepath.IsLocal` 排除目录之外的文件。最后只接受根下的 `*.md` 和下一层的 `SKILL.md`。`skills-old/price.md` 共享一段字符串前缀，`price/docs/SKILL.md` 则深了一层，都不应让这个根失效。对照[Go 参考实现](../go/learn/56_rescan.go)。

## 对照原版 DSH 的两份记录

1. 模型读了技能正文。编辑策略 [`requirePresent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L78-L98) 仍要从当前所有者的观察表中取文件版本。没有则拒绝。这就是表中的第 3 份请求。第 5 份之前必须让项目工具 `read` 亲自读一次。
2. 原版技能提供者订阅 [`fs/observed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L135-L147)，用 [`mutationToolName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L712-L716) 区分 `edit` 和 `write`。Go 在 [project.Session](../go/internal/project/tools.go) 绑定 `DidWrite`，在[直接写入的成功分支](../go/internal/project/mutation.go)调用。不要等钩子改写回执后再猜文件变没变。
3. 原版 [`isPotentialSkillPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L696-L710) 检查路径形状，[`observeHostMutation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L343-L348) 使索引失效。Go 的 [Registry.Observe](../go/internal/skills/registry.go) 在关闭监听时清理缓存。只改正文也会重查，是否发目录交给第 55 章。原版还维护文件监听器，课程在默认开启时改为请求边界重扫。

[TS 文件发布点](../ts/project-files.ts)也在后置钩子前通知，[TS 步骤组装](../ts/sdk-skills.ts)再把目录与点名合在一起。要单独验证回执被拦的情况，从**仓库根目录**运行下面的跨语言实验。这与上面的八份请求是两个独立实验。

```sh
npm run build
node --test --test-name-pattern='SDK skills .* invalidates discovery' tests/contract.mjs
```

默认跑 Go 与 TS。测试固定让 `PostToolUse` 拦截 `write`，分别断言 `HOOK_BLOCKED`、磁盘已有技能文件、下一步目录包含 `review`。带固定原版和配套钩子运行时，三端使用相同断言。

## 进阶实作　走完两次进程和八份请求

```sh
go run ./cmd/learn -deep 56
go test -overlay=./_deep56/overlay.json -v ./cmd/dsh -run '^TestDeep56'
```

[进阶测试](../go/cmd/dsh/deep56_test.go) 在 `_deep56/sdk_skills.go` 中接回 `skillMessagesLocked`。先读函数上方的 `restoreCatalogLocked` 与 `userSkillBlocks`，再看 [startSDKStep](../go/cmd/dsh/sdk_directory.go)怎样调用它。

- 先还原历史，按本步工作目录获取一次快照。用 `Catalog` 计算是否需要追加目录。`directoryMessage` 生成 ID 与文本块，目录消息的 `Source` 用 `Fields()` 补齐。
- 只对本批用户文本调用 `skills.Gestures`。逐个用 `registry.Load(ctx, snapshot, name, false)` 走用户入口。无法调用时保留原话并跳过展开。成功时填入 `skill-invocation`、`name` 和 `form: instructions`。
- 函数返回消息切片。等调用方真正写完这批事件再让 `rememberCatalogLocked` 记录发布。否则写失败后的重试会错误地认为“模型已经见过”。

验收时把用过的三份状态各说一句。谁决定候选和正文？谁记得模型还看得到哪份清单？谁持有编辑需要的文件版本？能在同一个例子里分别指向注册表、会话投影和文件观察表，这个单元就走通了。

[55 技能清单空了，还要发给模型吗](55-catalogue.md) ← [全书目录](README.md) → [57 一个搜索条件怎样变成独立参数](57-argv.md)
