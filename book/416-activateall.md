# 416 同批有一个平台不支持其余插件怎么办

现在有两个新插件。库存 stock 能在当前机器上运行，收据 receipt 只支持另一种平台。包管理器已经把它们都写进 dependencies。如果检查完第一个就保存一次，第二个失败时用户会看见怎样的店铺？

本章的目标很具体。检查失败时依赖仍在，整份启用顺序保持原样。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 416
go test -v ./_work -run '^Test416'
```

打开 `_work/416_activateall.go`，补全 `CommitSelection`。先读[测试输入和预期](../go/learn/416_activateall_test.go)，再核对[参考实现](../go/learn/416_activateall.go)。

## 在内存中计算，在最后一次保存

把上一步产出的候选作为输入。`current=[base]`，`next=[base stock receipt]`，`added=[stock receipt]`。测试把平台检查和清单写入做成两个回调，这样可以直接数清每类副作用。

| 分支 | 检查记录 | 写入尝试 | 对外报告已更新 |
| --- | --- | --- | --- |
| 两个插件都支持 | stock、receipt | 1 | 是 |
| 第二个不支持 | stock、receipt | 0 | 否 |
| 顺序本来就一样 | stock、receipt | 0 | 否 |
| 文件不可写 | stock、receipt | 1 | 否 |

1. 先对每一个新增包检查宿主平台，再确认它的补丁可读。测试用 `check` 表示这两项检查的结果。如果遇到错误，此时没有任何选择写入。
2. 候选与原列表逐项相同就结束。比较必须考虑次序，插件集合相同也可能存在顺序修改。
3. 整份候选只交给 `save` 一次。这里给它一份独立副本，避免修改调用者仍在观察的候选。最后依据错误决定是否返回已更新。

原子替换的边界只是一份清单文件。pnpm 写入依赖发生在前面，不能指望一次文件改名顺带撤销已经发生的外部安装。

## 用反例检查实现

故意在检查循环里保存每个通过的插件。receipt 失败时，调用记录会显示至少有一次写入。修复以后要求写入次数精确为零。进阶测试还要比较清单的原始字节，防止“重写了一遍旧内容”被误当成“拒绝时没有写入”。

## 原版 DSH 怎样处理这一步

- [`assertBundlePlatform`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/bundle-platform.ts#L27-L35)　为名称非法、格式无效和合法却不支持当前机器这三类输入分别跟一次错误出口。
- [`unsupported`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L113-L124)　观察依赖检查结束后在哪一行统一拒绝，判断先成功加入候选的插件有没有机会写进清单。
- [`saveManifest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L89-L93)　查看原子写入只替换哪个文件，说明为什么依赖的安装成功并不能保证插件已写进启用列表。

原版会收集所有不支持当前平台的包名再统一拒绝，课程遇到首个错误返回。两端都在检查通过之后才写启用顺序，平台拒绝时依赖保留。安装后校验如果更早就发现版本冲突或包内容无法核对，会进入另一条恢复路径。第 417 章会让这条路径也失败一次。

## 进阶实作　同批有一个平台不支持其余插件怎么办

```sh
go run ./cmd/learn -deep 416
go test -overlay=./_deep416/overlay.json -v ./internal/plugin -run '^TestDeep416'
```

编辑 `_deep416/package_cli.go` 中的 `activateCLI`。检查[进阶断言](../go/internal/plugin/deep416_test.go)，再对照 [Go 运行时](../go/internal/plugin/package_cli.go)和 [TypeScript 的 `activateCLI`](../ts/plugin-cli.ts)。

进阶测试显式模拟 Linux 宿主，并给第二个包写 `platforms: ["aix"]`。先核对没有启用任何新增层，再把这项限制移除重跑。重新读文件，除了顺序还要检查普通依赖 paper 仍在、旧的 theme 和嵌套 extra 字段仍在。此处的固定宿主用于验证分支，本机真实运行的系统可以不同。

[415 安装成功后谁决定插件的启用顺序](415-layerselect.md) ← [全书目录](README.md) → [417 安装失败后怎样知道真的恢复了](417-installend.md)
