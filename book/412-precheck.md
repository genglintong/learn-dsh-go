# 412 查不到版本时为什么还可能继续安装

同一次安装会遇到三种消息。仓库超时，库存包没有版本资料。另一个包明确要求更高的运行时。第三个也有冲突，但店主批准过这一对精确版本。你会在哪一种情况下提前停止？

上一章得到了待查目标，这一章决定这些证据是否足以阻止安装。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 412
go test -v ./_work -run '^Test412'
```

打开 `_work/412_precheck.go`，补全 `FirstDenial`。先读[测试输入和预期](../go/learn/412_precheck_test.go)，再核对[参考实现](../go/learn/412_precheck.go)。

## 不要把“未知”压成一个布尔值

把元数据查询写成可注入的 Go 函数，返回 `PreflightResult`。调用者只用三个字段就能说明判断依据。

| Known | Conflict | Exempt | 下一步 |
| --- | --- | --- | --- |
| false | 未知 | 未知 | 没有预判依据，保留安装后检查 |
| true | false | 无关 | 继续 |
| true | true | true | 精确例外已经覆盖此冲突 |
| true | true | false | 提前拒绝，不运行安装 |

1. 顺序查询 `unknown → stock → old → tea`。把访问过的名称追加到测试里的 `calls`。
2. 只有 `Known && Conflict && !Exempt` 才能得出明确的拒绝。把命中项的名称交给上层，在启动外部进程前返回。
3. 本练习采用遇到首个拒绝便停止的策略。令 stock 为已豁免项、old 为冲突项。访问记录应是前三项，tea 不会被读取。

真正的流程有两个时间点。预查读的是“将要安装的版本”，安装后读的是 `node_modules` 里实际落盘的包和它声明的成员。两份数据可能不同，预查顺利也不能跳过后者。

## 用反例检查实现

把没有回复当成拒绝，本地压缩包和暂时查不到的仓库包都容易被误伤。把没有回复当成已经通过所有检查，则 `late` 可以带着冲突版本进入运行时。恢复两阶段判断，做一次[晚发现冲突的实验](../docs/labs/plugin-command.md)，确认安装曾被调用，最终旧清单仍被恢复。

## 原版 DSH 怎样处理这一步

- [`namedSpecManifest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L182-L201)　本地目录可读清单，仓库目标需要查询，压缩包可能必须等安装以后才有可校验的内容。
- [`evaluatePluginCompatibility`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L87-L102)　先找到无法满足的运行时要求，再带着包名、实际版本和当前版本检查精确授权。
- [`preflight`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L367-L382)　沿预查异常和已知冲突两条出口分别往下走，确认只有哪一种情况在启动安装前返回。

原版尽量查询所有具名目标，把已知冲突汇总后一次返回。课程在第一个确定冲突处停止，给出受控诊断，不复述外部响应。原版会收集 `--registry=` 参数，课程使用经校验的单个仓库地址。明确离线时课程不发起仓库预查，仍会在允许的本地目录范围内检查清单。

## 进阶实作　查不到版本时为什么还可能继续安装

```sh
go run ./cmd/learn -deep 412
go test -overlay=./_deep412/overlay.json -v ./internal/plugin -run '^TestDeep412'
```

编辑 `_deep412/package_cli.go` 中的 `preflightCLI`。检查[进阶断言](../go/internal/plugin/deep412_test.go)，再对照 [Go 运行时](../go/internal/plugin/package_cli.go)和 [TypeScript 的 `preflightCLI`](../ts/plugin-cli.ts)。

进阶测试在两个临时目录中放好店铺和本地库存包。先写 `engines.dsh` 为 `>=14`，带 `--offline` 运行预查。读到本地冲突仍会拒绝。再给这一对版本写入精确豁免，重新运行。最后故意拼错包路径，检查返回值表达的是没有预查证据，正式安装并未因此获得成功回执。

[411 为什么查询依赖时不该先访问包仓库](411-installspecs.md) ← [全书目录](README.md) → [413 诊断只留四字节为什么终端能看到整段](413-livetail.md)
