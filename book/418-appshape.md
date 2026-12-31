# 418 店铺换了名字，怎样选对要启动的程序

给 `shop` 装上库存包，`--dump-default-config` 已经能读出它的修改。再运行同一个店铺的查价命令，程序却在第一条模型请求之前报出 `profile runtime unavailable in this course`。这是这组实验开始时真实出现的故障。

上一章验收了包管理器的写入结果。本章接手的输入是磁盘上的启用顺序。先跑一次[从店铺到收据](../docs/labs/tool-activation.md)的只读分支，最后应该看到 `[read]`、`total=36` 和 `收据存在 false`。接下来八章解释这个结果怎么来的。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 418
go test -v ./_work -run '^Test418'
```

打开 `_work/418_appshape.go`，补全 `LaunchTarget`。先读[测试输入和预期](../go/learn/418_appshape_test.go)，再核对[参考实现](../go/learn/418_appshape.go)。

## 先把三个名字放在不同位置

| 名字 | 在例子里是什么 | 谁使用它 |
| --- | --- | --- |
| `shop` | 这家店铺的名字 | 决定从哪个目录读 `package.json` |
| `base`、`stock`、`headless` | 启用列表里的三个包 | 决定配置按什么顺序出现 |
| `headless` | 运行一次任务的宿主 | 解析任务参数，打开会话，输出事件 |

同一个单词可能扮演两个角色。这里用 `headless` 作为包的简称，也用它表示 Go 里已经实现的单次任务入口。真实包名带有 `@deepseek-ai/dsh-` 前缀。

1. 把 `[base, stock, headless]` 抄到纸上。在下面另起一行，只抄已知的内置包，得到 `[base, headless]`。保留原先的第一行，后面读库存包还要用。
2. 在 Go 里新建切片 `host`，用 `range` 从左向右追加。给两种已实现的应用各写一个长度检查，放在下标访问之前。空清单也应该得到一个明确结论。
3. 把 `stock` 换成 `web-app`。这时第二行变成三个内置包。课程没有这种组合对应的宿主，返回空字符串，在真正的入口把它转换成错误。

只要一个未知名字，就足以让旧代码的整表相等判断失败。修复时仍要保留外部包。切片属于这一轮的配置快照，不能用 `list[:0]` 复用底层数组来过滤，否则后面看到的原始顺序也会变。

## 用反例检查实现

把所有内置包放进 `map[string]bool`，再用“包含 base 且包含 headless”作判断。试试 `[headless, base]` 和 `[base, headless, web-app]`，两份清单都会被放行。改回按顺序精确匹配，检查这两次都没有启动，再对照只有一个 `sdk-minimal` 的合法配置。

在阅读器里选择“夹一个库存包”，再选“多一个 Web”。说清楚哪一次属于课程的能力边界。

## 原版 DSH 怎样处理这一步

- [`prepareProfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/profile-boot.ts#L193-L199)　原版把名称交给配置加载器。先分清初始化时选择的模板和以后每次启动实际读取的清单。
- [`bundles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile.ts#L784-L795)　按原顺序标出每个被查找的包。想一想为什么课程识别宿主时可以筛选，应用补丁时还必须回到完整列表。
- [`startedBundles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/profile-boot.ts#L325-L337)　原版从已经接纳的层生成 startedBundles，再启动整棵树。课程这里只能选择已有实现的应用入口。

原版 `prepareProfile` 找到并加载配置，`runProfile` 把实际接纳的包名连同补丁交给 Cordis 装配。Cordis 按配置树加载提供服务的插件。原版无需硬编码“两种可用宿主”。

Go 和 TS 在本课程里分别实现了单次任务和最小 SDK，因而先筛出内置包来识别宿主，随后用原列表读取补丁。这个判断只决定往哪个入口走。外部包还要通过下一章的文件、平台及版本检查。

## 进阶实作　店铺换了名字，怎样选对要启动的程序

```sh
go run ./cmd/learn -deep 418
go test -overlay=./_deep418/overlay.json -v ./internal/launcher -run '^TestDeep418'
```

编辑 `_deep418/runtime.go` 中的 `Runtime`。检查[进阶断言](../go/internal/launcher/deep418_test.go)，再对照 [Go 运行时](../go/internal/launcher/runtime.go)和 [TypeScript 的 `runtimeFor`](../ts/launcher-profile.ts)。

在 [CLI 入口](../go/cmd/dsh/main.go)找 `start.Runtime`，在 [TS 入口](../ts/cli.ts)找同名含义的 `start.runtime`。传入 `shop` 的那一刻还不知道走哪条分支。跟到调用 `runHeadless` 或 `startSDK` 的那一行，解释为什么两个入口都需要保留附加层。

[417 安装失败后怎样知道真的恢复了](417-installend.md) ← [全书目录](README.md) → [419 两份补丁坏了一份，前一份算不算数](419-wholelayer.md)
