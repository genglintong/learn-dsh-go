# 250 为什么写空表会隐藏选项

你先用内建两款模型跑通了商店助手。现在有一个演示环境，只想让同事选择 `store`。把它写到 `models` 里，菜单应该有一个选项还是三个？再把这一项删除，和改成 `models: []` 相比，会发生什么？

在 `go` 目录运行

```sh
go run ./cmd/learn 250
go test -v ./_work -run '^Test250'
```

在 `_work/250_replacecatalog.go` 补全 `CatalogChoice`。先读[用例](../go/learn/250_replacecatalog_test.go)，再对照[参考实现](../go/learn/250_replacecatalog.go)。

## 这次保留键本身

打开 [Go 配置入口](../go/cmd/dsh/sdk_model_catalog.go)。看到 `llm-deepseek` 这一行以后，先把宿主允许的凭据引用取出来，其余字段交给解析器。拿到 `map[string]any` 后，不要只取单个返回值。用 Go 的第二个返回值把“这个键存在”留下。

```go
raw, provided := fields["models"]
```

做三次实验。第一轮不写这个键，记录内建顺序。第二轮传入空数组，记下 `provided` 的值。第三轮只写 `store`，再查结果里有没有内建的 Flash。第一次走内建分支，第二次与第三次都要验证显式列表，长度分别为零和一。练习用简写名字帮助观察顺序，进阶版换回实际模型结构。

## 进阶实作　拆开路线和整表替换

```sh
go run ./cmd/learn -deep 250
go test -overlay=./_deep250/overlay.json -v ./internal/discovery -run '^TestDeep250'
```

在 `_deep250/official.go` 重建 [`ParseOfficial`](../go/internal/discovery/official.go)，用[进阶测试](../go/internal/discovery/deep250_test.go)检查。

试着把判断临时改成“只要长度为零就使用内建表”。这会让读者主动隐藏的两款模型重新出现在菜单里。再试着用 `delete(fields, "models")` 把公共字段和模型表拆开。如果没有先复制映射，调用人再次读取同一批字段时就会看见缺省状态。进阶测试同时检查传入的键是否还在。

## 原版 DSH 分两次解析的理由

[`deepSeekConfigFields`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts#L98-L106) 声明模型列表和通用参数的默认值。进入 [`resolveModels`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/config.ts#L144-L152) 时，只有值缺省才用内建数组，因此空数组可以保持原样。API Key 插件的 [`resolveAdapterOptions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/config.ts#L51-L61) 再组合协议、引用和目录刷新条件。

[TypeScript 的 officialOptions](../ts/official-provider.ts) 用 `Object.hasOwn` 保留同一个存在位。课程把主机地址留给启动环境，防止项目文件替宿主改写凭据目标。原版支持更多部署配置。这里验证的是模型表在一个有效配置中的替换语义，多份配置如何叠加是另外一个问题。

下一章会用一张有意抄得完全相同的表。你可以先猜猜，只要写过 `models`，是否就必然关闭刷新。

[249 先把一行模型配置读对](249-catalogentry.md) ← [全书目录](README.md) → [251 改了一个端口还会刷新吗](251-followlisting.md)
