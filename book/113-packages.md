# 113 怎样列清插件又不暴露安装路径

上一步只允许发送日志。现在只打开插件清单，检查模型端看到了什么。假设同一个读取插件安装在两个目录，提问插件暂时停用，另有一个读取插件的新版本。应该报告几项？

## 从注册项走到包身份

| 目录代号 | 包名 | 版本 | 运行中 | 留下的身份 |
| --- | --- | --- | --- | --- |
| a | read | 1 | 是 | read、1 |
| b | read | 1 | 是 | 已出现 |
| c | ask | 空 | 否 | 跳过 |
| d | read | 2 | 是 | read、2 |

在 `go` 目录运行

```sh
go run ./cmd/learn 113
go test -v ./_work -run '^Test113'
```

在 `_work/113_packages.go` 补全 `ActivePackages`。先读[用例](../go/learn/113_packages_test.go)，再对照[参考实现](../go/learn/113_packages.go)。

第一版如果只用名字做键，旧版本和新版本会互相覆盖。换成可比较的 Go 结构体 `PluginID`，用它作 `map` 的键。目录来自 `PluginEntry`，转换后没有承载路径的字段。最后先按名字、再按版本文本排序，交换输入的前两行，结果应相同。

试着打开 c。未知版本保留为空，排在两个 read 前。这里排序的目的是得到稳定输出，无须判断版本 2 和版本 10 谁更新。

## 原版 DSH 需要解决更多来源

[`activeEntries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/plugin-package-inventory-deepseek/src/index.ts#L137-L146) 过滤未激活、已禁用和分组节点。[`identityFromManifest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/plugin-package-inventory-deepseek/src/index.ts#L63-L69) 从包元数据提取名称和可用版本。[`collectActivePluginPackages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/plugin-package-inventory-deepseek/src/index.ts#L154-L192) 把宿主与当前 Agent 预设里的模块合成一张表，再去重和排序。装了两个同名目录并不一定表示同时运行两个版本。

## 进阶实作　生成有授权的稳定清单

```sh
go run ./cmd/learn -deep 113
go test -overlay=./_deep113/overlay.json -v ./internal/delivery -run '^TestDeep113'
```

在 `_deep113/config.go` 重建 [`List`](../go/internal/delivery/config.go)，用[进阶测试](../go/internal/delivery/deep113_test.go)检查。

运行练习适配的是[Go 的 SDK 配置](../go/internal/delivery/config.go)。课程运行时直接知道启用的模块名，[TypeScript](../ts/sdk-delivery.ts) 也维护同一组接口名。两边省去未知版本，不搜索本机私有安装目录。它们覆盖的是课程配置对应的接口集合，原版从实际加载的 npm 包和预设收集元数据，二者不能据此推断安装环境相同。

回到[上一章的实验](../tests/sdk-delivery.mjs)看 `omits disabled modules`。关掉标题和资源模块以后，清单里应该看不到它们，保留的会话模块仍然可见。最后关闭宿主对清单的授权。此时请求应该完全没有 `dsh_plugin_packages` 字段，和授权后没有活动条目的空数组含义不同。

[112 旧请求最后回来，进度会倒退吗](112-logack.md) ← [全书目录](README.md) → [114 子任务还能继续派活吗](114-depth.md)
