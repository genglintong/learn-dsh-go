# 329 作用域包名里有两个符号怎么拆

管理员同意让 `@shop/fruit@1.2.0` 在当前宿主运行。你用 `strings.Split` 按 `@` 拆开，拿到开头的空串、`shop/fruit` 和版本。另一个没带作用域的包却只有两段。怎样让同一个函数处理两者？

在 `go` 目录运行

```sh
go run ./cmd/learn 329
go test -v ./_work -run '^Test329'
```

在 `_work/329_exactpair.go` 补全 `VersionPair`。先读[用例](../go/learn/329_exactpair_test.go)，再对照[参考实现](../go/learn/329_exactpair.go)。

## 从右往左找一次

1. 按最后一个 `@` 划界，左边完整保留 `@shop/fruit`，右边是 `1.2.0`。找不到分隔符或左侧为空立即拒绝。
2. 确认版本的主体包含三段数字，并且能被语义化版本库解析。试试 `1.2`，Go 的工具库能理解一些缩写，但授权记录必须指明具体版本。
3. 再单独检查宿主版本。即使插件版本很精确，若宿主写成 `^2`，将来的版本也可能得到本次许可。

## 进阶实作　判断一条例外是否足够精确

```sh
go run ./cmd/learn -deep 329
go test -overlay=./_deep329/overlay.json -v ./internal/plugin -run '^TestDeep329'
```

在 `_deep329/compatibility.go` 重建 [`ValidExemption`](../go/internal/plugin/compatibility.go)，用[进阶测试](../go/internal/plugin/deep329_test.go)检查。

## 兼容判断和授权记录使用不同尺度

上一章判断可能兼容哪些版本，需要接受范围。现在记录用户究竟接受了哪一对组合，需要保留精确值。进阶题还要核对包名、前后空白、开头的 `v` 和构建元数据。打开[共享样例](../tests/fixtures/compatibility.json)，把每个失败输入定位到一个检查条件。

原版 DSH 的 [`PACKAGE_NAME`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L13-L18) 只接受规定的包名字符，[`isExactPluginVersion`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L24-L27) 先解析再用规范版本与原文比较，构建后缀也要拼回去。[`validatePluginVersionExemption`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L34-L39) 同时检查包和运行时两边。对照 [TS 的 exact](../ts/plugin-compatibility.ts) 和 Go 的 `ValidExemption`。练习允许先只练拆分，不要把那个短函数直接当成向磁盘写入许可的入口。

[328 引擎要求和同伴依赖谁说了算](328-pluginengine.md) ← [全书目录](README.md) → [330 一条记录坏了还能读取其他项吗](330-policyhealth.md)
