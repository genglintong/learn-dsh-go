# 390 把一行参数交给两个解析器

第 372 章用 `headless` 认出一次性任务。现在让两个人共用同一条命令。负责启动的人要加一份价格补丁，提问的人恰好想讨论 `--dump-config` 这个词。

把下面一行当作解析器的输入。先别在终端执行，本章只拆参数，不需要安装 `dsh`、创建 `sale.yml` 或调用模型。

```text
dsh headless --patch sale.yml --json -- --dump-config
```

把命令按空格拆开看，最危险的错误是扫到最后一个词就开始导出配置。这样用户收不到回答，脚本却可能拿到退出码 0。我们先给不同的解析器划清责任。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 390
go test -v ./_work -run '^Test390'
```

打开 `_work/390_argprefix.go`，补全 `ArgumentPrefix`。先读[测试输入和预期](../go/learn/390_argprefix_test.go)，再核对[参考实现](../go/learn/390_argprefix.go)。

## 用切片保存分界线

传给小练习的是已经去掉 `dsh headless` 的部分。Go 切片可以看作指向数组某一段的窗口。把变量改为 `words[2:]` 会前移窗口，调用方的原数组没有被删除。

| 当前首词 | 本步拿走什么 | 切片剩余部分 |
| --- | --- | --- |
| `--patch` | 开关和紧随它的一个值 | `--json -- --dump-config` |
| `--json` | 启动器不再取词 | `--json -- --dump-config` |
| 应用开始解析 | 应用处理 `--json` 和分隔符 | 任务正文为 `--dump-config` |

1. 先做双词形式，访问 `words[1]` 前判断长度。最后一个词恰是 `--patch` 时应返回失败。
2. 再做单词形式 `--patch=sale.yml`。一个分支前移两格，一个分支前移一格。统一在分支后检查文件名非空，再追加到 `patches`。
3. 一旦不认识当前词就返回完整后缀。把 `--help` 放在文件名的位置试一次，确认参数的角色由位置决定。

## 用反例检查实现

试着把默认分支改成跳过一个词继续扫描。第一个断言会发现应用丢了自己的开关。恢复立即返回后，第一组补丁只有 `a.yml` 和 `b.yml`，`--json` 后面的 `--patch literal` 仍然是一整段。

## 原版 DSH 怎样处理这一步

- [`expanded`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L215-L219)　把首词改成 shop 再改成 --patch，观察短写只在第一个位置展开，选择器不会在后缀中重新生效。
- [`collect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L82-L91)　把两个 --patch 连写，再令后一项的值等于 --help，单值收集器仍只消费紧挨着的一个参数。
- [`passThroughOptions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L169-L183)　顺着未知选项和位置参数的设置看停止条件，再检查启动器为何不能把任务里的 --dump-config 拿走。

Go 的 `Parse` 先复用第 372 章的 `headless.Split`，另有一条通路处理先写补丁再写长选择器。TS 的 `parseLauncher` 用下标保存停止位置。两端都把选完配置之后的后缀传给真实应用。原版借助 Commander 配置传递行为，课程显式写循环，并保留早期的 `run`、`rpc` 等教学命令。

## 进阶实作　把一行参数交给两个解析器

```sh
go run ./cmd/learn -deep 390
go test -overlay=./_deep390/overlay.json -v ./internal/launcher -run '^TestDeep390'
```

编辑 `_deep390/args.go` 中的 `Parse`。用[进阶断言](../go/internal/launcher/deep390_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/args.go)和 [TypeScript 的 `parseLauncher`](../ts/launcher-args.ts)分别追踪同一个输入。

用 `--patch=a.yml --profile headless --patch b.yml --json -- --dump-config` 走一遍进阶测试，再检查 `Request.Patches` 和 `Request.Args`。多写一次选择器应在启动前失败。想看实际请求，运行[贯通实验](../docs/labs/launcher.md)末尾的单次任务测试，回环模型会检查它收到的正文。

[389 启动就失败时还该输出哪些信息](389-startupfail.md) ← [全书目录](README.md) → [391 先选定唯一的配置导出模式](391-dumpchoice.md)
