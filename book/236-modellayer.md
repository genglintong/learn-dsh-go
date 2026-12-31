# 236 模型改成纯文本时要清掉什么

内建记录告诉我们某个模型能读图。服务端刚发布的新目录只列了文本输入，还说最多可以输出 4096 个 token。本地这条路线的生成上限是 2048。直接把远端字段复制过来，会留下一个不能读图却还带着图片预算的对象，输出上限也放宽了一倍。

在 `go` 目录运行

```sh
go run ./cmd/learn 236
go test -v ./_work -run '^Test236'
```

在 `_work/236_modellayer.go` 补全 `ApplyListing`。先读[用例](../go/learn/236_modellayer_test.go)，再对照[参考实现](../go/learn/236_modellayer.go)。

## 分开处理两个方向

输入能力决定需不需要为图片缩放和上传做准备。输出上限决定最多可以生成多少内容。先给 `oldPixels` 填入 512，保持其他条件不动，切换 `vision`。两次的生成上限相同，图像预算应从 512 变成 0。这里的数字用来展示字段清理，真实像素面积另由图片策略计算。

再把远端上限换成 300。此时本地仍允许 2048，最终却只能采用 300。若没有远端上限，基础题用零代表缺省，回退到路线值。第 233 章实际解析时会拒绝显式声明的零，所以这两个含义不会混进同一个内部值。

## 进阶实作　在已有配置上合并目录能力

```sh
go run ./cmd/learn -deep 236
go test -overlay=./_deep236/overlay.json -v ./internal/discovery -run '^TestDeep236'
```

在 `_deep236/resolve.go` 重建 [`listed`](../go/internal/discovery/resolve.go)，用[进阶测试](../go/internal/discovery/deep236_test.go)检查。

从内建 Flash 条目开始，先改输入类型，再让 `system_prompt_update` 显式要求只在开头声明。同一个字段有三种操作，省略时沿用，明确支持时替换，明确降级时清掉。用 `TestDeep236Layer` 检查模型名与窗口仍保留。最后重新加回图片输入，确认默认的目标字节数跟着恢复。对照 [TypeScript 的合并函数](../ts/discovery.ts)，找到删除旧字段的分支。

## 原版 DSH 的配置层次

[`layered`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L49-L58) 负责处理字段之间的约束，[`listed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/listed-catalog.ts#L59-L75) 负责把服务端能力叠到内建记录上。[`modelInfo`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/model-info.ts#L64-L84) 用这份记录补齐本次调用需要的事实。这里得到的输出上限是默认请求参数的一部分，上下文窗口还要给系统指令、用户输入和工具结果留空间，两者不能当成一个数。下一章再允许宿主按模型覆盖配置。

[235 模型标签只能放十二个什么](235-modellabel.md) ← [全书目录](README.md) → [237 一条覆盖里有两个字段冲突怎么办](237-modeloverride.md)
