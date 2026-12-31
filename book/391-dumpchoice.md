# 391 先选定唯一的配置导出模式

对着同一份店铺配置，你可能想查三件事。安装时自带哪些行，叠加补丁后真正留下哪些行，编辑器能提前发现哪些错误。三者分别由 `--dump-default-config`、`--dump-config`、`--dump-config-schema` 提供。现在给一个进程同时传进两个不同开关，stdout 应该属于哪一个？

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 391
go test -v ./_work -run '^Test391'
```

打开 `_work/391_dumpchoice.go`，补全 `ChooseDump`。先读[测试输入和预期](../go/learn/391_dumpchoice_test.go)，再核对[参考实现](../go/learn/391_dumpchoice.go)。

## 先画一个不会产生副作用的判定表

练习里用 `default`、`effective`、`schema` 缩写。函数还会收到补丁和应用参数的数量。`("", true)` 表示启动应用，`("", false)` 表示拒绝，只有看完两个返回值才知道该不该继续。

| 已选模式 | 补丁数 | 应用词数 | 处理 |
| --- | --- | --- | --- |
| 无 | 1 | 2 | 交给应用 |
| schema，schema | 1 | 0 | 输出一份 Schema |
| effective，schema | 0 | 0 | 拒绝两种格式争用一个输出 |
| default | 1 | 0 | 拒绝会被忽略的显式输入 |
| effective | 0 | 1 | 拒绝无法模拟的应用参数 |

1. 让 `chosen` 从空串开始，遇到合法名字才赋值。后一个名字和它相同可以继续，遇到不同名字立刻拒绝。
2. 没有导出时把应用词完整保留下来。选择导出后，哪怕多余的词是 `--help`，也无法通过应用启动来解释它。
3. 最后单独检查默认层。普通导出和 Schema 都要允许附加补丁。

## 用反例检查实现

把验证写成 `len(modes) > 1`，同一种布尔开关重复出现也会报错。让程序返回集合的种类数后，重复的 `schema` 可以通过。再给一次 `default` 加一份补丁，必须在输出任何字节前失败。

## 原版 DSH 怎样处理这一步

- [`resolveBoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L121-L131)　把三个布尔开关分别置真再数长度，重复指定同一种导出与同时要求两种输出得到不同结果。
- [`defaultOnly`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/args.ts#L132-L145)　先检查有没有应用参数，再看只导出包层时怎样拒绝额外补丁，避免让调用者误以为它已生效。
- [`runDumpConfigSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/bin.ts#L58-L72)　沿着两个导出分支分别看到 YAML 和 JSON 的处理函数，核对控制流没有进入启动应用的分支。

原版的三个布尔值天然会折叠重复开关。Go 的 `Parse` 先去重，再由 `validateDump` 在最后一次写入 `Request.Mode`。TS 用 `Set` 保留种类。实验刻意把所有错误简化为一个布尔值，运行时会告诉用户冲突原因，也会避免复述可能含隐私的参数内容。

## 进阶实作　先选定唯一的配置导出模式

```sh
go run ./cmd/learn -deep 391
go test -overlay=./_deep391/overlay.json -v ./internal/launcher -run '^TestDeep391'
```

编辑 `_deep391/args.go` 中的 `validateDump`。用[进阶断言](../go/internal/launcher/deep391_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/args.go)和 [TypeScript 的 `validateDump`](../ts/launcher-args.ts)分别追踪同一个输入。

在进阶测试里给 `Request.Args` 填入 `--help`，分别令模式列表为空和仅含 `Dump`。检查两次调用之后的 `Mode`。单独运行 `headless --help` 仍应显示应用帮助，`headless --dump-config --help` 必须失败。

[390 把一行参数交给两个解析器](390-argprefix.md) ← [全书目录](README.md) → [392 把配置名限制在一层目录内](392-profileleaf.md)
