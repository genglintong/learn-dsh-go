# 352 同一份清单为何要返回两种形状

上一次已经从五行里取到了需要的两行。现在打开包记录，里面还有一个声明行列表。管理界面要显示升级提示和推荐状态，模型只想拿一个准确标识去操作。两种读者各自需要哪些字段？

在 `go` 目录运行

```sh
go run ./cmd/learn 352
go test -v ./_work -run '^Test352'
```

在 `_work/352_toolview.go` 补全 `VisiblePluginKeys`。先读[用例](../go/learn/352_toolview_test.go)，再对照[参考实现](../go/learn/352_toolview.go)。

## 从可公开的清单开始

先读[宿主公开视图](../go/internal/plugin/public.go)。它已经处理本机目录和模块名。此处练习的输入是处理过的字段名，千万别拿下面这个省略列表去过滤一份任意的原始配置。

```text
包         name   meta   update   listedByDefault   rows
第一条声明 rowId  meta
模型所见   name   rows
其中一行   rowId
```

第一步只跳过通用的 `meta`。第二步根据当前层是否为包，跳过另外两个管理标记。第三步把 `rows` 留在外层，再对每个子项重做第一步。试着漏掉第三步，外层看起来一模一样，真正送出的内容却仍带内层数据。

原版 DSH 从 [`listPlugins`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L129-L131) 或包清单取得条目，取当前页，再用对象解构排除不需要的字段。[`listedByDefault`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L132-L136) 只在包分支处理，[`declared`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L134-L139) 是每个声明行去掉管理信息后的剩余字段。在 [TS 课程实现](../ts/sdk-plugin-tool.ts) 中找到对应的 `map`。

## 进阶实作　构造模型看到的一页且保留宿主清单

```sh
go run ./cmd/learn -deep 352
go test -overlay=./_deep352/overlay.json -v ./internal/plugin -run '^TestDeep352'
```

在 `_deep352/tool.go` 重建 [`Page`](../go/internal/plugin/tool.go)，用[进阶测试](../go/internal/plugin/deep352_test.go)检查。

## Go 的两个变量为什么一起变了

先写 `out := row` 再 `delete(out, "meta")`，看进阶测试的最后两条断言。Go 复制了 map 的引用，原始清单也失去这个键。改为 `maps.Clone` 再试。还有一项会失败，因为复制外层 map 并没有把 `rows` 内部每一个 map 也复制一遍。

给输出另建一个行切片，逐个复制要改的声明行再删键。最终对照三处，宿主持有的清单仍是原样，模型拿到精简后的这一页，返回的 `total` 仍等于全部公开条目数。这个实验还检查越界时必须返回 `[]`，让客户端可以直接遍历。

[351 五行清单怎样分三次取完](351-pluginpage.md) ← [全书目录](README.md) → [353 请求没写全和查不到插件有什么区别](353-twoerrors.md)
