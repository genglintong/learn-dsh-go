# 327 预发布版本落在允许区间里吗

库存插件支持从 1.1.0 起，到 1.2.0 为止且不含上界。宿主今天运行的是 1.2.0 的第一个候选版。直接把后缀去掉会把它判成 1.2.0，按字符串比较又可能把 1.10 排在 1.2 前面。

在 `go` 目录运行

```sh
go run ./cmd/learn 327
go test -v ./_work -run '^Test327'
```

在 `_work/327_releasewindow.go` 补全 `InVersionWindow`。先读[用例](../go/learn/327_releasewindow_test.go)，再对照[参考实现](../go/learn/327_releasewindow.go)。

## 把范围画成两道独立的检查

```text
1.1.0-rc.1 < 1.1.0 < 1.2.0-rc.1 < 1.2.0
              [                     )
```

先确认三个版本都能解析。练习使用 Go 的 `x/mod/semver`，输入要带 `v`。再把问题拆成 `current >= low` 和 `current < high`。拿候选版 1.2.0-rc.1 分别算一遍，两个条件都满足。换成 1.1.0-rc.1，第一个条件失败。允许比较预发布版也要遵守上下界。

## 进阶实作　把版本范围拆成可执行的比较式

```sh
go run ./cmd/learn -deep 327
go test -overlay=./_deep327/overlay.json -v ./internal/plugin -run '^TestDeep327'
```

在 `_deep327/range.go` 重建 [`Satisfies`](../go/internal/plugin/range.go)，用[进阶测试](../go/internal/plugin/deep327_test.go)检查。

## 范围表达式比一个窗口多了什么

按 [Go 代码](../go/internal/plugin/range.go)里的 `parsePoint → accepts → matchGroup → Satisfies` 读。先把通配或省略的段解释成边界，检查同组比较条件是否全成立，最后用 `||` 连接备选组。尝试把 `^0.2.0` 写成简单的下一主版本上界，再运行进阶测试。主版本为零时这个近似太宽。

原版 DSH 用 [`runtimeVersionOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L24-L29) 检查版本，由 [`getDshRuntimeVersion`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L44-L49) 读启动包自己的清单。[`satisfies`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L51-L53) 拒绝空白范围并显式包含预发布版。对照 [TS 的 requirement](../ts/plugin-compatibility.ts)，它调用 npm 的 semver。Go 独立比较，[跨语言测试](../tests/sdk-plugin-profile.mjs)再把 72 个版本和 135 个范围组成 9,720 个输入逐一核对。这说明测过的范围结果一致，碰到新的写法仍应先补样例。

[326 写了支持 Linux 就一定能加载吗](326-hostplatform.md) ← [全书目录](README.md) → [328 引擎要求和同伴依赖谁说了算](328-pluginengine.md)
