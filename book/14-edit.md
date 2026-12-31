# 14 安全修改一行 Go 代码

现在允许修复。请你像工具实现者一样审查下面三份变更请求。改 `int`，改 `q - 7`，改 `q + 7`。它们都指向同一个文件，都经过了人的同意，真正能执行的是哪一个？

```go
package price

func Total(q int) int { return q + 7 }
```

## 1　先把失败固定下来

```sh
go run ./cmd/learn 14
go test -v ./_work -run '^Test14([^0-9]|$)'
```

`_work/14_edit.go` 造了一个名为 `edit` 的调用，但参数永远是 `{}`，还丢掉了执行错误。第一个测试应该得到 `ambiguous_match`，实际却是 `nil`。先别直接写 `strings.Replace`，我们要经过 Agent 将要使用的那条工具分派路径。

| 请求 | 判定依据 | 预期 |
| --- | --- | --- |
| `int` → 新片段 | 参数类型和返回类型各有一个 | `ambiguous_match` |
| `q - 7` → 新片段 | 旧表达式不存在 | `no_match` |
| `../price.go` 中的 `q + 7` | 练习工作区只接受单个文件名 | `invalid_arguments` |
| `price.go` 中的 `q + 7` | 恰好匹配一次 | 其他字节保持原样 |

每次失败后都要重新读取文件并和原文比较。返回一个正确的错误码，仍可能掩盖已经发生的部分写入。

## 2　构造调用，别绕过工具层

保留现有的 `NewSDKRegistry("", w.Tools()...)` 和错误处理。在 import 加回 `"encoding/json"`。本章单元测试独立检查已经决定要执行的编辑。直接 `Dispatch` 不含上一章的交互式审批，第 17 章再把两层串起来。

```go
args, err := json.Marshal(map[string]string{
    "file_path": path, "old_string": old, "new_string": next,
})
if err != nil {
    return err
}
call := harness.ToolCall{
    ID: "patch", Type: "function",
    Function: harness.ToolFunction{Name: "edit", Arguments: string(args)},
}
_, code := reg.Dispatch(call)
if code != "" {
    return code
}
return nil
```

`harness.Code` 是实现了 `error` 接口的字符串类型。为什么不能最后直接 `return code`？把这一行真的改过去，重跑 `go test -v ./_work -run '^Test14([^0-9]|$)'`。成功时 `code` 是空字符串，装进接口后却带着具体类型，`err != nil` 成立。这是一个很适合在 Go 面试里解释的真实错误。改回显式返回 `nil`。

## 3　进入 Workbench，找出真正写入的一行

打开 [Go `Workbench.edit`](../go/harness/workbench.go) 和 [TS `workbenchTools`](../ts/workbench.ts)。沿 `old_string` 向下读，先计数、再判断、最后才赋值。代码会规范化 CRLF，并把替换内容当字面文本。若设置 `replace_all`，每个匹配都要计入最终字节数。

一个有用的边界实验是把 `a\n` 重复 32,768 次，恰好占满 64 KiB。把每个 `a` 改为 `茶`，行数和字符数不变，每次替换却多两个字节。检查增长量是否超过剩余空间除以匹配次数，就能在分配大字符串之前拒绝。另一个实验把替换文本设为 `$&`，在 JS 中也必须按字面保留。

[双端 HTTP 契约](../tests/course-contract.mjs) 里搜 `workbench quotas`，可以看到失败后再读第 32,768 行的断言。还有一项同时检查初始文件在内的 32 文件限额。所有内容都在内存中，跟用户的工作目录无关。

## 4　实际跑一遍读、改、再读

```sh
DSH_EXTENSIONS=workbench go run ./cmd/dsh run 'fix total'
```

找三条 `tool.result`。`inspect` 读到加法，`patch` 报告完成，`verify` 再读到乘法。四次模型请求之间隔着三次文件工具，最后出现 `verified: return q * 7`。再运行一遍仍从加法开始。每次命令都创建新的工作区，这里还没有运行编译器。

