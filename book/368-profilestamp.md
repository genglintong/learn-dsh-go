# 368 配置一样为什么有时必须再跑一次

上章中重复刷新两次，必须重复报告重启原因。可编辑器在同一份补丁保存后连发两次通知，通常又不想重复启动。决定要不要再跑，既要看输入，也要看是谁发起的，以及上一次处理是否成功。

在 `go` 目录运行

```sh
go run ./cmd/learn 368
go test -v ./_work -run '^Test368'
```

在 `_work/368_profilestamp.go` 补全 `RefreshDecisions`。先读[用例](../go/learn/368_profilestamp_test.go)，再对照[参考实现](../go/learn/368_profilestamp.go)。

## 只给成功处理的输入盖章

先把已选包列表和补丁文本组成一对值，记录最近一次成功的组合。第零次读到库存并建立基线，第一次补丁将库存停用，第二次读到完全相同的补丁。

| 情景 | 哪几次实际进入协调 |
| --- | --- |
| 第一次成功，第二次自动通知 | 0、1 |
| 第一次失败，第二次自动通知 | 0、1、2 |
| 第一次成功，第二次手动重试 | 0、1、2 |

试着把标记写在执行之前。第一次启动失败，第二次就把坏状态当作已经完成，这是这个练习要抓的故障。手动刷新允许直接查看源码变化，即使配置本身没有变。

原版 DSH 的 [`lastBundles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L393-L399) 先判断清单里的选择有没有变，[`lastInputs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L398-L410) 还会合并多层补丁。原版应用层的 [`requiredIds`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L415-L427) 让某些失败绝不能降成旧告警。你刚刚要求启用的条目属于这一类。

## 进阶实作　只记录成功处理的输入

```sh
go run ./cmd/learn -deep 368
go test -overlay=./_deep368/overlay.json -v ./internal/plugin -run '^TestDeep368'
```

在 `_deep368/hot.go` 重建 [`refresh`](../go/internal/plugin/hot.go)，用[进阶测试](../go/internal/plugin/deep368_test.go)检查。

## 把重复通知和重复失败区分开

先只改实现文件，模拟相同配置的自动通知，原来的实例应继续运行。再手动刷新，才看到新版。然后追加一个启动会失败的条目。第一次报错，第二次相同故障作为已有警告返回，第三次自动通知才被去重。把该条目标成必需，再次刷新应该失败。

[Go 的完整实验](../go/internal/plugin/hot_test.go)与 [TS 输入签名](../ts/plugin-hot.ts)都从一次读取取得选择和补丁，避免先组合一份内容、稍后又为另一份内容计算标记。课堂这里只跟踪当前配置目录的包清单和一份补丁。原版还跟踪主目录及其他覆盖文件。

[367 同名包换目录为何要求重启](367-mappedmove.md) ← [全书目录](README.md) → [369 新代码能加载再停旧库存](369-preparesource.md)
