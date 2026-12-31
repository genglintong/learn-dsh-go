# 311 重装时怎样找回原来的本地依赖

安装时给了完整地址，保存到依赖清单时却只剩 `link:../fruit`。下一次店员从另一家店的工作目录启动宿主，直接在当前目录找 `../fruit`，很可能会连到别的包。

先回忆[第 309 章](309-pluginaddress.md)拒绝相对输入的理由。现在多了一项可以证明相对位置的资料，清单所属的配置目录。因此可以把清单里的相对值还原，再交给安装入口。

在 `go` 目录运行

```sh
go run ./cmd/learn 311
go test -v ./_work -run '^Test311'
```

在 `_work/311_plugindep.go` 补全 `SavedDependency`。先读[用例](../go/learn/311_plugindep_test.go)，再对照[参考实现](../go/learn/311_plugindep.go)。

## 画一棵只含三个目录的树

```text
demo/
  profile/
  fruit/
```

1. 把 `demo/profile` 传给 `dir`。去掉 `link:` 后再调用 `filepath.Join`，解析得到与 `profile` 平级的 `fruit`。路径已经是绝对形式就不再拼接。
2. 把清单里的键从 `box` 改为 `shop`，包本身仍叫 `box`。这次需要把 `shop@` 放回链接前，否则所有用旧名字查找的配置都会失去目标。
3. 换成 `^1`。它属于版本范围，结果应为 `box@^1`，不能带上本地目录。运行测试时查看 `t.TempDir` 怎样为每一份样例创建独立根目录。

## 进阶实作　还原配置目录和安装名的关系

```sh
go run ./cmd/learn -deep 311
go test -overlay=./_deep311/overlay.json -v ./internal/plugin -run '^TestDeep311'
```

在 `_deep311/spec.go` 重建 [`DependencySpec`](../go/internal/plugin/spec.go)，用[进阶测试](../go/internal/plugin/deep311_test.go)检查。

进阶实现还要区分 `npm:price@2` 和指向远端仓库的位置。前者保留安装名，后者通常保留来源地址。两者都有冒号，所以“只要有冒号就是网址”会把别名还原错。重试时也不应把含身份信息的 HTTP 地址显示给模型。

## 原版 DSH 做了哪三次判断

[`NON_REGISTRY_VALUE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L131-L133) 列出了要排除的前缀。[`dependencySpec`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L147-L154) 先处理本地声明，相对于配置目录求值，再处理网络来源。[`packageName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-spec.ts#L155-L159) 把真实名称和保存的名称作比较。对照[课程 TS](../ts/plugin-spec.ts)，它用 `resolve` 处理绝对位置，Go 用 `filepath` 的平台规则。给两边同一个绝对配置根，再看[夹具](../tests/fixtures/plugin.json)里 `dependencies` 的四列如何对应输入与期望。

[310 换了提交还能算同一个插件来源吗](310-pluginorigin.md) ← [全书目录](README.md) → [312 镜像路径末尾的斜杠为什么重要](312-registryurl.md)