## 5　与原版 DSH 逐项核对

1. [`parseReadArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read.ts#L55-L72) 校验读取窗口，[`buildWindow`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-render.ts#L117-L139) 与 [`formatReadOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-render.ts#L172-L189) 负责选行、行号和尾部提示。模型读到的带行号文本不能直接当源文件写回。
2. [`parseEditArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/edit.ts#L47-L57) 检查路径、旧文本和新旧是否相同。[`applyLiteralEdit`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L853-L873) 规范化并检查匹配次数。原版的错误类型和本章稳定错误码不同。
3. [`formatEditOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/edit.ts#L65-L82) 格式化成功结果。原版还要与真实文件系统、权限和沙箱交互。查看 [`tool-fs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L47-L53)，原版最小 SDK 配置明确关闭这里的文本读、写、编辑。课程也没有偷偷给默认 SDK 增加磁盘写权限。

[对照测试](../tests/upstream-http.spec.ts) 直接调用固定提交的原版读窗、编辑和格式化函数，再与 Go、TS 命令返回的三份观察逐一比较。这个样本验证了文字和替换行为，无法证明真实目录、符号链接、磁盘并发写入等行为一致。

## 进阶实作　一次替换为什么可能撑爆内存

假设已有 32 KiB 的字母 `a`。把所有 `a` 换成 `xy` 应当成功，换成“价”却要失败。若先产生整个新字符串再检查长度，遇到长替换串时，程序可能已经分配了远超上限的内存。

```sh
go run ./cmd/learn -deep 14
go test -overlay=./_deep14/overlay.json -v ./harness -run '^TestDeep14([^0-9]|$)'
```

编辑 `_deep14/workbench.go` 的 `edit`。[本关测试](../go/harness/deep14_test.go) · [运行时原文件](../go/harness/workbench.go)

起点接受存在的路径，却拒绝所有合法修改。测试直接进入 `edit`，省去了请求构造。把 `workbench.go` 里的调用者一起打开。它在进入这里之前已经加锁，再从 `edit` 调用会自己加锁的 `Source` 会怎样？同一把 `sync.Mutex` 不能重复获取，这里要直接访问 `w.files`。

1. 先确认旧串非空、新串是字符串、两者有差异。显式传入的 `replace_all` 必须真的是布尔值。空字符串是合法的新文本，可以表示删除。
2. 把旧串和新串中的 CRLF 变为 LF，再数不重叠的匹配。没有匹配是 `no_match`，多次匹配却没授权全部替换是 `ambiguous_match`。原版的 [`countOccurrences`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L853-L875) 同样先数次数。原版的文件系统错误与这里的短错误码不同。
3. 设匹配数为 `n`，每次长度增长 `delta`，剩余空间 `room`。仅在 `delta>0` 时检查 `delta > room/n`。这时已经保证 `n>0`。为什么不直接写 `delta*n > room`？想一想有符号整数溢出。`len(string)` 的单位是字节，这正是“价”和 `xy` 的差异。
4. 检查全部完成才进行一次 `strings.ReplaceAll`，将完整结果赋给 map。成功时按 `replace_all` 选择上节的两种回执。再从毕业项目真实调用你写的编辑器。

```sh
go run -overlay=./_deep14/overlay.json ./cmd/repair
```

如果你错误地先修改再报错，`TestDeep14AtomicEdit` 会同时报告错误码和保留下来的字节数。思考换成磁盘文件后，锁和一次 map 赋值各自需要替换成什么。

## 下一步

如果要给另一个程序演示编辑进展，它需要在任务完成前就看到“读了什么”“准备做什么”。下一章让调用者和 Agent 住进两个进程，解决一条管道里同时传通知和正式回复的问题。

[失败用例](../go/learn/14_edit_test.go) · [Go 参考实现](../go/learn/14_edit.go)

---

[13 发出编辑请求之后，谁有权放行](13-gate.md) ← [全书目录](README.md) → [15 同一条管道里，哪一行才是回复](15-rpc.md)
