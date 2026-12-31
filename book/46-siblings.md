# 46 两份说明内容一样，究竟保留哪份

刚才拿到了有序文件列表。现在同事把 `AGENTS.md` 复制成 `CLAUDE.md`，末尾多一个换行。模型会多收到一遍吗？再把同样的正文放进子目录。此时你希望保留一份还是两份？

## 第一步　给“相同”补上范围

在 `go` 目录运行，先读 [Test46](../go/learn/46_siblings_test.go)，再打开 `_work/46_siblings.go`。

```sh
go run ./cmd/learn 46
go test -v ./_work -run '^Test46'
```

先用起点运行 `Test46OnePerDirectory`。起点把正文当作唯一键，既把不同位置的 `run` 合在一起，又让同位置的 `run` 与 `run ` 分了家。换个角度，查重时需要回答两个问题。它们属于同一个比较组吗？忽略首尾空白后还有区别吗？

| 顺序 | 位置 | 正文示意 | 组 | 决定 |
| --- | --- | --- | --- | --- |
| 1 | 第一个全局文件 | `" run "` | 全局 | 保留原文及空格 |
| 2 | 第二个全局文件 | `"run\n"` | 全局 | 已见，略过 |
| 3 | 项目根 AGENTS | `"run"` | `.` | 保留 |
| 4 | 项目根 CLAUDE | `"run "` | `.` | 略过 |
| 5 | ui 下 AGENTS | `"run"` | `ui` | 保留 |
| 6 | ui 下 CLAUDE | `"run fast"` | `ui` | 保留 |

用 Go 可比较的结构体做键。它能直接放进 `map`，也不用假定正文不会包含某个分隔符。

```go
type key struct{ group, trimmed string }
seen := make(map[key]bool)
```

1. 先读 `doc.Dir`。原版 DSH 的 [`instructionCandidateGroup`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L161-L168) 只把 `agents-global` 并入 `user-global`，不会改变真实来源。对应 Go 的 `group`。
2. 键的第二格放 `strings.TrimSpace(doc.Body)`。查到副本就继续，未见过就在输出切片末尾追加**原始** `doc`。不要遍历 map 生成结果，顺序会丢。[`dedupInstructionFilesByCandidateGroup`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L430-L448) 也是遍历有序输入、用集合做成员检查。
3. 重跑，应只留第 1、3、5、6 份。和 [Go 参考实现](../go/learn/46_siblings.go) 对读，试试用裁剪后的文字覆盖正文。第 1 份两边的空格会丢，测试应该抓到它。

## 第二步　查重键、位置、版本各解决什么

设 `ui/AGENTS.md` 改动的只有末尾换行。问“同目录另一份是否是副本”时，原版 [`trimmedInstructionDigest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/digest.ts#L14-L28) 忽略这点空白。问“已发出去的原文是否变化”时，用的是完整原文的内容摘要。这里的摘要只做版本标识。

还有第三个问题，“这次更新要替换哪一份”。[`candidateScopeKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L201-L213) 用 `目录 + "\x00" + 候选文件名` 作为位置。它在内容变化后保持稳定。同目录的两个文件可以独立出现、移除、再次出现。把三者混成一个哈希值，会让你在第 49 章找不到要撤销的旧位置。

## 进阶实作　按目录保留一份原文

```sh
go run ./cmd/learn -deep 46
go test -overlay=./_deep46/overlay.json -v ./internal/instructions -run '^TestDeep46'
```

[进阶测试](../go/internal/instructions/deep46_test.go) 在临时项目里建了一个真的 `user-global` 子目录。它和第一个全局来源重名。原版 [`escapeProjectDisplayPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts#L182-L186) 把项目路径写成 `./user-global/AGENTS.md`。这时再用 `filepath.Clean` 清洗**显示名**会破坏区分。实际磁盘路径可以独立清理。

改 [Go 的 group](../go/internal/instructions/files.go)。然后在 [Reader.prepare](../go/internal/instructions/compose.go) 顺着 `kept` 看，每换一组都会新建一次 map。对照 [TS 的分组](../ts/instruction-files.ts) 和 [prepare](../ts/sdk-instructions.ts)。两边的常驻实现都保留“因为重复而省略”和“因为预算而省略”的区别。测试后半段把原先的副本改为独立内容，下一份变化必须是 `set`。如果直接把副本永久移出候选，就见不到这份新增了。

[45 走进子目录，应该读哪几份项目说明](45-roots.md) ← [全书目录](README.md) → [47 425 字节的预算怎么发出了 526 字节](47-budget.md)
