# 237 一条覆盖里有两个字段冲突怎么办

商店模型的远端窗口是 8700，管理员给它写了两项覆盖，窗口改为 12000，再指定一个图片预算。启动时这两个数字都能通过格式检查。等服务端目录到达，才知道模型只接受文本。现在应该保留已经通过的窗口，还是整条退回？

在 `go` 目录运行

```sh
go run ./cmd/learn 237
go test -v ./_work -run '^Test237'
```

在 `_work/237_modeloverride.go` 补全 `TryWindow`。先读[用例](../go/learn/237_modeloverride_test.go)，再对照[参考实现](../go/learn/237_modeloverride.go)。

## 做一个不能留下半成品的操作

用 `previous` 记住原值，把 `window` 和 `pixels` 当作修改提议。先写成“数字正确就替换窗口”，再运行 `Test237Atomic`。第二个断言会告诉你，窗口已经变了，整组配置却无法执行。使用者下次打开配置页，会误以为两项都生效了。

现在先检查图片预算与视觉能力是否相容。只有所有条件都成立才一次返回新窗口与成功标记，否则保留 8700 和失败标记。报错交给配置界面，目录仍可以提供原来的模型。再勾选支持图片，确认同一份预算和窗口可以同时生效。

## 进阶实作　让整条覆盖一起成功或退回

```sh
go run ./cmd/learn -deep 237
go test -overlay=./_deep237/overlay.json -v ./internal/discovery -run '^TestDeep237'
```

在 `_deep237/resolve.go` 重建 [`applyOverride`](../go/internal/discovery/resolve.go)，用[进阶测试](../go/internal/discovery/deep237_test.go)检查。

[账号配置样例](../examples/account.patch.yml) 只覆盖 `store-chat` 的窗口和说明。用进阶测试把候选模型复制出来，先合并 `inputModalities`，随后再验证图片字段。Go 的 map 遍历顺序不固定，若依赖“先读到输入类型，再读到预算”就可能时好时坏。连续运行下面的命令检查改动。

```sh
go test -overlay=./_deep237/overlay.json -count=50 ./internal/discovery -run '^TestDeep237'
```

## 原版 DSH 的两次验证

在 [`resolveOverride`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/config.ts#L59-L76) 中，配置还没有遇到实际的模型。等目录返回，[`withOverride`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L105-L117) 才将组合后的结果交给适配器检查。出错时 [`discovered`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src/index.ts#L99-L111) 会更新提供方诊断。课程 [TypeScript 实现](../ts/discovery.ts) 和 Go 都保留失败模型的编号供检查，当前控制器不会把整份配置诊断发给选择器。要排查覆盖未生效，先查 `OverrideErrors`。

[236 模型改成纯文本时要清掉什么](236-modellayer.md) ← [全书目录](README.md) → [238 选项里没有的模型还能继续用吗](238-offered.md)
