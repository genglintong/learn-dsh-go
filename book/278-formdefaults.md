# 278 默认值也可能把内容带出去

从接口中删除当前值，浏览器还能拿到它吗？有可能。假设包装选项是只写项，托盘又提供了一个预填的示例。浏览器即使不读 `value`，仍然能从“如何画控件”的规则中找到那份预填内容。

本章只用纸盒和包装颜色做假数据。不要把自己的凭据放进例子。

在 `go` 目录运行

```sh
go run ./cmd/learn 278
go test -v ./_work -run '^Test278'
```

在 `_work/278_formdefaults.go` 补全 `PublicDefaults`。先读[用例](../go/learn/278_formdefaults_test.go)，再对照[参考实现](../go/learn/278_formdefaults.go)。

## 先把两份规则分开

内部模式供插件校验。公开模式供页面画控件。尝试直接清空内部模式的 `required` 和 `default`，再回头想一想，插件下一次启动用什么判断必填？练习先复制一份结构，递归时也要分配新的子切片。Go 的结构体赋值会复制切片头，两份切片仍可能指向同一组元素。

按下列顺序检查 [夹具](../tests/fixtures/settings.json) 里的 `wrap` 和 `tray`。

1. `wrap` 自己有只写标记，公开规则保留字段位置，移除默认值和必填标记。页面可以允许留空，保存时由服务决定是否延用已有值。
2. `tray` 本身可以公开。它的默认数组里有一个对象，里面也有 `wrap`。只删子字段规则仍会漏掉父容器中的示例。沿元素规则再过滤一次，剩下盒子的名字。
3. 回去看原始模式。运行时仍要知道原先的默认值。两边若一起被清空，说明复制不够深。

## 进阶实作　清理表单里的默认值

```sh
go run ./cmd/learn -deep 278
go test -overlay=./_deep278/overlay.json -v ./internal/settings -run '^TestDeep278'
```

在 `_deep278/schema.go` 重建 [`scrubDefaults`](../go/internal/settings/schema.go)，用[进阶测试](../go/internal/settings/deep278_test.go)检查。

## 与原版 DSH 对照

[`plainSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/schema.ts#L19-L31) 先复制模式，把运行时才需要的在线标记移除。注意 [`redactSecrets`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/schema.ts#L22-L27) 的参数，处理的是当前节点自己的默认数据。最后沿 [`toJSON`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L324-L331) 检查响应，规则和三份值都会经过这条接口。

[TypeScript 的 scrub](../ts/settings-schema.ts) 与 Go 版都遍历对象属性、容器元素和组合分支。进阶测试一项检查数组中的对象，一项检查单独字段。只看 `value` 没有包装字段就结束，前一个缺陷会一直躲在模式里。

[277 页面上的值究竟从哪里来](277-formlayers.md) ← [全书目录](README.md) → [279 只写输入框怎样表示已填写](279-secretslots.md)
