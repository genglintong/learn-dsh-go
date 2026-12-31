# 238 选项里没有的模型还能继续用吗

把一段已经选好模型的会话关掉。下次启动时，目录里看不到旧模型了。如果代码只允许从下拉框选择，会话就无法恢复。如果完全忽略目录，服务端明确拒绝的模型也可能被发送。先把一个“模型列表”拆成三张用途不同的表。

在 `go` 目录运行

```sh
go run ./cmd/learn 238
go test -v ./_work -run '^Test238'
```

在 `_work/238_offered.go` 补全 `ModelUse`。先读[用例](../go/learn/238_offered_test.go)，再对照[参考实现](../go/learn/238_offered.go)。

## 三个问题分别问谁

- 打开选择器要问 `Offered`。只展示可以推荐给新用户的模型，保留服务端顺序。
- 恢复已选模型时要问 `Resolution`。原来的内建模型可能还有上下文和图片策略可用。
- 准备发送前要问 `Refusals`。明确说需要升级或不支持的条目，不能因为能力表里还有记录就被放行。

基础题里 `shop` 同时被内建和拒绝。把查拒绝原因的语句挪到查询内建能力之后。此时界面仍能隐藏它，恢复路径却错误通过了。把检查移回第一步，再输入 `outside`。得到“直通”表示允许向兼容服务尝试这个名称，不能据此宣称它能处理图片。

## 进阶实作　拆开显示集合和恢复集合

```sh
go run ./cmd/learn -deep 238
go test -overlay=./_deep238/overlay.json -v ./internal/discovery -run '^TestDeep238'
```

在 `_deep238/resolve.go` 重建 [`Resolve`](../go/internal/discovery/resolve.go)，用[进阶测试](../go/internal/discovery/deep238_test.go)检查。

运行 `go test -v ./internal/discovery -run '^TestCatalog/gates$'`。从[夹具](../tests/fixtures/directory.json)顺着 `gates` 数出三个可选项和四条解析记录。其中 `deepseek-v4-pro` 有内建能力，也有一条拒绝。再改看 `none-offered` 和 `fallback`。拿到有效目录但全部被拒绝时，选择器为空。连有效目录都没拿到时，使用内建回退。对照 [TypeScript 的 resolveListedCatalog](../ts/discovery.ts)，找出判断这两种输入的那一行。

## 对照原版 DSH 的执行顺序

从 [`resolveListedCatalog`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L103-L133) 进入解析，到 [`resolution`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L151-L164) 看补回内建模型的位置，最后查 [`refuseListedModel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L172-L182)。课程账号入口在初始化时提前报告已确认的拒绝，实际调用前还要复查一次。原版适配器在准备模型调用时拒绝。三端对照的是拒绝代码和零次推理请求，错误返回给哪个入口仍有区别。

[237 一条覆盖里有两个字段冲突怎么办](237-modeloverride.md) ← [全书目录](README.md) → [239 切换账号后为什么不能复用旧目录](239-listscope.md)
