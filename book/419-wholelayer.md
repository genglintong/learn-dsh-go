# 419 两份补丁坏了一份，前一份算不算数

库存包把文件工具收紧为只读。促销包有两份文件，第一份准备开启写入，第二份只写了半个 YAML 数组。最后还有一份合法的收银配置。进程读完以后，模型能否得到促销包单独留下的写入能力？

构造这个故障时，不要把整个包删掉。让第一份文件确实读成功，才能区分“包从未被找到”和“读到一半被淘汰”。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 419
go test -v ./_work -run '^Test419'
```

打开 `_work/419_wholelayer.go`，补全 `ReadyLayers`。先读[测试输入和预期](../go/learn/419_wholelayer_test.go)，再核对[参考实现](../go/learn/419_wholelayer.go)。

## 找到唯一可以交付的地方

小练习把每份文件缩成一个单词。`read(path)` 返回单词和成功标志，第二个返回值为 `false` 可以表示读取失败，也可以表示解析失败。它们在这一层的恢复动作相同。

| 当前动作 | 当前包暂存区 | 已经交给宿主 | 已跳过 |
| --- | --- | --- | --- |
| 读完 stock | 交付后清空 | read | 空 |
| sale 的第一份成功 | write | read | 空 |
| sale 的第二份失败 | 丢弃 | read | sale |
| 读完 last | 交付后清空 | read、edit | sale |

1. 外层 `range` 遍历包，进入每个包时重新声明 `pending`。内层 `range` 遍历这个包的所有路径。
2. 只有成功读取的行才能加入暂存区。错误发生时跳出内层循环。如果直接 `return`，后面的合法包也会丢。
3. 内层循环结束后，比较暂存条数和承诺的文件数。小练习约定一份文件只返回一行，空文件列表拒绝。所有文件都成功才用 `append(active, pending...)` 交付。

真实文件可以有很多行，也可以是合法的空列表，不能拿补丁行数对比文件数。运行时让 `bundleLayer` 负责读完一个包，调用者只在没有错误时追加整个返回值。

## 用反例检查实现

把 `active = append(active, row)` 放到内层循环里。第二份文件解析出错以后，`write` 会出现在已生效列表里。修复后，应该只看到 `read` 和 `edit`。查看测试里的 `visited`，坏文件之后仍有另一个包的路径，坏包剩下的路径则没有继续读取。

再把坏文件修好。不要改店铺的 `package.json`。下一次启动会重新接纳整个包，证明跳过本轮读取没有取消长期选择。

## 原版 DSH 怎样处理这一步

- [`bundlePatchFiles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L55-L61)　单个路径与路径数组统一成列表。读取前就能知道一个包承诺了几份文件。
- [`loadOverlayPatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L555-L563)　跟进必需补丁的文件读取和语法解析，确定抛错时第一个文件的值还停在谁手中。
- [`skippedBundles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L800-L809)　在 flatMap 和 layers.push 之间画一条线。若前一步出错，原版只把这个包记入跳过列表。

原版 `loadProfileDirectory` 在同一个 `try` 内处理包的解析、主机条件、版本校验和文件列表。`flatMap` 的结果成功产生以后才执行 `layers.push`。`catch` 保存本包的跳过原因，继续下一个包。Go 返回 `(Layer, error)`，TS 使用异常。两边都把成功交付的时刻放在所有文件之后。

包层与用户层的失败语义不同。用户明确传入的 `--patch` 损坏会使整体启动失败。不能把跳过可选包的处理扩展到所有覆盖文件。

## 进阶实作　两份补丁坏了一份，前一份算不算数

```sh
go run ./cmd/learn -deep 419
go test -overlay=./_deep419/overlay.json -v ./internal/launcher -run '^TestDeep419'
```

编辑 `_deep419/layers.go` 中的 `bundleLayer`。检查[进阶断言](../go/internal/launcher/deep419_test.go)，再对照 [Go 运行时](../go/internal/launcher/layers.go)和 [TypeScript 的 `bundleLayer`](../ts/launcher-layers.ts)。

进阶断言会写出真实的 `first.yml` 和 `last.yml`，随后替换第二份文件。把断点放到 `startup` 返回后，比较手头的 `start.Changes` 和下一次调用取得的值。回到[安装后恢复](417-installend.md)再问一次，这两章哪些操作真的改动了清单？

[418 店铺换了名字，怎样选对要启动的程序](418-appshape.md) ← [全书目录](README.md) → [420 检查过的值为什么不能等到启动时再读](420-bootdata.md)
