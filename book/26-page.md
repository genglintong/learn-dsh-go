# 26 文件没读完，下一页从第几行开始

第 17 章修过一份报价代码。现在把问题挪到磁盘上。测试说 `Total(3)` 应该是 21，实际却是 10。模型拿到的输入只有这句报错。它能说出加号要改成乘号，却还不知道函数在哪个文件的哪一行。

这七章要把缺的环节逐个接起来。先看原始文件，再决定怎样替换，最后用独立测试核对磁盘上的代码。第一次读到的内容可能不全。**工具怎样告诉下一轮模型还有哪里没看？**

```go
package price

func Total(q int) int { return q + 7 }
```

## 1　先让模型少看一行

假设第一次调用是 `read({"file_path":"price.go","offset":1,"limit":2})`。在纸上给文件标行号，空行也占一行。第一行是包名，第二行为空，真正的错误在第三行。原版 DSH 提示下一次传 `offset=3`。第二次仍要用同一条路径。

这个界面里有两套编号。文件对模型从 1 开始编号。Go 切片从 0 开始编号。看 [`parseReadArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read.ts#L42-L64)，先在输入边界拒绝 0 和超过配置上限的请求，再往下切片。Go 在 [Session.read](../go/internal/project/window.go) 做工具参数检查。小练习已替你把文件解码成 `[]string`。生成器会移除起始代码中还没用到的导入，下文需要 `io/fs` 时记得加回来。

在 `go` 目录运行，先读 [Test26](../go/learn/26_page_test.go)，再打开 `_work/26_page.go`。

```sh
go run ./cmd/learn 26
go test -v ./_work -run '^Test26([^0-9]|$)'
```

起始实现从正确位置一路读到结尾。测试故意用一份含中文、长行的文件，逼出只用一条 `lines[offset-1:]` 漏掉的两个限制。

## 2　用 48 字节做一次手算

输入四行 `跳过`、`一二三四`、`abcde`、`more`。从第 2 行起，最多 3 行。把每行上限临时调到 4，正文预算调到 48 字节。先按 [`truncateLine`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-render.ts#L69-L75) 把超长行变成模型看到的文本。练习中给你的切片已完成这一步。

| 原行 | 计入的正文 | 这一次要花 | 累计 | 结果 |
| --- | --- | --- | --- | --- |
| 1 | 跳过 | 0 | 0 | 在起点前 |
| 2 | 一二三四 | 4 × 3 | 12 | 收下 |
| 3 | `abcd... (line truncated to 4 chars)` | 换行 1，加正文 35 | 48 | 刚好收下 |
| 4 | more | 换行 1，加正文 4 | 仍为 48 | 留给下一页 |

为什么用 `len(line)`？对 UTF-8 的 Go 字符串，它恰好给出字节数。`len([]rune(line))` 数的是码点。用后一种算法，中文这一行会被算成 4，工具就会多塞一行。原版 [`consumeLine`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-render.ts#L77-L94) 也只算正文和相邻正文之间的换行。行号、文件路径和页脚稍后再加。

动手改三处，改完一处就跑一次上面的测试。

1. 初始化 `Page{First: offset}`。先核对 `offset`、`limit` 和 `budget` 都大于零，空文件只允许从第 1 行读。越过非空文件末尾返回 `fs.ErrNotExist`。
2. 每轮先看行数，再算候选行的 `cost`。只有已经收过一行才加 1。放不下时设置 `Capped` 并停下。恰好用完仍然能放，测试里把 `>` 写成 `>=` 就会少一行。
3. 最后计算 `next := offset + len(p.Lines)`。如果 `next` 超过总行数，保持 `Next` 为零，表示结束。对照[Go 参考实现](../go/learn/26_page.go)检查三个返回值 `Bytes`、`Capped`、`Next`。

先猜 47 字节时下一次读哪行，再切换阅读器里的条件。只交付了第 2 行，应该从 **第 3 行** 继续。按请求的 `limit` 往后跳会漏掉错误所在行。

还有一个可能让 Agent 一直花钱的边界。预算降到 11，第一条符合起点的行就放不下，此时 `Next == First`。调用方看见没有进展，应改变读取策略或报告配置不足。无限重发同一个请求没有用。

## 3　让真正的工具接手

从 [只读文件工具示例](../examples/read.patch.yml) 出发，在 [配置解析](../go/cmd/dsh/sdk_files.go) 下断点。读完 [`resolveConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/index.ts#L61-L86) 再预测，把整段文件配置改成 `{read: true}` 会怎样？

这一项会替换原来的插件配置。省略的 `write` 和 `edit` 取插件默认值，`applyPatch` 还会跟随 `edit`。三方实验确认这样会把修改能力也带回来。所以只想开放读文本时要明确关闭三个写开关。这份示例只控制文件工具，完整配置还可能有 Bash 等其他工具。

现在把输入换成真正的字节流。Go 的 `BuildWindow` 一边解码，一边只留下要交付的部分。原版 [`buildWindow`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-render.ts#L117-L137) 和课程的 [TS readWindow](../ts/project-window.ts) 也要等到流结束才能确认总行数。可见行数已经够了，文件后面仍可能有坏字节或读取错误。

要单独核对这一点，在 `go` 目录运行下面的测试。

```sh
go test -v ./internal/project -run '^TestWindowValidationContinuesAfterOutputIsFull$'
```

测试在读完 `ok` 后追加无效字节、二进制标记或读取故障。把读取循环改成“攒够一行立即返回”，这三种输入就可能被误报为成功。再看实现里两个不同的计数器。每行裁切跟随 JS 的 UTF-16 单元，输出预算按 UTF-8 计。切到一对代理项中间时，课程端用替代字符，没承诺所有损坏字符串能逐字传输。

### 如果第一次读就被拒绝

试想你从一个叫 `entry` 的链接进入项目，链接指向 `project`。第一次读出 `initial` 后，有人把 `entry` 改指另一份同名文件。第二次到底应该读哪份？

[原版的两步处理](../docs/original-dsh.md#首次进入项目时固定哪条路径)先在创建会话时解析真实目录，再用会话头里的目录初始化状态。Go 最早直接把 `entry` 保存了。为了防止后来换链接，我们又在每次读取时要求目录和真实路径相等。结果连第一次也被拦住，macOS 上用 `t.TempDir()` 做测试就遇到了这个问题。

从 [sdkSessionStorage.open](../go/cmd/dsh/sdk_native_create.go) 跟到 [resolve](../go/internal/project/tools.go)。前者只在新建时固定 `project`，后者每次核对已固定的目录。普通入口改指别处不影响本会话。如果连 `project` 的上级目录也换成了链接，读写都要停。

在仓库根目录运行 `npm run build`，再跑下面两组。第一组验证读到的字节和 V4 会话头，第二组验证拒绝后外面的文件没有改变。

```sh
node --test --test-name-pattern='SDK project .* (initial directory alias|directory component replaced)' tests/contract.mjs
```

## 进阶实作　让页脚和交付内容一致

```sh
go run ./cmd/learn -deep 26
go test -overlay=./_deep26/overlay.json -v ./internal/project -run '^TestDeep26([^0-9]|$)'
```

[进阶测试](../go/internal/project/deep26_test.go) 用 `iotest.OneByteReader` 把同一个汉字拆成三次读取，还混入了文件开头的 BOM 和 Windows 换行。编辑 `_deep26/window.go` 的 `Window.Text`。

对照 [`formatReadOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read-render.ts#L172-L190) 先拼每行的 `number: text`。再算 `end := w.Offset - 1 + len(w.Lines)`。先判断字节预算，再判断还有下一页，最后处理文件结束。空文件没有可见行，别多加两行空白。比较 [Go 的窗口和读工具](../go/internal/project/window.go) 与 [TS 工具入口](../ts/project-files.ts)，找到模型文本和客户端 `meta.lines` 分开的那一行。

回到第一份代码。现在模型拿到了 `3: func Total(q int) int { return q + 7 }`。下一次调用 `edit`，应该把 `3: ` 一起传进去吗？在源码中找一次这个前缀，答案就清楚了。

[25 定向中断](25-interrupt.md) ← [全书目录](README.md) → [27 把加法改成乘法，为什么要先数一遍](27-literal.md)
