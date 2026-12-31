# 294 指定一个失效的预设能退回默认吗

昨天的快捷方式还在请求 `old`。今天店长删掉了它，把默认项换成 `gift`。如果所有查找失败都自动回退，原本只读的任务就可能拿到写入能力。先决定用户选了谁，再看这个选择能否满足。

在 `go` 目录运行

```sh
go run ./cmd/learn 294
go test -v ./_work -run '^Test294'
```

在 `_work/294_presetchoice.go` 补全 `ResolvePresetID`。先读[用例](../go/learn/294_presetchoice_test.go)，再对照[参考实现](../go/learn/294_presetchoice.go)。

## 一次只走一条分支

| 这次指定 | 个人默认 | 部署默认 | 去目录找谁 |
| --- | --- | --- | --- |
| store | gift | gift | store |
| 空 | gift | store | gift |
| 空 | 空 | store | store |
| old | gift | store | old |

先把可选编号固定成 `store`、`gift`。从左到右看三个来源，碰到第一个非空名字就停止。只有此时才去查目录。第四行要返回“未找到”。再把三个来源清空，结果变成“未指定”。前者应让人重新选择，后者可以让维护者配置默认值。

试着把查找放进循环，遇到陌生编号就 `continue`。第四行会变成 `gift`。这正是这个测试要抓住的权限变化。

## 进阶实作　严格解析第一个有效来源

```sh
go run ./cmd/learn -deep 294
go test -overlay=./_deep294/overlay.json -v ./internal/preset -run '^TestDeep294'
```

在 `_deep294/registry.go` 重建 [`requested`](../go/internal/preset/registry.go)，用[进阶测试](../go/internal/preset/deep294_test.go)检查。

## 找到声明和拿到工具分两步

原版 DSH 的 [`defaultId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L80-L82) 每次读取实时设置里的 `selectedDefault`，缺省才查部署的 `default`。[`requested`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L84-L92) 接收显式选择，有了编号以后 [`resolve`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry/src/index.ts#L231-L237) 只查一次定义，并附上可能的失败原因。

课程 Go 把这两步分别放在 `requested` 和 `Resolve`，空字符串表示未指定。原版用 `undefined` 表示缺省。对照 [TypeScript 注册表](../ts/preset.ts)时注意这种表示差异。进阶测试专门造一个没有默认值的空注册表，不依赖机器上任何配置。

回到上一单元的在线设置，用[宿主测试](../tests/sdk-preset-host.mjs)中 `settings/update` 的例子，把默认值从 `observer` 改为 `empty`。保存后另开一个会话看请求，旧会话保持原来的选择。

[293 可选列表的第一项就是默认吗](293-presetorder.md) ← [全书目录](README.md) → [295 两套预设都叫库存服务会串吗](295-presetservice.md)
