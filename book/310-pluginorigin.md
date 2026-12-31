# 310 换了提交还能算同一个插件来源吗

上章把输入分成了仓库、目录、压缩包和注册表。现在假设库存插件来自一个 Git 仓库。旧版和新版的提交一定不同，按完整地址比较会把每次升级都当成换了来源。反过来，只认仓库名，又会把同一仓库里的库存和收银两个插件混在一起。

在 `go` 目录运行

```sh
go run ./cmd/learn 310
go test -v ./_work -run '^Test310'
```

在 `_work/310_pluginorigin.go` 补全 `PinnedSource`。先读[用例](../go/learn/310_pluginorigin_test.go)，再对照[参考实现](../go/learn/310_pluginorigin.go)。

## 同时保留两份信息

把声明拆成三个部分。仓库是 `market/stock.git`，插件在 `fruit` 子目录，提交由四十个十六进制字符表示。先用测试里的 `strings.Repeat` 构造两个完整编号。

1. 验证长度，再用 `hex.DecodeString` 验证字符。把完整编号截到八位，应当得到空结果。换成四十个 `z` 也一样。
2. 比较来源时去掉惯用的 `.git` 后缀，保留子目录，得到 `market/stock#fruit`。只换提交，两次结果相同。
3. 把子目录换成 `tools`，来源随即变化。安装或回滚时仍然要保留带提交的原始声明，比较用的短字符串没有足够信息还原旧版本。

## 进阶实作　为固定的 Git 来源建立可比较的键

```sh
go run ./cmd/learn -deep 310
go test -overlay=./_deep310/overlay.json -v ./internal/plugin -run '^TestDeep310'
```

在 `_deep310/spec.go` 重建 [`PinnedGitOrigin`](../go/internal/plugin/spec.go)，用[进阶测试](../go/internal/plugin/deep310_test.go)检查。

进阶练习直接接收声明。先解析成 Git 记录，再按 `&` 拆开片段参数。路径可以在提交前，也可以在提交后。各存一个“已经见过”的标记，拒绝双提交、双目录和只有目录的输入。别把两个空结果相等解释成同源，它们都代表证据不足。

## 原版 DSH 如何兼容多种写法

[`FULL_COMMIT`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L94-L96) 限定提交格式。[`pinnedGitOrigin`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L108-L121) 分离路径和其他参数，要求其他参数恰好是一个完整提交。[`location`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L122-L128) 展开托管站简写并规范主机，两种协议就可以得到相同的比较键。

打开[共享样例](../tests/fixtures/plugin.json)的 `origins`，把前两条写法分别送进 Go 和 [TS](../ts/plugin-spec.ts)，检查子目录 `pkg/apple` 没有丢。这里的“固定”只说明声明精确到某个提交。包是否可信、是否允许替换，仍须后续判断。

[309 包名里哪一个符号才分隔版本](309-pluginaddress.md) ← [全书目录](README.md) → [311 重装时怎样找回原来的本地依赖](311-plugindep.md)
