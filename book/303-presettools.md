# 303 不把工具列给模型就够了吗

一个只读预设从模型请求里移除了 `todo_write`。现在让模拟模型故意请求这个名字。若运行时仍查宿主的完整注册表，模型即使没有看过工具描述，也可能改写任务列表。

在 `go` 目录运行

```sh
go run ./cmd/learn 303
go test -v ./_work -run '^Test303'
```

在 `_work/303_presettools.go` 补全 `NarrowPresetTools`。先读[用例](../go/learn/303_presettools_test.go)，再对照[参考实现](../go/learn/303_presettools.go)。

## 先求交集，再试着绕过目录

宿主有 `read`、`write`、`todo` 三项。预设列出 `todo`、`bash`、`read`、`read`。按宿主顺序逐项问“预设里有它吗”，结果只有 `read` 和 `todo`。预设多写一个陌生名字不能安装命令工具，重复声明也不会新增实例。

用两次失败来检查边界。第一次让预设为空，模型应看到零个工具。第二次指定只读，模型仍请求写入。检查三件事，缺少任何一个都不足以证明权限生效。

| 观察点 | 预期 |
| --- | --- |
| 请求工具目录 | 只有 read |
| 工具结果 | UNKNOWN_TOOL |
| 会话事件 | 没有 todo/write |

## 进阶实作　展示与执行共用同一份工具表

```sh
go run ./cmd/learn -deep 303
go test -overlay=./_deep303/overlay.json -v ./harness -run '^TestDeep303'
```

在 `_deep303/tools.go` 重建 [`Restrict`](../go/harness/tools.go)，用[进阶测试](../go/harness/deep303_test.go)检查。

## 找到两次查找的共同入口

原版 DSH 的 [`selectRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L479-L484) 沿代理作用域链定位注册表。[`getAll`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L385-L387) 用于取得可用定义，[`get`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L371-L373) 按名称取单项。两个调用都携带作用域。

Go 的 `Restrict` 用新切片保存筛过的工具。只复用原切片的前半段会覆盖另一个会话的目录，所以测试还会回去读取完整表。进阶实验用基础商品工具，宿主在 [Go 的 limitTools](../go/cmd/dsh/sdk_presets.go) 和 [TypeScript 的 exposeTools](../ts/sdk.ts) 落实同一规则。

再跑[宿主用例](../tests/sdk-preset-host.mjs)中的程序工具场景。模型表面只看到 `run_code`，它生成的程序又能调用一组内部工具。必须先收窄内部表，再生成可用函数的说明。否则模型从说明里还能读到已经被撤掉的委派能力。

[302 预设详情里哪些字段可以发给客户端](302-presetview.md) ← [全书目录](README.md) → [304 工具变少后怎样重写委派说明](304-presetprompt.md)
