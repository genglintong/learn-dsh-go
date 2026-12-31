# 309 包名里哪一个符号才分隔版本

店员在摘要中发现一个包没有安装，于是给出了 `@shop/stock@^2`。如果直接按第一个 `@` 切开，会得到空包名。再看 `link:/demo/stock` 和压缩包地址，连“包名加版本”这个前提都不一定成立。

这章先解决名称解析。只读取文字，不启动包管理器。即使解析成功，后面还要检查来源、授权和实际安装结果。

在 `go` 目录运行

```sh
go run ./cmd/learn 309
go test -v ./_work -run '^Test309'
```

在 `_work/309_pluginaddress.go` 补全 `PackageRequest`。先读[用例](../go/learn/309_pluginaddress_test.go)，再对照[参考实现](../go/learn/309_pluginaddress.go)。

## 把“没写”和“写错”分开

从已经确定属于注册表的声明开始。`@shop` 表示一组包共用的作用域，`stock` 才是这一组里的名字。跳过第一个字节，在余下的字符串中找分隔符。

| 原文 | 名称 | 范围 | 判断 |
| --- | --- | --- | --- |
| `@shop/stock` | `@shop/stock` | 省略 | 可以按默认规则继续 |
| `@shop/stock@^2` | `@shop/stock` | `^2` | 选择兼容范围 |
| `@shop/stock@` | `@shop/stock` | 空 | 拒绝 |

找到的索引相对 `value[1:]`，所以左边要切到 `i+1`，右边要从 `i+2` 开始。空字符串要在切片前退出。基础题只做切分，检验完整名字留给进阶入口。

## 进阶实作　为安装入口建立互斥的输入类别

```sh
go run ./cmd/learn -deep 309
go test -overlay=./_deep309/overlay.json -v ./internal/plugin -run '^TestDeep309'
```

在 `_deep309/spec.go` 重建 [`ParseInstallSpec`](../go/internal/plugin/spec.go)，用[进阶测试](../go/internal/plugin/deep309_test.go)检查。

先识别绝对路径，按扩展名区分目录和压缩包。再识别远端仓库或归档，保留其主机供后面判断失败责任。最后才走刚写过的注册表分支，检查允许的字符与长度。`file:./here` 在不同工作目录下含义不同，入口会拒绝它。

## 原版 DSH 的分支次序

[`ParsedInstallSpec`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L16-L20) 用四种结构描述结果。[`parseInstallSpec`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L70-L83) 在处理普通名称前先处理路径、压缩包和 Git，[`PACKAGE_NAME`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L85-L92) 和后面的空范围检查一起挡住无效名称。对照[课程 TS](../ts/plugin-spec.ts)和[共享输入](../tests/fixtures/plugin.json)的 `specs` 与 `invalid`。Go 用 `Kind` 标明当前有效的字段，读取 `Name` 前先确认类别。课程还主动拒绝带网络登录信息的 HTTP 输入，错误里也不附原始地址。

[308 提到十一包时模型究竟能看到多少](308-pluginrecall.md) ← [全书目录](README.md) → [310 换了提交还能算同一个插件来源吗](310-pluginorigin.md)
