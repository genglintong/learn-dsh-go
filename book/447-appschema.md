# 447 为什么在配置目录看到了停用的插件

前台和后台使用同一个文件插件。前台启用，后台停用。现在让模型帮忙排查“为什么后台没看到工具”。如果目录只列启用项，后台记录就会消失。如果直接把原配置交给模型，机器上的目录和值也会跟着出去。

先把三个概念分开。包名标识插件实现，行号标识这次装配中的位置，声明描述可以填写哪些字段。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 447
go test -v ./_work -run '^Test447'
```

打开 `_work/447_appschema.go`，补全 `ListDeskRows`。先读[测试输入和预期](../go/learn/447_appschema_test.go)，再核对[参考实现](../go/learn/447_appschema.go)。

## 让列表只回答它该回答的问题

构造三行，按顺序是 timer、front、back。后两行包名相同。请求 `name=file, offset=1, limit=1`。

1. 先按包名过滤，余下两个条目。对每个条目计算状态。后一个条目就算有配置声明，停用时也要报告 `inactive`。
2. 用新结构体承接公开字段。基础题只留带前缀的编号和状态，原来的 `LocalValue` 根本没有对应成员。
3. 对已经过滤的切片取一页，保留总数 2。想看前台的声明，用 `include:front` 精确查询，这能避开两个实例包名相同的问题。

运行时还区分承载子树的行、没有 Config 的插件和能提供结构声明的插件。查到 `maxFiles.default = 8` 说明不配置时的默认值，即便实际启动时改成 2，声明的默认值依然是 8。

## 用反例检查实现

先对原始三行切第 2 项，再筛包名。你会拿到 front。按请求语义需要的是 back。在测试中插入一个不相关的 timer，正是为了让这两个算法给出不同答案。

再造一个已停用但定义齐全的条目。若先检查有没有 JSON Schema，它会被误报成可用。把运行状态检查放在读取声明之前。

## 原版 DSH 怎样处理这一步

- [`liveConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/inspect-config.ts#L30-L40)　从树节点、停用实例到可用声明，跟踪返回分支。包有配置声明不保证当前实例已经启动。
- [`listing`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/inspect-config.ts#L42-L44)　原版目录只取身份和状态。比较完整运行对象和目录对象，哪些信息完全没有流向工具结果？
- [`queryLiveConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/extensions/cordis-host-runner/src/inspect-config.ts#L102-L117)　注意筛选、slice 和 total 的先后。entry 查询对比 name 查询究竟用哪个标识？

原版从 Loader 实例和插件生命周期对象判断当前状态。Go 和 TS 在这组实验中使用已合并的应用行、已实现的平台条件和固定声明。原版某些详情包含包安装路径，课程版主动省略本机安装位置，不交付生效配置里的私人值。运行中任意第三方插件的状态仍须另行核验。

## 进阶实作　为什么在配置目录看到了停用的插件

```sh
go run ./cmd/learn -deep 447
go test -overlay=./_deep447/overlay.json -v ./internal/appspec -run '^TestDeep447'
```

编辑 `_deep447/configs.go` 中的 `configs`。检查[进阶断言](../go/internal/appspec/deep447_test.go)，再对照 [Go 运行时](../go/internal/appspec/configs.go)和 [TypeScript 的 `configs`](../ts/app-tools.ts)。

进阶题给同一个包建两个实例，并在其中一个实例配置里加合成标记。断言检查返回对象中既没有该标记，停用的实例也没有声明。最后从仓库根执行 `node --test --test-name-pattern='^DSH sdk .*inspects effective' tests/contract.mjs`，核对跨页读取和实际平台禁用的条目。

[446 两位操作员说的明早是同一个时间吗](446-appzone.md) ← [全书目录](README.md) → [448 接口文档怎样带上恰好够用的类型](448-apptypes.md)
