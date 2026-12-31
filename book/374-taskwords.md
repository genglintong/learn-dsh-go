# 374 任务里有横线时命令该怎么拆

把 `查` 和 ` 库存` 两个词交给程序。第二个词带了前导空格，所以它们中间最终应有两个空格。随手调用清理空白的函数就会丢掉输入细节。

在 `go` 目录运行

```sh
go run ./cmd/learn 374
go test -v ./_work -run '^Test374'
```

在 `_work/374_taskwords.go` 补全 `TaskWords`。先读[用例](../go/learn/374_taskwords_test.go)，再对照[参考实现](../go/learn/374_taskwords.go)。

## 动手跟一次状态变化

1. **确定占位符能否单用**。找到 `if word == "-"`。多个词里夹着单个短横线，程序就无法确认是命令输入还是管道输入，先拒绝歧义。
2. **只添加一个分隔空格**。找到 `task := strings.Join`。连接相邻的词时插入空格，不要再折叠词内原有空格。空词组交给管道分支处理。
3. **分开解释正文和启动项**。找到 `return task, strings.TrimSpace`。这里只缩小到正文。真实启动服务还要在交互终端检查缺失任务，并校验权限等选项。

## 原版 DSH 在哪里做这件事

- [`program.args`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L117-L120) 单独的短横线代表从管道读取，不能与其他任务词混在一起。
- [`joined`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L121-L127) 用空格连接多个任务词，只为判空做清理，保留正文中的原始空白。
- [`HEADLESS_STARTUP_SERVICE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/startup.ts#L136-L155) 校验会话标识和授权目录，把启动值交给服务，标识保留原样。

## 进阶实作　一次解析任务和全部显式选项

```sh
go run ./cmd/learn -deep 374
go test -overlay=./_deep374/overlay.json -v ./internal/headless -run '^TestDeep374'
```

在 `_deep374/args.go` 重建 [`Parse`](../go/internal/headless/args.go)，用[进阶测试](../go/internal/headless/deep374_test.go)检查。

在进阶测试里先找 `--patch a --patch=b`，然后找正文分界符。前者应留下两层配置，后者后面的 `--库存` 是正文。再试 `- 查`，应在读管道或访问模型前失败。

对照 [TypeScript 的 `parseHeadless`](../ts/headless-args.ts) 和 Go 的 `Parse`，分别测试保留空格、单个短横线和混用参数。

[373 解析还没成功怎样知道错误写到哪](373-jsonflag.md) ← [全书目录](README.md) → [375 已有任务时不要等一个永不结束的管道](375-taskpipe.md)
