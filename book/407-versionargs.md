# 407 为什么风险开关不能写两次

现在已经把 `shop` 和后面的词分开了。用户输入 `allow-version @shop/quote@1.0.0 --dsh-version=2.0.0 --accept-risk --accept-risk`。如果把所有选项直接塞进 map，第二次同意只会覆盖第一次。还有办法知道输入重复过吗？

这一章只构造一个请求，不写规则文件。`2.0.0` 是练习用的运行时版本，实际运行时会按本机程序报告的版本核对。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 407
go test -v ./_work -run '^Test407'
```

打开 `_work/407_versionargs.go`，补全 `ReadVersionArgs`。先读[测试输入和预期](../go/learn/407_versionargs_test.go)，再核对[参考实现](../go/learn/407_versionargs.go)。

## 有三个位置要填

设 `v` 的三个字段依次是包版本、DSH 版本和风险确认。`@shop/quote@1.0.0` 的第一个 `@` 属于作用域名，本步把它当成一个完整词保存。

| 刚消费的词 | Package | Runtime | Risk |
| --- | --- | --- | --- |
| 起点 | 空 | 空 | false |
| `--accept-risk` | 空 | 空 | true |
| `--dsh-version` 与 `2.0.0` | 空 | 2.0.0 | true |
| `@shop/quote@1.0.0` | @shop/quote@1.0.0 | 2.0.0 | true |

1. 只给授权和撤销两种动作建立这张表。运行时还认识只读列表。未识别的动作继续走 pnpm。
2. 每个位置只有一次赋值机会。分开写的版本值多消耗一个词，连写的等号形式只消耗当前词。一次循环只准命中一个分支。
3. 循环结束后确认包与运行时版本都在。风险字段的默认值是 false。缺少同意时，保留这个事实，下一层才能给出正确的拒绝原因。

这里有两个独立问题。能否读出一个请求，由参数解析器判断。这个请求能否写入规则文件，由第 409 章的策略决定。

## 用反例检查实现

把 `!v.Risk` 去掉，同一个开关会被接收两次。再给 `revoke-version` 加 `--accept-risk`，如果也成功了，说明你把命令种类和可用选项分开得太早。恢复分支条件后，再验证交换包名和版本选项的顺序仍能得到同一个结构体。

## 原版 DSH 怎样处理这一步

- [`versionCommand`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/plugin.ts#L18-L25)　把命令由授权改成 why，观察哪一层认出它不属于内部命令并结束解析。
- [`argumentsIterator`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/plugin.ts#L24-L33)　分别追踪风险开关与运行时版本的赋值条件，重复项不会以最后一次输入覆盖前一次。
- [`packageVersion`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/plugin.ts#L33-L42)　拆开作用域包名与运行时版本的来源，缺少哪一项会阻止请求送往规则写入层。

原版把参数遍历和实际处理放在同一个异步函数里。课程把遍历单独抽出来。Go 的零值请求配合空错误表示转交，TypeScript 用 `undefined` 表示转交。两端都把内部命令的语法错误留在 DSH 内部，避免误启动另一个可执行程序。

## 进阶实作　为什么风险开关不能写两次

```sh
go run ./cmd/learn -deep 407
go test -overlay=./_deep407/overlay.json -v ./internal/launcher -run '^TestDeep407'
```

编辑 `_deep407/plugin.go` 中的 `parseVersion`。检查[进阶断言](../go/internal/launcher/deep407_test.go)，再对照 [Go 运行时](../go/internal/launcher/plugin.go)和 [TypeScript 的 `parseVersion`](../ts/launcher-plugin.ts)。

测试里再加入 `version-exemptions unexpected` 和 `why --dsh-version=2.0.0`。把断点放在 `parseVersion` 返回处，前者应带错误，后者是合法转交。最后把相同的运行时版本写两遍，分别用等号和分开的值，确认检查发生在覆盖旧值之前。

[406 谁拿走了插件名后面的帮助开关](406-plugintail.md) ← [全书目录](README.md) → [408 补丁坏了怎样还能管理插件](408-manageinit.md)
