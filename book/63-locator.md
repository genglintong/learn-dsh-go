# 63 同一个工具连跑两次，完整结果保存在哪里

上章的搜索工具找到了总价函数。现在把查询改为所有含 `X` 的行。总共三行，工具只允许一行交给模型。用户随后问第三条写了什么。若仓库已经变化，再查一次就不一定有原来的答案了。

最直接的想法是把完整清单写入 `grep-results.txt`。接着另一个会话也执行 `grep`。两边都成功，第一份清单却被第二次写入覆盖了。现在让我们分别给目录、文件和写入动作找一个负责人。

在 `go` 目录运行，先读 [Test63](../go/learn/63_locator_test.go)，再打开 `_work/63_locator.go`。

```sh
go run ./cmd/learn 63
go test -v ./_work -run '^Test63'
```

## 第一步　建议名只能决定文件名的一部分

假设工具建议的名字是 `A/B`。如果直接 `filepath.Join(root, name)`，斜线会改变目录层级。把所有斜线都换成下划线呢？`A/B` 和 `A_B` 会变成同一个名字。

观察原版 DSH 的 [`encodeSegment`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/store.ts#L55-L68)。ASCII 字母、数字、点、下划线和短横线大多直接保留，其他单元用 `~` 加四位大写十六进制表示。先猜下面几个结果再开 [Go 参考实现](../go/learn/63_locator.go)。

| 输入 | 保存用的路径段 | 这次在保护什么 |
| --- | --- | --- |
| `A/B` | `A~002FB` | 斜线没有机会形成子目录 |
| `A~002FB` | `A~007E002FB` | 输入自带的转义前缀不会冒充斜线 |
| `..` | `~002E~002E` | 完整的上级目录标记不再成立 |
| 空字符串 | `~` | 产生非空的一段 |
| `图😀` | `~56FE~D83D~DE00` | 对齐 JS 中的 UTF-16 单元 |

Go 的 `range` 遍历 Unicode 码点。最后一个示例里它会给出两个码点，原版循环则走了三个单元。先用 `utf16.Encode([]rune(raw))` 验证差异，再逐项输出。这里不用 URL 编码，也不要把 `~` 漏出转义规则。

## 第二步　分清路径的三层

```text
<存储根目录>/
  session-<12 位目录标识>/
    <12 位随机前缀>-grep-results.txt
```

1. 根目录由宿主选择。原版 [`privateRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/store.ts#L36-L39) 在未配置时为同一进程复用一个私有临时根。重启后根可能改变，跨进程实验会显式指定同一个目录。
2. 原版 [`sessionDir`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/store.ts#L78-L81) 用会话标识的 SHA-256 表示取前 12 个十六进制字符。这是稳定的目录名。仅知道一个目录名不能作为身份校验。课程还在工作区外的回读入口检查当前会话、文件形态和目录权限。
3. 原版 [`saveTextFile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/store.ts#L108-L130) 每次重新取随机前缀。即使同一个会话同时搜两次，结果也有各自的路径。

## 第三步　问哪个动作能真正阻止覆盖

两个进程都可以先看到目标不存在。若接下来直接创建或截断，仍可能有一个覆盖另一个。真正的判断要合并在同一次文件打开里。原版用 `wx`，Go 在 [writeOnce](../go/internal/spill/store.go) 使用 `os.O_CREATE | os.O_EXCL | os.O_WRONLY`，TS 在 [save](../ts/spill-store.ts) 用同一套独占创建语义。

只有写完并关闭成功，[`saveText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill/spill-local/src/index.ts#L150-L162) 才能把路径、实际字节数和取回方法交回上层。模型拿到路径在这个动作之后。这里保证的是成功关闭后的可读性，断电后的持久化要另看操作系统和介质。

## 进阶实作　让同名结果共存

```sh
go run ./cmd/learn -deep 63
go test -overlay=./_deep63/overlay.json -v ./internal/spill -run '^TestDeep63'
```

[进阶测试](../go/internal/spill/deep63_test.go) 在 `_deep63/store.go` 填回 `Save`。用已有的 `location` 取得会话目录，用 `nonce(6)` 决定前缀。检查根和子目录的实际类型，使用 `os.OpenRoot` 和 `writeOnce` 写入。测试只操作自己的临时区。

先让 12 个 goroutine 故意使用同一个前缀，观察冲突。再换成每次独立分配，确认有 12 份不同的文件且每个调用读回自己的内容。测试最后一次强制重用已存在的文件名，此时应当失败。课程只对目录刚被清理掉的情况提供有限重试，原版在丢失目录时仍会重建目录再试。

**想一想**　如果每次截断都保留一份记录，这些文件最终由谁处理？下一章只在可控的临时目录里练习这个判断。

[62 已经搜到那行代码，为什么还不能改](62-locate.md) ← [全书目录](README.md) → [64 过期结果怎么清，才不会误删旁边的文件](64-expire.md)
