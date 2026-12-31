# 405 已经写出完整的 JSON 为何退出码仍是 1

把 `headless --dump-config-schema` 的 stdout 保存到文件。文件里有标题、有全部顶层条目，也能成功解析成 JSON。为什么脚本仍走了失败分支？这一章把上一次任务的退出码知识用到另一种交付物上。

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 405
go test -v ./_work -run '^Test405'
```

打开 `_work/405_schemaexit.go`，补全 `WriteSchemaStatus`。先读[测试输入和预期](../go/learn/405_schemaexit_test.go)，再核对[参考实现](../go/learn/405_schemaexit.go)。

## 把一个命令拆成三份证据

`stdout` 留给机器，`stderr` 留给诊断，退出码留给调用者。三者必须分开捕获。练习用两个 `bytes.Buffer` 代替终端，用一个整数代替进程退出。

| complete | 诊断示例 | 标准输出 | 退出码 |
| --- | --- | --- | --- |
| true | 无 | 一份 JSON | 0 |
| true | 一条未命中的补丁提示 | 一份 JSON | 0 |
| false | 部分约束无法表达 | 一份 JSON | 1 |
| 任意 | 输出设备关闭 | 不承诺完整 | 1 |

1. 用 `json.NewEncoder(out).Encode` 写文档。先检查返回错误。写入失败时不能宣告成功。
2. 有提示时单独写到 `diagnostic`。禁止把解释文字混到 JSON 前后，否则脚本无法把 stdout 直接交给解析器。
3. 最后依据完整性返回状态。`complete` 必须始终存在，即使值为 false，也不能被 `omitempty` 省掉。

## 用反例检查实现

故意让函数一看见不完整就直接返回 1。退出码对了，测试却读不到文档。再反过来，只要成功写完 JSON 就返回 0，依赖这个结果的自动化会忽略受限声明。恢复三个独立步骤，断言要同时读取两个缓冲区和返回值。

## 原版 DSH 怎样处理这一步

- [`complete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/document.ts#L165-L173)　分别找出错误诊断、受限条目与同名多种声明对完整性的影响。单条普通警告不必然导致失败。
- [`stdoutWrite`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/dump-config-schema.ts#L33-L42)　查看原版如何临时重定向插件导入时的输出，又如何在 finally 恢复原通道，保证只写出一份 JSON。
- [`exitCode`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/dump-config-schema.ts#L42-L48)　检查每条诊断的位置如何出现在标准错误中，再看已经打印文档之后为什么仍可能设置退出码为一。

原版在导入可信插件期间临时把普通输出转去标准错误，结束后恢复，再写文档。课程不执行外部插件，Go 的 `emitSchema` 与 TS 同名函数直接交付生成结果。固定版本下 `sdk-minimal` 的 37 条完整，`headless` 的 104 条中有一条投影受限，退出 1。两者都没有因此发起模型请求。

## 进阶实作　已经写出完整的 JSON 为何退出码仍是 1

```sh
go run ./cmd/learn -deep 405
go test -overlay=./_deep405/overlay.json -v ./internal/launcher -run '^TestDeep405'
```

编辑 `_deep405/launch.go` 中的 `emitSchema`。用[进阶断言](../go/internal/launcher/deep405_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/launch.go)和 [TypeScript 的 `emitSchema`](../ts/launcher.ts)分别追踪同一个输入。

运行[完整实验](../docs/labs/launcher.md)的第三段。先分离输出，再取 `x-cordis.complete`、`entries` 与 `diagnostics`。最后给一个不存在的命令行补丁。那是装配前的输入错误，会留下空 stdout，与已经交付部分文档的退出 1 必须分开处理。

[404 只给真正命中的补丁套上校验规则](404-patchscope.md) ← [全书目录](README.md) → [406 谁拿走了插件名后面的帮助开关](406-plugintail.md)
