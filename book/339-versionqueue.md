# 339 三个版本同时返回如何保持顺序

库存包当前版本是 1.0.0，列表里又有 1.2.0、2.0.0、3.0.0。管理员只想看最近两个版本。3.0.0 的详情查得慢，2.0.0 先到了。如果每次请求返回就 `append`，用户第一次看到的顺序可能是 2、3，刷新后又成了 3、2。

在 `go` 目录运行

```sh
go run ./cmd/learn 339
go test -v ./_work -run '^Test339'
```

在 `_work/339_versionqueue.go` 补全 `DetailSlots`。先读[用例](../go/learn/339_versionqueue_test.go)，再对照[参考实现](../go/learn/339_versionqueue.go)。

## 给每个请求一个固定位置

1. 先按[候选版本](316-nextrelease.md)那一章的规则去掉旧版并倒序，得到 3、2、1.2。
2. 最多取两项。用 `make([]string, 2)` 一次留好位置。序号一先回就只填位置一，别去动位置零。
3. 等两个位置都处理完再返回。另有一项没有查询，用 `omitted` 表示。若某个已查询的版本失败，应返回查询失败，不能把它算成没查。

## 进阶实作　限制并发读取并保留版本顺序

```sh
go run ./cmd/learn -deep 339
go test -overlay=./_deep339/overlay.json -v ./internal/plugin -run '^TestDeep339'
```

在 `_deep339/package_lookup.go` 重建 [`ListVersions`](../go/internal/plugin/package_lookup.go)，用[进阶测试](../go/internal/plugin/deep339_test.go)检查。

## 并发还得约束多少请求能一起跑

在 [Go 练习驱动](../go/internal/plugin/lesson_driver_test.go)里，版本清单来自另一个 Go 进程。进阶题要求版本 3 在第一行但标有不兼容，版本 2 在第二行并带 `latest` 标签。上线前可以观察两种限制。列表上限控制总共查多少，并发数控制同时在途多少。

原版 DSH 先用 [`newerVersions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L709-L715) 得到有序列表，再让 [`mapConcurrent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L716-L724) 对所选版本查详情。后续请求都沿用刚才答复列表的来源，防止不同来源的信息混在一起。最后看 [`omitted`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L731-L741) 如何计算。Go 让工作协程领取独立序号，拒绝后停止分配，等在途操作结束。[TS](../ts/plugin-package-lookup.ts) 等待所有已启动的工作函数结束。可以把测试的并发设为一，核对结果顺序没有变化。

[338 为什么取最后一个查询结果](338-lookupanswer.md) ← [全书目录](README.md) → [340 输出很多时怎样留下最后的故障](340-outputtail.md)
