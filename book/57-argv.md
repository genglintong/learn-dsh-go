# 57 一个搜索条件怎样变成独立参数

这次用户只给了一句话。

> 帮我修正总价。数量乘单价才是应付金额。

上一章能加载一个叫 `price` 的技能。技能能告诉模型要按分计算，但仓库里究竟哪一个文件实现了总价？以前的练习直接把 `price.go` 交给模型，等于替它做了第一步判断。这一组实验把文件名拿掉。

先把问题缩小。假设目录叫 `-dir here`，需要查找 Go 和 JS 文件中的 `-total`。把这三项用空格拼到 `rg` 后面，程序会收到几个参数？其中哪些会被认成选项？

在 `go` 目录运行，先读 [Test57](../go/learn/57_argv_test.go)，再打开 `_work/57_argv.go`。

```sh
go run ./cmd/learn 57
go test -v ./_work -run '^Test57'
```

首个用例已经同时放进三个容易误读的值。先只修第一处差异，重跑，看下一处。这个练习不启动外部程序。

## 第一步　先说清两种问题

| 工具 | 模型真正要问的事 | `pattern` 的语言 | 回答的最小单位 |
| --- | --- | --- | --- |
| `glob` | 项目里有哪些 Go 文件 | 路径通配表达式 `*.go` | 一条文件路径 |
| `grep` | 哪些代码行定义了总价 | 正则表达式 `func Total` | 路径、行号和命中行 |

`grep` 的 `include` 缩小文件集合，`path` 决定从哪里开始查。在纸上画两列，一列写“去哪找”，另一列写“找什么”。把 `*.{go,js}` 放进第一列，把 `-total` 放进第二列。如果把它们互换，传输的都是字符串，Go 编译器发现不了这个错误。

## 第二步　决定哪些请求在启动进程前就拒绝

打开 [Go 参考实现](../go/learn/57_argv.go) 里的 `OneGlob`。从左向右扫一遍，只需要一个计数器。

| 读到的字符 | `*.{go,js}` 的深度 | 该做什么 |
| --- | --- | --- |
| `{` | 0 → 1 | 进入候选集合 |
| `,` | 1 | 保留，仍是同一个 glob |
| `}` | 1 → 0 | 离开集合 |
| 末尾再加 `,*.md` | 0 | 拒绝顶层列表 |

原版 DSH 的 [`validateInclude`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L67-L78) 还拒绝以 `!` 开头的排除式。调用方只能表达要包含什么。检查花括号深度只为了判定逗号归属，正则和 glob 是否完整合法留给搜索程序。

再读 [`parseGrepArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L90-L101)。`include=""` 表示不筛选，`include="  "` 则是显式无效过滤器。`pattern=" "` 可以用来搜一个空格。把所有字段统一调用一次 `TrimSpace` 会改变后者的含义。基础函数约定空 `root` 代表未给目录，运行时的 [Parse](../go/internal/search/args.go) 还会区分缺字段与显式空路径。

## 第三步　写出进程真正收到的切片

在 `GrepArgs` 里先建立必选项，再按条件追加。验收第一组数据时，按下标读输出。

```go
[]string{
    "--no-config",
    "--json",
    "--regexp=-total",
    "--glob=*.{go,js}",
    "--",
    "-dir here",
}
```

第 2 项把短横线开头的内容固定在选项的值里。第 4 项结束选项解析，第 5 项即使包含空格也只占一个参数。没有 shell 参与，手动添加引号会让引号变成文件名的一部分。

对应原版 [`buildGrepCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L113-L119) 的是中间的参数构造。开头的 `--no-config` 则来自 [`spawnRipgrep`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/ripgrep/src/index.ts#L38-L41)，防止宿主本来的 ripgrep 配置改变本次查询。Go 把两步收进一个函数，调用 [exec.CommandContext](../go/internal/search/process.go) 时再单独传入可执行文件。TS 的 [command 与 searchTools](../ts/sdk-search.ts) 也分开维护参数和执行入口。

## 进阶实作　同时组装两种搜索

```sh
go run ./cmd/learn -deep 57
go test -overlay=./_deep57/overlay.json -v ./internal/search -run '^TestDeep57'
```

[进阶测试](../go/internal/search/deep57_test.go) 会把一个 `grep` 请求和六种 `glob` 输入交给 [Args](../go/internal/search/args.go)。在生成的 `_deep57/args.go` 里修改这个函数。

1. 先让 `grep` 对齐上面的切片。删除 `--` 再跑，观察以短横线开头的目录违反哪个断言。
2. 让 `glob` 使用 `--files`。原版 [`buildGlobCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L93-L120) 要求按修改时间排序，也看隐藏和被忽略的文件，再显式排除六类版本控制目录及其内容。`grep` 没有照搬这套选项。所以列出的文件未必被默认内容检索覆盖。
3. `src/pkg/src/*.go` 的目录段都是字面量。调用已有的 `prune` 能把遍历目录名缩小为 `src` 与 `pkg`，最后仍用完整模式筛文件。换成 `src/**/main.go`、显式指定根目录，或生成的额外选项超过 8 KiB 时放弃这项优化。提前漏掉目录会造成假阴性。

**验收问题**　假设模型要求搜索名为 `--files` 的文本。哪一项保证它仍然是模式？回答里应能写出 `--regexp=--files`，还应能解释为何只在路径前加 `--` 无法替模式解决问题。

下章接上真实进程。先预测一件事，搜索完成却一行都没命中，Go 的 `cmd.Run()` 会不会返回错误？

[56 回执被拦住，技能为什么仍然更新了](56-rescan.md) ← [全书目录](README.md) → [58 没搜到、搜失败和结果不完整怎么分](58-exitcode.md)
