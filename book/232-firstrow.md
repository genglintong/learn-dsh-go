# 232 同名模型的第二行能覆盖第一行吗

假设服务先给了一个名为 `A` 的模型，没有声明支持 Messages。稍后又给了同名的第二行，补上了支持声明。写一个 `map[string]Model` 逐项赋值，最后会看到什么？这种很自然的写法会让第二行悄悄改掉第一行的能力。

在 `go` 目录运行

```sh
go run ./cmd/learn 232
go test -v ./_work -run '^Test232'
```

在 `_work/232_firstrow.go` 补全 `FirstModels`。先读[用例](../go/learn/232_firstrow_test.go)，再对照[参考实现](../go/learn/232_firstrow.go)。

## 先把顺序稳定下来

给函数传 `["fast", "", "shop", "fast"]`。第一步只读编号，暂时不看能力。准备一个集合回答“这个编号见过吗”，再准备一个切片回答“界面先显示谁”。

| 刚读到的值 | 已保留的顺序 | 跳过行数 |
| --- | --- | --- |
| fast | fast | 0 |
| 空串 | fast | 1 |
| shop | fast、shop | 1 |
| fast | fast、shop | 2 |

先把判重放在追加之后，观察测试里多出的末项。改成只有首次出现且非空时才登记并追加。最后用总行数减去保留数。测试还特意区分 `Shop` 和 `shop`，没拿到大小写等价的协议就不要擅自合并。

## 进阶实作　保留下游需要的证据

```sh
go run ./cmd/learn -deep 232
go test -overlay=./_deep232/overlay.json -v ./internal/discovery -run '^TestDeep232'
```

在 `_deep232/listing.go` 重建 [`Parse`](../go/internal/discovery/listing.go)，用[进阶测试](../go/internal/discovery/deep232_test.go)检查。

回到开头的两条 A。进阶测试会再塞入一个数字编号、一条空记录与一个可用的 B。预期跳过三行，留下的 A 仍不可用。全表都没有可识别的模型时，解析应返回 `INVALID_RESPONSE`，让调用方有机会保留旧目录。用 [共用夹具](../tests/fixtures/directory.json) 的 `ordered` 与 `invalid-2` 观察两种状态。再读 [TypeScript 的 parseModelListing](../ts/discovery.ts)，找 `seen.add` 相对于能力判断的位置。

## 原版 DSH 怎样保留拒绝依据

[`fieldsOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L85-L89) 过滤对象形状，[`parseModelListing`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listing.ts#L207-L229) 先登记编号才解析可选字段。下一个阶段的 [`refusals`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L124-L141) 需要知道 A 被列出过且不可用。如果这一步把 A 删掉，后面可能把它当成目录从未提到的名称，错误地放行请求。第 238 章会实测这条差别。

[231 问价格之前去哪里找模型](231-listingpath.md) ← [全书目录](README.md) → [233 接口说能收图片就一定能对话吗](233-modelinputs.md)
