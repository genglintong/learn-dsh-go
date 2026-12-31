# 397 相对插件路径到底从哪里开始算

店铺的促销文件在 `/shop/rules/sale.yml`，里面引用 `./price #1.js`。人在 `/cart` 执行命令。如果程序用当前工作目录查找插件，会得到完全不同的文件。再加一个问题，手拼 `file://` 会把井号后面的字符理解成什么？

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 397
go test -v ./_work -run '^Test397'
```

打开 `_work/397_pluginurl.go`，补全 `PluginURL`。先读[测试输入和预期](../go/learn/397_pluginurl_test.go)，再核对[参考实现](../go/learn/397_pluginurl.go)。

## 一个 name 字段有两种角色

先看两条很像的输入。第一条登记一个插件，第二条检查目标插件身份。只有第一条需要把文件名变成可定位的 URL。

```yaml
- insert:
    - {id: price, name: "./price #1.js"}
- id: price
  name: "./price #1.js"
  disabled: true
```

1. 根据是否处于 `insert` 决定能否改写。更新补丁的名称保持原文。这里第二条断言会与第一条转换后的 URL 不同，因此跳过更新。
2. 保留 `shop/price` 这样的包名。相对文件以 `./` 或 `../` 开头，用补丁文件所在目录拼接。绝对文件名不需要再拼一次。
3. 让 `url.URL` 负责转义。结果中的空格是 `%20`，井号是 `%23`。在这个 POSIX 路径例子里，完整结果是 `file:///shop/rules/price%20%231.js`。

## 用反例检查实现

把输入换成一个普通插件的设置对象，里面也有 `name: ./note`。如果你递归改写所有名叫 name 的字段，业务设置也会被当成模块。进阶测试要求只进入 `group: true` 的子条目，其他数据不动。

## 原版 DSH 怎样处理这一步

- [`anchorInsertedPluginNames`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L566-L578)　找到只从 insert 进入的遍历，确认普通更新里的 name 仍是字面断言，不能被改成另一个标识。
- [`dirname`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L567-L575)　将同名的相对文件写在两份不同目录的补丁里，从 dirname 的结果推导每个插件实际指向的位置。
- [`pathToFileURL`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L568-L578)　检查绝对路径与相对路径共用的转换出口。把文件名换成带井号的版本，区分文件名中的字符与 URL 片段。

原版遍历每条补丁的插入列表，递归进入成组的配置。Go 的 `fileLayer` 在文件仍有来源路径时调用 `anchor`，TS 使用 `pathToFileURL`。小练习固定用斜线，进阶版才使用主机文件路径。得到文件 URL 只说明位置已被确定，课程导出不会执行这个模块。

## 进阶实作　相对插件路径到底从哪里开始算

```sh
go run ./cmd/learn -deep 397
go test -overlay=./_deep397/overlay.json -v ./internal/launcher -run '^TestDeep397'
```

编辑 `_deep397/layers.go` 中的 `anchor`。用[进阶断言](../go/internal/launcher/deep397_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/layers.go)和 [TypeScript 的 `anchor`](../ts/launcher-layers.ts)分别追踪同一个输入。

把第一行移到另一个目录，再次使用完全相同的 `./price #1.js`。两个绝对 URL 应不同。然后去掉第二条补丁中的 `name`，它就能只靠 ID 更新。第 404 章会把相同判断写进补丁校验规则。

[396 跟踪一件商品在四层配置中的价格](396-layerstack.md) ← [全书目录](README.md) → [398 给真正改过价格的层留下证据](398-changeset.md)
