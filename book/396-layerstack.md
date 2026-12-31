# 396 跟踪一件商品在四层配置中的价格

同一件商品有四处可能写价格。包给了 5 元，店里写 7 元，这台机器统一要求 9 元，临时促销要求 12 元。排查问题时只看最后一份文件很容易误判，先把输入顺序完整还原。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 396
go test -v ./_work -run '^Test396'
```

打开 `_work/396_layerstack.go`，补全 `StackPrice`。先读[测试输入和预期](../go/learn/396_layerstack_test.go)，再核对[参考实现](../go/learn/396_layerstack.go)。

## 先用整数还原装配顺序

练习把每次写入保存在 `[]int` 中。对没有配置的层，使用 `nil` 指针。对明确写入的零元，传入指向整数 0 的指针。在 Go 里这两个输入可以被可靠地区分。

| 输入层 | 值 | 当前序列 |
| --- | --- | --- |
| bundle | 5 | `[5]` |
| profile | 7 | `[5 7]` |
| home | 9 | `[5 7 9]` |
| 第一份 CLI 补丁 | 9 | `[5 7 9 9]` |
| 第二份 CLI 补丁 | 12 | `[5 7 9 9 12]` |

1. 先放包层值。只看默认配置时在这里返回。这个分支能救出一份可读的基线，即使用户层已经坏了。
2. 按 `profile`、`home` 的顺序检查指针，存在就解引用。注意全局层写在后面。
3. 追加全部命令行补丁。再在 12 元后重放一次 9 元，最后就是 9 元。不能用集合去重。

## 用反例检查实现

将指针判断改为只有大于零才采纳，免费商品立刻恢复成原价。修正后再对比本章和第 398 章的输出。这里保留两次 9 元，因为它们是两次输入。后面计算变化来源时，第二次 9 元不会贡献新标签。

## 原版 DSH 怎样处理这一步

- [`collectConfigDumpLayers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/dump-config.ts#L51-L61)　从每个包的名称和补丁列表开始，查看 defaultOnly 的判断发生在访问任何用户文件之前。
- [`homePatchPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/dump-config.ts#L59-L69)　把同一个字段写进两个文件，按追加次序预测最后看到的值。较靠近配置目录的文件不一定胜出。
- [`patchFiles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/profile-boot.ts#L223-L235)　把导出层次与实际启动时传入的 patchFiles 对读，一次列出两个文件，核对重复项的相对顺序。

运行时 `OverlayPaths` 返回的是路径列表，包层由 `Selection.Layers` 单独装入。真实 `headless` 与 SDK 启动同样使用这个顺序，但只消费课程支持的插件配置。原版启动过程中还要做模块解析。TS 也会在命令发出的工作目录把额外路径转为绝对路径，顺序保持不变。

## 进阶实作　跟踪一件商品在四层配置中的价格

```sh
go run ./cmd/learn -deep 396
go test -overlay=./_deep396/overlay.json -v ./internal/launcher -run '^TestDeep396'
```

编辑 `_deep396/layers.go` 中的 `OverlayPaths`。用[进阶断言](../go/internal/launcher/deep396_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/layers.go)和 [TypeScript 的 `overlayPaths`](../ts/launcher-layers.ts)分别追踪同一个输入。

用[贯通实验](../docs/labs/launcher.md)看真实 YAML。为了不安装报价插件，实验从空包列表起步，第一笔可见价格是店铺的 7 元。把两份 `--patch` 的次序交换，先写预测再运行。注意 `config` 整体替换，7 元旁边的旧标记为什么消失了？

[395 可选补丁缺席和读取失败有何区别](395-layerread.md) ← [全书目录](README.md) → [397 相对插件路径到底从哪里开始算](397-pluginurl.md)
