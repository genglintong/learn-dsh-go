# 372 一条命令如何找到单次任务入口

前一章让插件更新失败后还能恢复。现在换一个使用者，给流水线一条命令 `dsh headless --json 查库存`。它只想问一次，拿到答案和退出码就结束。哪个组件有权拿走第一个词？

在 `go` 目录运行

```sh
go run ./cmd/learn 372
go test -v ./_work -run '^Test372'
```

在 `_work/372_oneshot.go` 补全 `RunWords`。先读[用例](../go/learn/372_oneshot_test.go)，再对照[参考实现](../go/learn/372_oneshot.go)。

## 动手跟一次状态变化

1. **定位第一个词**。找到 `switch args[0]`。启动器只检查开头属于自己的部分。首词不匹配时不要继续向后搜索，正文中也可能提到命令名。
2. **移除命中的入口**。找到 `return args[2:], true`。显式入口消耗两个词，短写只占一个。先确认调用者确实选择这个任务应用。
3. **保留原始词序**。找到 `return args[1:], true`。余下的词还包含应用选项。这里展示转交内容，原版启动器还会分离自己的补丁选项。

## 原版 DSH 在哪里做这件事

- [`expanded`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L215-L219) 首词是普通名字时补出启动配置选项，插件子命令和已有开关有独立含义。
- [`resolveBoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L121-L128) 分开保存启动配置、按序补丁和应用参数，避免启动器直接解释任务正文。
- [`headlessCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L53-L65) 进入单次运行应用后才识别任务参数、会话号、权限与输出选项。

## 进阶实作　保留原始参数交给任务解析器

```sh
go run ./cmd/learn -deep 372
go test -overlay=./_deep372/overlay.json -v ./internal/headless -run '^TestDeep372'
```

在 `_deep372/args.go` 重建 [`Split`](../go/internal/headless/args.go)，用[进阶测试](../go/internal/headless/deep372_test.go)检查。

先运行 `go run ./cmd/dsh headless --help`，再换成 `go run ./cmd/dsh --profile headless --help`。两次都应显示帮助且无需模型。故意把首词换成 `rpc`，观察小练习将调用权交还启动器。课程入口这里只识别 headless 的三种写法。

对照 [TypeScript 的 `splitHeadless`](../ts/headless-args.ts) 和 Go 的 `Split`，试用短写和两种长写，追踪启动器把哪些词交给应用。

[371 回退时旧库存也起不来了](371-recoverbatch.md) ← [全书目录](README.md) → [373 解析还没成功怎样知道错误写到哪](373-jsonflag.md)
