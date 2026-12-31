# 286 内容看起来相同版本也会变吗

表单里的分数一直是 4。有人替换了一个只写的包装字段，页面上看得见的数字没变，填写提示也一直是“已填”。现在保存旧表单，会不会把这次修改抹掉？

在 `go` 目录运行

```sh
go run ./cmd/learn 286
go test -v ./_work -run '^Test286'
```

在 `_work/286_formversion.go` 补全 `FormVersion`。先读[用例](../go/learn/286_formversion_test.go)，再对照[参考实现](../go/learn/286_formversion.go)。

## 给版本下一个精确的定义

先把插件实例、完整模式和原始配置合起来看。只要其中一项改变，就需要区分前后两个状态。练习用数字标记内容，真实代码不会把私有配置附在版本号后面。

| 观察 | 版本 | 发通知 |
| --- | --- | --- |
| 首次看见 | 0 | 是 |
| 原样再读 | 0 | 否 |
| 只换页面策略 | 0 | 是 |
| 隐藏字段变动 | 1 | 是 |
| 页面消失 | 2 | 是 |
| 再次确认消失 | 2 | 否 |
| 同名插件回来 | 3 | 是 |

特别留意最后三行。页面消失时如果直接删除所有版本记录，新实例会从 0 重开。旧客户端碰巧也拿着 0，就可能把对旧插件的决定交给新插件。练习的 `Seen` 和 `Active` 分别回答“以前看过吗”和“现在还在吗”。

## 进阶实作　给页面变化和失活编号

```sh
go run ./cmd/learn -deep 286
go test -overlay=./_deep286/overlay.json -v ./internal/settings -run '^TestDeep286'
```

在 `_deep286/forms.go` 重建 [`snapshot`](../go/internal/settings/forms.go)，用[进阶测试](../go/internal/settings/deep286_test.go)检查。

## 对照原版 DSH 的两个判断

[`raw`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L311-L315) 的输入里有实例身份、原始模式和配置。[`document-updated`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L315-L318) 附近会另外比较是否自动生成。[`active`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L334-L340) 所在循环只给刚刚消失的页面加一次版本。

在 Go 的 `snapshot` 和 [TypeScript 的 describe](../ts/settings.ts) 里检查这三处。课程把原始数据计算为摘要留作比较，页面只拿到版本整数。Go 对 map 做稳定序列化，单纯换键顺序通常不会推动版本。原版直接序列化对象，枚举顺序可能影响比较。版本由当前服务实例维护，不承担跨进程长期存档的职责。

把隐藏字段改动替换成重复读，确认回调次数减少。接着关掉插件两次，观察第二次是否多出一次通知。

[285 同一个模型为什么不显示两页](285-autopage.md) ← [全书目录](README.md) → [287 旧表单凭什么能覆盖刚写的值](287-staleform.md)
