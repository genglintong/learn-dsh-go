# 423 改了文件工具的配置，为什么还是不能用

插件包明确禁用了文件工具，店铺后来把 `write` 改成 `true`。模型仍然看不到写工具。负责配置的人已经检查过 YAML，拼写、缩进和工具 ID 都正确。

本章把同一行拆成两个独立字段。`disabled` 控制整行是否挂载。`config` 存放挂载以后要使用的配置。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 423
go test -v ./_work -run '^Test423'
```

打开 `_work/423_flagrow.go`，补全 `FoldSwitch`。先读[测试输入和预期](../go/learn/423_flagrow_test.go)，再核对[参考实现](../go/learn/423_flagrow.go)。

## 一个布尔值表达不了三种输入

读下面三份修改，按顺序写出每一层结束时的配置名和开关。练习用字符串代表完整配置，进阶版会换回真实对象。

| 层 | 本次写入 | 保存的配置 | 保存的 disabled |
| --- | --- | --- | --- |
| 库存包 | `disabled: true` 及 `config: read` | read | true |
| 店铺层 | `config: write` | write | true |
| 主目录层 | `disabled: false` | write | false |

1. 先想想把 `Disabled` 声明成普通 `bool` 会怎样。第二行没有提供开关，解码后的零值也会是 `false`。它和第三行的显式启用就无法区分。
2. 小练习用 `*bool` 表示“可能存在的布尔值”。`nil` 表示没有提供。非空时用 `*patch.Disabled` 读出用户明确写入的值。配置名同样使用指针。
3. 对每个字段单独写一个 `if`。不要改成 `else if`，因为第一层同时提供两个字段。每一层结束时都要能回答“如果现在停止，最后保留了什么”。
4. 真实实现把 `config` 当作整份配置替换。若新对象只有 `write`，先前对象里的 `read` 不会从上层自动继承。第 424 章再由插件填入默认值。

## 用反例检查实现

把循环里的判断改成“有配置就把禁用标志清掉”。第二层就会过早打开文件工具。运行[贯通测试](../go/cmd/dsh/bundle_lab_test.go)里的“配置没有启用插件”，模型仍会点名调用 `write`。正确行为是收到错误，临时项目没有收据。

第二个陷阱是只处理 `true`。这样一来，第三层的 `false` 永远不能恢复工具。试着在阅读器里逐步从“先禁用”切到“再换配置”和“显式启用”。

## 原版 DSH 怎样处理这一步

- [`bundlePatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/patch.ts#L40-L47)　原版编辑器先从已有补丁中寻找匹配的目标。分清省略 disabled 和写入 false 的不同含义。
- [`applyEntryPatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L857-L864)　原版把各层送入同一套补丁算法。检查第二层替换 config 时有没有顺便说要清除 disabled。
- [`enabledEntry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L506-L514)　沿原版的启用判断寻找 disabled 的读取点。解释为什么只有配置内容还不足以断定工具已经注册。

原版编辑器 `writePluginEnabled` 查找已有目标和明确设置的值，组合器依次应用补丁。`enabledEntry` 还会在判断已加载条目时读取它的禁用状态。这里分别涉及编辑配置、合并配置和判断启用三个时间点。

Go 用 `fileToolSettings` 暂存两个字段，TS 在 `loadSDKConfig` 中分别保存 `filesDisabled` 和 `fileFields`。从 Go map 读取字段时，键本身是否出现已经可见，所以进阶版直接遍历给出的键，无需再构造指针。

## 进阶实作　改了文件工具的配置，为什么还是不能用

```sh
go run ./cmd/learn -deep 423
go test -overlay=./_deep423/overlay.json -v ./cmd/dsh -run '^TestDeep423'
```

编辑 `_deep423/sdk_files.go` 中的 `apply`。检查[进阶断言](../go/cmd/dsh/deep423_test.go)，再对照 [Go 运行时](../go/cmd/dsh/sdk_files.go)和 [TypeScript 的 `loadSDKConfig`](../ts/sdk-model-catalog.ts)。

让 `apply` 收到 `{"disabled": "false"}`，比较字符串与布尔值。补回字段验证后再跑第二层的断言，确认原配置已经替换，禁用标志还在。打开[下一章](424-mountedfiles.md)前，先猜一下 `config: {}` 会注册几个工具。

[422 同一份会话为什么两种模板要改不同的行](422-fixedhome.md) ← [全书目录](README.md) → [424 空配置会让写工具重新出现吗](424-mountedfiles.md)
