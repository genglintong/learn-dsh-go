# 411 为什么查询依赖时不该先访问包仓库

执行 `plugin --profile shop why stock` 只是查询库存依赖从哪来。如果每条命令都先做一次 `pnpm view stock`，断网时连本地查询都会变慢。可是在 `add stock` 之前，提前查到不兼容版本又能避免改写现有依赖。

这两种目标要求我们从一份命令行里抽出第二份只用于预查的清单。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 411
go test -v ./_work -run '^Test411'
```

打开 `_work/411_installspecs.go`，补全 `InstallWords`。先读[测试输入和预期](../go/learn/411_installspecs_test.go)，再核对[参考实现](../go/learn/411_installspecs.go)。

## 把原始参数和预查目标分开放

| 转交参数 | 第一个非选项词 | 显式预查列表 |
| --- | --- | --- |
| `--silent add stock --save-dev tea stock` | add | stock、tea、stock |
| `install --offline` | install | 空 |
| `why add stock` | why | 空 |
| `--filter shop add tea` | shop | 空 |

最后一项刻意保留了上游判断的局限。它不知道 `--filter` 后面跟的是一个选项值。预查只识别一小部分命令，后续仍要检查真正落盘的内容。

1. 先用新切片收集不以横线开头的词。不能在原数组上通过 `argv[:0]` 过滤，否则转发时原来的开关位置已经被覆盖。
2. 只看第一个词。允许取目标的动词是 `add`、`install` 和 `i`。把 `why add stock` 看成安装会造成额外网络请求。
3. 返回余下的目标，保留重复与次序。调用者仍拿原始参数执行完整命令。空列表只说明没有明确预查目标。

一个容易忽略的区别是，不带包名的 `install` 仍可能根据清单安装几十个包，预查为空绝不代表磁盘没有变化。

## 用反例检查实现

把判断换成“只要找到 add 就取后面的词”。`why add stock` 将被错误地预查。再把预查列表的第一个元素改成 `other`。如果执行参数也跟着变了，说明你让两份列表共享了可写的底层数组。修复两处后重新跑测试。

## 原版 DSH 怎样处理这一步

- [`INSTALL_COMMANDS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L157-L168)　观察查找第一个非选项参数的逻辑，说明为什么出现在 why 后面的 add 不能变成安装动词。
- [`namedSpecs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L164-L170)　对比带包名与不带包名的安装命令，逐个标记哪些位置只参与转交而不参与版本预查。
- [`registryFlags`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L363-L373)　查看仓库选项为什么仍要传给查询命令，同时验证它不占用待检查包名的位置。

原版通过 `findIndex` 定位动词，再通过 `slice` 和 `filter` 取目标。课程 Go 用状态变量只扫描一遍，TypeScript 保留过滤后判断首词的写法。原版会把指定仓库的开关带到查询里，课程还会校验仓库地址并跳过离线模式的远程查询。

## 进阶实作　为什么查询依赖时不该先访问包仓库

```sh
go run ./cmd/learn -deep 411
go test -overlay=./_deep411/overlay.json -v ./internal/plugin -run '^TestDeep411'
```

编辑 `_deep411/package_cli.go` 中的 `namedSpecs`。检查[进阶断言](../go/internal/plugin/deep411_test.go)，再对照 [Go 运行时](../go/internal/plugin/package_cli.go)和 [TypeScript 的 `namedSpecs`](../ts/plugin-cli.ts)。

在阅读器里先选“带值的前置选项”，再选“具名安装”。对比两次仍会转交的词数与实际预查列表。继续跟 `preflightCLI`，解释为何一个本地压缩包虽然被列为目标，仍不会触发一次在线元数据查询。

[410 换了工作目录还能找到原来的安装包吗](410-localarg.md) ← [全书目录](README.md) → [412 查不到版本时为什么还可能继续安装](412-precheck.md)
