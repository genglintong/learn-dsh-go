# 406 谁拿走了插件名后面的帮助开关

店铺里装了库存插件。有人执行 `dsh plugin --profile shop why stock --help`，想看包管理器的查询帮助，程序却打印了 DSH 的帮助。哪一段参数被错误拿走了？

把 `argv` 当成一列已经切好的词。终端在启动程序前已经处理了引号，这一章不需要自己写一个分词器。先弄清三个角色，启动器选择管理入口，管理入口选定店铺，最后包管理器解释 `why`。只有前两步属于 DSH。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 406
go test -v ./_work -run '^Test406'
```

打开 `_work/406_plugintail.go`，补全 `PluginTail`。先读[测试输入和预期](../go/learn/406_plugintail_test.go)，再核对[参考实现](../go/learn/406_plugintail.go)。

## 在第一个陌生词处把控制权交出去

先在纸上标出位置。练习的输入已经去掉了最前面的 `plugin`。

| 读取前还剩什么 | 本步动作 | 已选配置 | 下一位读者 |
| --- | --- | --- | --- |
| `--profile shop why stock --help` | 消费开关和相邻的值 | `shop` | DSH |
| `why stock --help` | 确认 `why` 不是选择器，停在当前位置 | `shop` | pnpm |
| `stock --help` | 由对方解析查询目标和帮助选项 | `shop` | pnpm |

1. 用 `strings.Cut` 只切第一个等号。`--profile=shop` 和分开的写法消耗的词数不同。把 `--profile=` 识别为显式空值，不能从后面借一个词。
2. 第一次读完选择器，把结果放在局部变量 `name` 中。在边界前又见一个选择器，即使值相同也拒绝。
3. 遇到第一项转交词就返回剩余切片。Go 切片会共享底层数组，后面想改路径时要另做一份拷贝。这里不写原数组也不再扫描。

把命令改成 `plugin --profile shop why --profile audit`。此时第一个 `--profile` 选定 shop，第二个属于查询参数。两者位置不同，解析权限也不同。

## 用反例检查实现

把 `--help` 的检查移动到循环之前，扫描整个切片。`plugin --help` 仍能通过，`why stock --help` 却会消失。修复后再试一个相反的输入 `plugin why --profile shop`。已经遇到 `why`，没有选出配置，必须拒绝。不能为了凑出一个合法请求回头从后缀取值。

## 原版 DSH 怎样处理这一步

- [`requiredOption`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L197-L207)　先看子命令恢复自己的帮助选项，再观察缺少配置选择器时为什么不能启动包管理器。
- [`selectProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L88-L97)　重复写相同名称也要拒绝，核对第一次选择是何时交给后续参数解析器的。
- [`runPlugin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/bin.ts#L52-L57)　沿着分发处检查传入的是原始参数数组，最终退出码仍来自实际管理命令。

原版用 Commander 的子命令和透传选项实现边界。课程用 Go 的短循环和 TypeScript 的数组切片实现同一判断。正式入口另外处理 `plugin -h`，返回帮助时不会创建目录。原版允许桌面宿主显式管理保留的 desktop 配置，课程命令行不提供这项特权。

## 进阶实作　谁拿走了插件名后面的帮助开关

```sh
go run ./cmd/learn -deep 406
go test -overlay=./_deep406/overlay.json -v ./internal/launcher -run '^TestDeep406'
```

编辑 `_deep406/plugin.go` 中的 `parsePlugin`。检查[进阶断言](../go/internal/launcher/deep406_test.go)，再对照 [Go 运行时](../go/internal/launcher/plugin.go)和 [TypeScript 的 `parsePlugin`](../ts/launcher-args.ts)。

在 `Parse` 上打断点，先传 `["plugin","--help"]`，再传 `["--profile","plugin","--dump-config"]`。前者命中子命令，后者只是名为 plugin 的配置。继续跟到 `Execute`，观察管理入口为什么要在调用 `Prepare` 之前返回。对照[整条调用链](../docs/labs/plugin-command.md)第一步，从尚不存在的目录开始核实帮助没有副作用。

[405 已经写出完整的 JSON 为何退出码仍是 1](405-schemaexit.md) ← [全书目录](README.md) → [407 为什么风险开关不能写两次](407-versionargs.md)
