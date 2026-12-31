# 279 只写输入框怎样表示已填写

只写框有两个状态，“已经填过，可以留空”和“还没填”。如果直接把内容清成空字符串，页面没法区分这两个状态，还可能在下一次保存时把旧内容真的清掉。

在 `go` 目录运行

```sh
go run ./cmd/learn 279
go test -v ./_work -run '^Test279'
```

在 `_work/279_secretslots.go` 补全 `SecretSlots`。先读[用例](../go/learn/279_secretslots_test.go)，再对照[参考实现](../go/learn/279_secretslots.go)。

## 给字段留一个位置

用纸盒的包装选项模拟只写内容。接口只带一组记录，每条包含路径 `path` 和存在标志 `set`。这里的布尔值回答“字段有没有值”，不判断这个值是否是非空文本。原版用 `undefined` 表示缺席，明确给出的 `null` 也算存在。Go 查 map 时要用第二个返回值。

沿 [测试数据](../tests/fixtures/settings.json) 的 `redactions` 先走一遍。

- 对象属性就算缺席，也要给已声明的只写控件留一个未填位置。动态字典只枚举真实键。数组用十进制下标，整个元素若都被清除，序列化时留下 `null` 占位，不能让后面的项目向前挪。
- 联合类型允许数据满足多个候选规则。分支甲刚移除了某个字段，分支乙再看它就会得到缺席。同一位置的最终状态必须是两次观察做逻辑或。
- 练习用斜杠显示简单路径。进阶代码用字符串数组表达路径，生成索引时再序列化，避免一个键里的斜杠被误解成两层。

## 进阶实作　沿所有分支定位只写项

```sh
go run ./cmd/learn -deep 279
go test -overlay=./_deep279/overlay.json -v ./internal/settings -run '^TestDeep279'
```

在 `_deep279/schema.go` 重建 [`walk`](../go/internal/settings/schema.go)，用[进阶测试](../go/internal/settings/deep279_test.go)检查。

## 原版 DSH 在哪里停止递归

先看 [`secrets`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/redact.ts#L51-L56)，命中只写节点就立即返回。再看 [`walk`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/redact.ts#L74-L85)，每下降一层就追加一个分量。最后 [`positions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/redact.ts#L106-L116) 按路径合并重复结果，并保留首次出现的位置。把逻辑或换成直接覆盖，第二个联合分支会把先前的已填状态抹掉。

[TypeScript 的 redaction](../ts/settings-schema.ts) 走对象枚举顺序。Go 为普通 map 选择按键排序，数组仍按下标走。跨语言测试核对的是每条具体路径及布尔值，不要求不同对象实现拥有相同的枚举顺序。

[278 默认值也可能把内容带出去](278-formdefaults.md) ← [全书目录](README.md) → [280 为什么替换会让主题色变回蓝色](280-formmerge.md)
