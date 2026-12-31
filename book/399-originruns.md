# 399 把来源写进 YAML 又不打乱插件顺序

把产品组和管理插件放在同一个店铺补丁里。两项最初都来自店铺，但只有产品组被全局覆盖。输出只写一行“来自店铺”会丢失什么信息？如果把所有店铺行先聚在一起，插件次序还可靠吗？

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 399
go test -v ./_work -run '^Test399'
```

打开 `_work/399_originruns.go`，补全 `SourceRuns`。先读[测试输入和预期](../go/learn/399_originruns_test.go)，再核对[参考实现](../go/learn/399_originruns.go)。

## 用一趟遍历压缩连续段

来源标签由首次插入者和有序改写者组成。练习里用 `A` 表示店铺，用 `B` 表示店铺加全局。考虑四行输入 `A A B A`。

1. 准备一个 `[]SourceRun`。遇到第一行，建立 `{A 1}`。后续只与结果中的最后一段比较，先检查下标非负。
2. 第二个 A 增加当前计数。B 建立新段。最后一个 A 和第一段同名，但它的前一段是 B，所以再开新段。
3. 最终得到 `[{A 2} {B 1} {A 1}]`。将各段展开，应能逐行还原输入。这个检查也能发现丢了尾段的实现。

真实输出会像这样分开两段。这里省略价格组的其他字段，只看标题。

```yaml
# == shop, patched by home
- id: shop
  name: cordis:group
# == shop
- id: admin
  name: '@deepseek-ai/dsh-sdk-jsonrpc-server'
```

## 用反例检查实现

如果用 `map[string]int` 汇总，只能得到 A 共三行、B 一行，已经无法判断最后一个 A 在哪里。修复后再做一次回读，注释会被 YAML 解析器丢弃，行顺序必须保持不变。表达式 `!!js` 应以符号原样保留，不能在打印时执行。

## 原版 DSH 怎样处理这一步

- [`flush`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L720-L731)　从空段开始看 flush 的两个提前返回条件，推导为什么空配置不产生没有内容的来源标题。
- [`currentLabel`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L732-L744)　比较首次来源和后续改写者两部分。即使最初来自同一个包，补丁履历不同的两行也要另起一段。
- [`group.push`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L739-L748)　尾部不会再遇到下一次标签切换，检查循环结束处的显式刷新，再核对输出顺序与输入一致。

原版维护待刷新的行列表，在换标签和循环结束时写出。Go 的 `renderGroups` 逐段收集，TS 调用 `renderRows` 写出一段 YAML。课程只对打印副本遮蔽常见凭据字段，保留输入。自定义字段、路径和表达式文字仍可能含私人信息，不应把导出直接贴到公开问题里。

## 进阶实作　把来源写进 YAML 又不打乱插件顺序

```sh
go run ./cmd/learn -deep 399
go test -overlay=./_deep399/overlay.json -v ./internal/launcher -run '^TestDeep399'
```

编辑 `_deep399/dump.go` 中的 `renderGroups`。用[进阶断言](../go/internal/launcher/deep399_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/dump.go)和 [TypeScript 的 `renderGroups`](../ts/launcher-dump.ts)分别追踪同一个输入。

让进阶测试最后一行和第一行使用相同来源。检查输出有三个标题，并验证再次解析时的四个名字。再故意少传一条 `Origin`，函数应拒绝输出，避免让一条看似正确的注释解释错行。

[398 给真正改过价格的层留下证据](398-changeset.md) ← [全书目录](README.md) → [400 让同一份声明跟随本次工作目录](400-pathdefault.md)
