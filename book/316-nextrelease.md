# 316 为什么候选版本十一排在二前面

现在可以解释为什么要查下一个镜像了。接下来假设已经拿到了版本列表。库存插件有两个预览版本 `1.1.0-rc.2` 和 `1.1.0-rc.11`。按普通字符串倒序，字符 2 排在 1 前面，旧版反而浮到了第一行。

在 `go` 目录运行

```sh
go run ./cmd/learn 316
go test -v ./_work -run '^Test316'
```

在 `_work/316_nextrelease.go` 补全 `SortCandidates`。先读[用例](../go/learn/316_nextrelease_test.go)，再对照[参考实现](../go/learn/316_nextrelease.go)。

## 先筛选，再排序

在 Go 小题中，`golang.org/x/mod/semver` 使用带 `v` 的形式。`rc` 表示正式发布前的候选版本，最后一段纯数字按数值比较。请在纸上依次处理这五项。

1. `old` 不是有效版本，丢弃。`v1.0.0+work` 只多了构建信息，和已装的 `v1.0.0` 优先级相同，也丢弃。
2. 两个预览都比当前版本新。先比较数字编号，`rc.11` 排在 `rc.2` 前。
3. 同一主次补丁版本有正式版时，正式版比它们都高。把 `v1.1.0` 放到最前面。只在新的切片上排序，保留原始查询结果。

把已装版本改成 `v1.1.0-rc.2`。还剩两个候选。再升级到正式版，列表应为空。此时“没有更新”和“请求没拿到版本表”要能区分。

## 进阶实作　保留候选的标签和发布时间

```sh
go run ./cmd/learn -deep 316
go test -overlay=./_deep316/overlay.json -v ./internal/plugin -run '^TestDeep316'
```

在 `_deep316/versions.go` 重建 [`NewerVersions`](../go/internal/plugin/versions.go)，用[进阶测试](../go/internal/plugin/deep316_test.go)检查。

真实查询的 `versions` 可能只有一个字符串。先把它规范为列表，再把每个通过比较的原始版本名带回 `time` 和 `dist-tags` 中查找。打开[夹具](../tests/fixtures/plugin.json)的 `newer`，看一个版本为什么能同时标有 `stable` 和 `latest`。保留原名还能避免为比较添的 `v` 破坏反向查找。

## 原版 DSH 保留哪些信息

[`newerVersions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/versions.ts#L38-L45) 处理单值和缺失，[`rcompare`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/versions.ts#L45-L48) 按语义优先级排序，[`prerelease`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/versions.ts#L49-L57) 帮界面识别预发布。上层 [`mapConcurrent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L715-L722) 只查询有限个候选的详情，沿用给出列表的那个源。[课程 TS](../ts/plugin-versions.ts)和 Go 在本章比较同一份离线响应。出现候选只是说明有更新可供了解，能否替换还要看原来的安装。

[315 访问代码托管站超时换镜像有用吗](315-registryblame.md) ← [全书目录](README.md) → [317 列出更新之前先证明旧版能装回去](317-updateorigin.md)
