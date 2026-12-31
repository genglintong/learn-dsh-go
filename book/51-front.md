# 51 一份 Markdown 怎么变成一个技能

前六章的 `AGENTS.md` 解决了“来到这里，要遵守哪些约定”。现在团队有二十份操作手册，用户只问一句“价格怎么算”。把二十篇全文塞进第一份请求，读者要从哪里判断模型实际用了哪份？

我们把这个问题做成一个可运行的实验。从本章开始，逐步接入一个叫 `price` 的技能。先保留**名字、摘要、谁能用、去哪里找**。等模型请求 `skill({"name":"price"})` 或用户明确输入 `/price` 时，才把正文交出去。第 56 章会跑两次 SDK 进程验收这一条路径。

## 先把一份文件切对

在纸上给这份文件划两条线。哪两行包住 YAML？哪一行属于正文？

```md
---
name: price
description: 'A --- B'
disable-model-invocation: yes
---
按整数分计算。
---
最后再换算。
```

YAML 是头部的键值表。Markdown 最后那条横线是正文的排版。用 `strings.Split(raw, "---")` 会把描述和正文都打碎。开头有空格、分隔符后面跟着字符、读到文件末尾仍然没有闭合，也都不能猜。

在 `go` 目录运行，先读 [Test51](../go/learn/51_front_test.go)，再打开 `_work/51_front.go`。

```sh
go run ./cmd/learn 51
go test -v ./_work -run '^Test51'
```

## 先处理字节，再处理字段

1. 运行起步测试，观察 `header` 里最后留下的字符。初始代码在 `A --- B` 中间停了，恰好暴露了分隔符定义有误。
2. 在 `SplitSkillHeader` 中用 `strings.Cut(raw, "\n")` 取出第一行。只为比较去掉该行末尾的 `\r`，检查整行等于 `---`。第一行后还得有内容可继续扫描。
3. 保存 `tail`，再让 `rest` 每次前进一行。命中闭合行时，`len(tail)-len(rest)` 就是头部长度。用这个差切原字符串，`next` 则是原样的正文。为什么要保留两份字符串变量？Go 的字符串切片沿用已有字节，偏移和内容可以分别处理。
4. 把“是否命中闭合行”放在“是否还有换行”前面判断。这样结尾恰好是 `---` 的空正文也合法。重新跑测试，同时检查 LF、CRLF 和中间有横线的正文。

| 原始输入 | 头部切分 | 能否加入技能索引 |
| --- | --- | --- |
| 示例文件 | 成功 | 可以。模型不能主动调用，用户可以 |
| 文件名仍叫 price.md，删去 name | 成功 | 缺少名字，跳过 |
| 把结束行改成 `--- more`，后面没有其他横线 | 失败 | 没有完整头部，跳过 |
| 把 yes 改成 maybe | 成功 | 不能判定权限，跳过 |

**这一刀只分割，不验证 YAML。** 对照[Go 参考实现](../go/learn/51_front.go)，再看运行时 [Parse](../go/internal/skills/definition.go) 如何在真正解码后，检查必需的名字、描述、旧版字段名以及两个调用开关。正文内部换行保持不变，真正载入定义时再修剪首尾空白。

## 对着原版 DSH 走一遍

| 断点 | 原版做什么 | 在 Go 里观察什么 |
| --- | --- | --- |
| [`parseFrontmatter`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L932-L944) | 只认文件第一行的起始标志，把 YAML 单独交给解析器 | `splitHeader` 返回的头部为何不含闭合行 |
| [`findClosingFrontmatter`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L946-L959) | 用行首和结束偏移定位边界 | 正文带 CRLF 时 `next` 仍指向原字节 |
| [`parseSkillFile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L812-L844) | 读取、解析、校验，单份坏文档被忽略 | `Parse` 的第二个返回值。此时还不能说整个目录不可读 |
| [`parseInvocationPolicy`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L1015-L1025) | 解析两个方向不同的开关，拒绝旧键 | `Model = !disabled`，`User = user` |
| [`frontmatterBoolean`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill-filesystem/src/index.ts#L1032-L1053) | 区分缺省、合法布尔写法和非法值 | `policyBit` 返回的两个布尔值各表达什么 |

课程的 [TypeScript 版本](../ts/skill-files.ts) 独立解码。原版还接收 `whenToUse` 和扩展元数据。这里集中保留目录、调用和加载需要的字段，Go 对无效 UTF-8 和过大的文件有额外限制。

## 进阶实作　读懂两个方向的权限

```sh
go run ./cmd/learn -deep 51
go test -overlay=./_deep51/overlay.json -v ./internal/skills -run '^TestDeep51'
```

[进阶测试](../go/internal/skills/deep51_test.go) 直接调用运行时的 `Parse`。这一次编辑 `_deep51/definition.go`。起步函数总把字段当成缺省，`disable-model-invocation: yes` 会被放过。

先让 `policyBit(fields, key, fallback)` 区分键不存在与键存在但值为 `null`。接着按布尔、数字 0 或 1、字符串三种形状处理。对于字符串，`"OFF"` 是有效的否，`"maybe"` 是错误。最后回到调用处，确认只有表示“禁止模型”的值要取反。

完成后预测 `disable-model-invocation: true` 加 `user-invocable: 0` 的结果。测试应显示文件有效、两个入口都关闭。下一章故意在另一个目录放一个同名、权限更宽的文件，看看这个有效但受限的定义还有什么用。

[50 重启、切目录、压缩后，还要再发一次吗](50-visible.md) ← [全书目录](README.md) → [52 项目同名技能为什么不能退回全局版](52-winner.md)
