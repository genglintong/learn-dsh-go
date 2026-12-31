# 第一次读 Go，先跟一笔订单

你在收银台前买三件商品。单价只存在店里的程序中。有人负责问你要买什么，有人负责刷价签，还有人把小票交回。哪一步才查到了单价？先跟着这三个人看一笔订单，用到哪句 Go 再读哪句。

写过 Go 的读者可以直接从 [第 01 章](01-ask.md) 动手。如果只是对模型陌生，做完下面的三次实验，跳到 [对照原版](#把原版-dsh-的-typescript-读成执行顺序)。

## 第一次用终端，从哪里开始

已经拿到仓库并装好 Go 的读者，可以直接看下一节。

1. 准备 Go 1.26.12 或更高版本。还没有安装时，按 [Go 官方安装说明](https://go.dev/doc/install)中的 macOS 步骤操作。安装后重新打开终端。
2. 在有访问权限的 GitHub 账号下打开这个仓库。熟悉 Git 可以直接克隆。第一次接触 GitHub，在仓库首页点 `Code`，选择 [Download ZIP](https://docs.github.com/en/repositories/working-with-files/using-files/downloading-source-code-archives)，解压后打开整个文件夹。主线可用解压版。用历史标签重做 100 个小实验时再用 Git。
3. 在编辑器里打开这个文件夹，新建一个终端。终端是输入命令和看运行结果的地方。下面以 macOS 为例，用 `ls` 列出当前目录的文件。你要能同时看到 `README.md`、`book`、`go` 和 `tests`。如果只看到一层同名文件夹，先进入那一层。

## 先看一次完整运行

在终端里一行一行执行。`cd go` 进入项目里的 `go` 文件夹，本页只进入一次。看到版本后，第三行准备一份完整示范，最后一行才运行它。

```sh
cd go
go version
go run ./cmd/learn demo
go run ./_demo/cmd/shop 3
```

为什么进入目录后才查版本？项目的 `go.mod` 规定了使用的 Go 版本。若电脑里有多套工具链，在仓库根目录和 `go` 目录执行 `go version` 的结果可能不同。第一次还可能需要下载对应工具链。

`go run` 会编译并执行指定目录的程序。`demo` 只把前五章已经写好的代码放进 `_demo`。这份示范只用 Go 标准库，不碰你接下来要写的 `_work`。最后的 `3` 是购买数量。第一次编译可能稍慢。这里的“模型”是一个按固定规则返回结果的 Go 函数，不需要联网提问，也不会真的下单。

```text
当前清单 [catalog_status catalog_total]
1  user        report 3
2  assistant   call-1→catalog_status call-2→catalog_total
3  tool       call-1 catalog:ok
4  tool       call-2 total:21
5  assistant   catalog:ok | total:21
```

拿纸盖住第 3 行及以后。第 2 行里有 21 吗？它只写了两张请求单。`call-1` 和 `call-2` 是单号。第一张查商品目录是否可用，第二张查总价。现在只揭开第 3 行。你已经知道目录可用，仍不知道单价。到第 4 行价格才出现。最后一行把两个工具各自的结果读给你听。

再想想，五行里哪几行是模型写的？只有第 2 和第 5 行。第一次模型只看第 1 行，第二次看第 1 到 4 行。把单子分发给工具、收好结果、再找模型的人，就是这本书要你写的程序。

## 一次改一个数，再收回一项权限

先写下三次运行中第 4 行分别会显示什么。都在 `go` 目录运行。

```sh
go run ./_demo/cmd/shop 4
go run ./_demo/cmd/shop -status-only 4
go run ./_demo/cmd/shop 0
```

| 这次改动 | 第 4 行中 `call-2` 的结果 | 该找谁解释 |
| --- | --- | --- |
| 数量从 3 变成 4 | `total:28` | [工具](../go/learn/03_call.go) 把数量乘以 7 |
| 仍然买 4 件，但只允许查看状态 | `tool_denied` | [权限检查](../go/learn/05_policy.go) 在计算前拒绝 |
| 恢复权限，改成买 0 件 | `invalid_arguments` | 已经允许查价，数量却不在 1 到 100 之间 |

既然不允许查价，为什么第 2 行还有请求？打开 `_demo/cmd/shop/main.go`，在[程序入口](../go/learn/cmd/shop/main.go)找到 `report`。这个模型故意每次都提两项要求。这样就算模型不听话，我们仍能检查是谁在执行前挡住了它。

## 读懂一个函数

先不管文件头和括号。找到 [第 01 章](../go/learn/01_ask.go) 里的这一行。

```go
func Ask(ctx context.Context, model Complete, prompt string) (string, error)
```

读作“调用 Ask，需要传三个东西，会还回来两个东西”。这个写法是单独展示的函数签名，完整函数还需要花括号和里面的语句。

| 从左到右读 | 这次传进来的是什么 | 如果你写过别的语言 |
| --- | --- | --- |
| `ctx context.Context` | 调用者传来的停止信号等信息 | 可以先从取消请求理解，类似前端的 `AbortSignal` |
| `model Complete` | 负责回答的函数 | 像传一个回调，函数本身也有类型 |
| `prompt string` | 用户写下的那句话 | Go 把类型写在变量名右边 |
| `(string, error)` | 一次返回文字和错误 | 先检查 `err != nil`，出错就把错误往上交 |

再去读 [测试](../go/learn/01_ask_test.go) 的 `calls++`。每调用一次模型，计数就加一。你会用这行证明用户只输入空格时，程序连一次模型调用都没有发出。

## 把原版 DSH 的 TypeScript 读成执行顺序

点开下面的四个原版链接。先沿着动词找输入输出，再去找类型。`this` 表示当前对象，`await` 表示这里要等结果才能继续这条路径。它本身不能证明一个工具和另一个工具是并行的。

| 回到小票 | 去原版找什么 | 用 Go 核对 |
| --- | --- | --- |
| 第 1 行 | [`send`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L167-L177) 收下消息，唤醒处理循环 | [Ask](../go/learn/01_ask.go) 直接调用，还没有收件箱 |
| 第 2 行 | [`assistant/message`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L555-L570) 先记助手，再挑出 `tool-call` | [Loop](../go/learn/04_loop.go) 先追加 `reply`，再检查 `Calls` |
| 第 3、4 行 | [`tools.execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L571-L581) 交给工具系统 | 先读 [Guard](../go/learn/05_policy.go)，再读 [Catalog](../go/learn/03_call.go) |
| 第 5 行之前 | [`boundaryMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L706-L724) 从会话投影下一次请求 | [Recorder](../go/learn/08_trace.go) 记录模型收到的角色和调用单号 |

这四个位置在原版里会被多次经过。原版把消息放进收件箱，从事件记录恢复上下文，还能调度一批工具。小票程序先把整个流程放在一个函数里。等你能说出每一行是谁写的，就可以沿着后续章节把这些能力一项项加回来。

## 现在轮到你写

仍在 `go` 目录。第一条命令准备两个文件，第二条命令检查你的代码。第一次应看到测试失败。

```sh
go run ./cmd/learn 01
go test -v ./_work -run '^Test01'
```

回到编辑器左边的文件列表，展开 `go`，再展开 `_work`。打开 `01_ask.go`，找到 `// TODO`。编辑后保存，再执行第二条。不要在终端里粘贴 Go 函数体。文件名末尾带 `_test.go` 的是检查规则，先保留原样。

| 看到的提示 | 先做什么 |
| --- | --- |
| 找不到 `go` 命令 | 检查 Go 已安装，重新打开终端，确认 `go version` 有输出 |
| `compile: version ... does not match go tool version ...` | 在 `go` 目录分别执行 `go version` 和 `go tool compile -V`。如果版本不同，检查终端是否手动指定了另一套旧的 `GOROOT`，让 Go 命令和编译器使用同一份安装 |
| 找不到 `go.mod` 或 `cmd/learn` | 在编辑器确认终端所在文件夹有 `go.mod`、`learn` 和 `cmd` |
| `FAIL` 和“空输入应在调用前被拒绝” | 练习已启动，翻到第 01 章第 3 节 |
| `imported and not used` | 暂时移除没有使用的导入，写到那一步再加回来 |
| `PASS`，或 `ok` 后面有 `(cached)` | 去掉缓存试一次 `go test -count=1 -v ./_work -run '^Test01'` |

[回到全书目录](README.md) · [去第 01 章改出第一次成功](01-ask.md)
