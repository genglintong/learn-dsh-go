# 313 私有软件源出错能自动换镜像吗

把软件源规范好以后，很容易写出一条热心的规则，访问失败就依次问所有镜像。假如本机默认入口指向一个内部仓库，第二次请求却把内部包名带到了外部服务，哪怕只问有没有这个包，也已经越过用户选择的范围。

本章到生成计划为止。用几个短名字代表规范后的来源，所有练习都不会联网。

在 `go` 目录运行

```sh
go run ./cmd/learn 313
go test -v ./_work -run '^Test313'
```

在 `_work/313_registryplan.go` 补全 `RegistryFallback`。先读[用例](../go/learn/313_registryplan_test.go)，再对照[参考实现](../go/learn/313_registryplan.go)。

## 从首选项往后排

现有顺序是 `main、mirror、backup、mirror`。先把用户点选的 `mirror` 放到结果中。它出现在已知列表里，所以可以从头遍历，每遇到一个未加入的来源就追加。最后得到 `mirror → main → backup`。

再把首选改成 `private`。它在已知列表外，立即返回只含 `private` 的计划。这里不能先把全部列表放到结果里再判断。最早的返回路径也要满足不向其他来源试探的要求。

## 进阶实作　把本机来源和显式选择分开

```sh
go run ./cmd/learn -deep 313
go test -overlay=./_deep313/overlay.json -v ./internal/plugin -run '^TestDeep313'
```

在 `_deep313/source.go` 重建 [`Plan`](../go/internal/plugin/source.go)，用[进阶测试](../go/internal/plugin/deep313_test.go)检查。

## Go 怎么表达三种选择

| 调用 | 含义 | 本机默认源为私有时的例子 |
| --- | --- | --- |
| `r.Plan()` | 沿用配置的首选 | 配置为主站时从主站开始 |
| `r.Plan(nil)` | 明确让包管理器自行选择 | 只有本机入口 |
| `r.Plan(&mirror)` | 使用指定入口 | 已知镜像可以按顺序回退 |

`request ...*string` 利用切片长度区分前两种调用。不要一开始就把空指针转换成配置里的地址，否则这两行会合并。进阶测试把本机来源、主站和镜像安排成三个不同值，正好能揭穿这个错误。

## 原版 DSH 先建立可比较的列表

[`registryPlan`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L54-L59) 通过本机解析结果和显式候补判断是否可参与复用。[`keys`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L60-L68) 按规范值去重，[`normalizedFirst`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L69-L75) 把未知来源及没有确认公开的本机来源单独返回。对照[课程 TS](../ts/plugin-spec.ts)的 `undefined` 与 `null`，再看[共享用例](../tests/fixtures/plugin.json)里的 `routes`。如果计划中有下一项，也得等前一个请求产生了适合重试的故障才能使用。

[312 镜像路径末尾的斜杠为什么重要](312-registryurl.md) ← [全书目录](README.md) → [314 安装日志里有三条报错先信哪一条](314-installfault.md)
