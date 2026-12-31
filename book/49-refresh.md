# 49 文件变了、删了、暂时读不了，分别说什么

同一个目录里有两份说明。第一次看到的正文分别是 `a` 和 `b`。同事把第一份改成 `v2`，第二份换成了很大的文件。这时知道第一份变了，要不要立刻通知模型？

## 第一步　把“不存在”和“不知道”拆开

在 `go` 目录运行，先读 [Test49](../go/learn/49_refresh_test.go)，再打开 `_work/49_refresh.go`。

```sh
go run ./cmd/learn 49
go test -v ./_work -run '^Test49'
```

先只盯一个位置。表里“以前”指上次交给模型的那一版；“现在”来自这次可靠的文件检查。小练习用 `""` 表示不存在。**空文件仍有自己的内容摘要**，不能用正文长度判断删除。

| 以前 | 现在 | 下一条动作 |
| --- | --- | --- |
| 无或已撤销 | 有 | `set` |
| 有 | 内容不同 | `replace` |
| 有 | 确认不存在 | `remove` |
| 有 | 相同 | 无 |
| 已撤销 | 仍不存在 | 无 |
| 任意 | 无法判断 | 停止本组，等下次 |

原版 DSH 的 [`visibleInstructionChanges`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/state.ts#L140-L161) 按位置覆盖旧动作。[`probeScopeInstruction`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L550-L576) 则区分“存在”“缺失”“不可用”。如果遇到权限错误就把它翻译成删除，模型会被告知忽略一条可能仍然有效的规则。

1. 在 `ReviseGroup` 里开一个局部切片 `staged`。只把更改放进去，暂不发布。遇到 `Unavailable`，把这次列表整个丢弃。先复现起点的错误，确认 B 未知时 A 也被发了出去。
2. 对可靠结果先判 `Old == Current`。其余的依次判删除、新增、替换。完成全组才返回。重跑测试，第二遍应当按 A、B、C 顺序看到三种不同动作，D 保持安静。
3. 看 [Go 参考实现](../go/learn/49_refresh.go)。这里把“B 因为重复而失去独立位置”预先折成了 `Current=""`。运行时还要自己判断。接下来用两份真实文件走一次。

## 第二步　为什么一份不可读会牵动另一份

两份文件在同一目录，共用第 46 章的查重集合。把 `maxSourceBytes` 设为 5。这里暂时不碰输出预算。

| 轮次 | AGENTS.md | CLAUDE.md | 已交付变化 |
| --- | --- | --- | --- |
| 1 | `a` | `b` | 各一次 `set` |
| 2 | `v2` | `too long` | 无，第二份超出 5 字节 |
| 3 | `v2` | `" v2 "` | 第一份 `replace`，第二份 `remove` |
| 4 | `v2` | `back` | 只给第二份 `set` |

原版 [`rollbackGroup`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/state.ts#L352-L381) 在检查同组之前保存暂存区长度和旧版本。失败就把本组的更新撤回来。第 3 轮第二份文件仍在磁盘上，但 [`registerKeptTrimmed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/state.ts#L420-L438) 发现它现在只是副本，所以要撤销先前独立显示的 `b`。**撤销针对模型看见的那份规则，不会删文件。** 第 4 轮重新独立，才能解释为什么动作是 `set`。

打开 [Go 的 Reader.changes](../go/internal/instructions/compose.go) 和 [TS 的 changes](../ts/sdk-instructions.ts)，先圈出每组自己的暂存列表，再找哪一行合入外层列表。原版还有文件版本缓存；课程按候选重新探测，正常路径下用完整内容摘要作比较。不是所有读盘次数都相同。

## 进阶实作　按已送达的版本做决定

```sh
go run ./cmd/learn -deep 49
go test -overlay=./_deep49/overlay.json -v ./internal/instructions -run '^TestDeep49'
```

[进阶测试](../go/internal/instructions/deep49_test.go) 运行 `TestDeep49VisibleChanges`。补完 `Delta`，输入里的 `previous.Action` 可能是 `remove`。试着把“有旧记录”直接当成“旧规则生效”，第 4 轮会错误地发替换。

再回看原版 [`retainedInstructionVersionUpdates`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/state.ts#L210-L222)。哪怕比较后决定更新，预算也可能把某份文件整段省掉。只有实际渲染并且交付的版本才能参与下一次比较。第 50 章把这个问题推得更远，交付过的消息也可能因为压缩而离开当前请求。

[48 读到子目录，哪一步开始看到新规则](48-touched.md) ← [全书目录](README.md) → [50 重启、切目录、压缩后，还要再发一次吗](50-visible.md)
