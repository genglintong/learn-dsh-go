# 328 引擎要求和同伴依赖谁说了算

一个库存包在清单里同时写了两件事，支持引擎 `^0.2.0`，又把同伴依赖 `@deepseek-ai/dsh` 写成了 `^4`。同伴依赖指插件希望运行环境帮它提供的库。两项都要满足吗？如果把它们一律合并，这个包会被错误拒绝。

在 `go` 目录运行

```sh
go run ./cmd/learn 328
go test -v ./_work -run '^Test328'
```

在 `_work/328_pluginengine.go` 补全 `RuntimeRules`。先读[用例](../go/learn/328_pluginengine_test.go)，再对照[参考实现](../go/learn/328_pluginengine.go)。

## 只选这一轮真正生效的规则

第一步用 `*string` 表示引擎字段。没有声明时才是空指针。明确写了空白文本也要交给范围验证，不能自动改走备用规则。

第二步给出显式引擎，练习应只返回 `engines.dsh`。删掉该字段，才检查同伴依赖中的 DSH 本体和以 `@deepseek-ai/dsh-` 开头的名称。其他普通依赖不参与这次运行时比较。

第三步把两种要求都去掉。返回空集合，交给上一章的比较器时已经没有条件需要检查。

## 进阶实作　按优先级返回未满足的要求

```sh
go run ./cmd/learn -deep 328
go test -overlay=./_deep328/overlay.json -v ./internal/plugin -run '^TestDeep328'
```

在 `_deep328/compatibility.go` 重建 [`EvaluateCompatibility`](../go/internal/plugin/compatibility.go)，用[进阶测试](../go/internal/plugin/deep328_test.go)检查。

## 例外只改变处置方式

进阶用例里，第一个清单能满足显式引擎，返回空问题。删除引擎字段，`^4` 不能满足，得到问题对象。加入 `stock@2.1.0` 对当前宿主的一条例外，原来的未满足要求仍要保留，同时标记 `Exempted`。这样管理员能查到为什么这次允许加载。

原版 DSH 的 [`unmetRequirements`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L55-L61) 在显式分支直接返回。[`peerDependencies`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L62-L72) 还把 `workspace:*`、`workspace:^`、`workspace:~` 三种同仓缩写换成当前版本再比较。[`evaluatePluginCompatibility`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts#L87-L101) 只在失败后才读取包名、版本和例外。对照 [TS 的 unmet 与 evaluatePluginCompatibility](../ts/plugin-compatibility.ts)，留意格式无效与范围不满足返回的结果不同。

[327 预发布版本落在允许区间里吗](327-releasewindow.md) ← [全书目录](README.md) → [329 作用域包名里有两个符号怎么拆](329-exactpair.md)
