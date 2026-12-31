# 165 标题写在说明里，为什么不能塞进代码

## 为什么说明必须单独传

把上一章的名字改成空串。它仍能解码成字符串，界面却无法用它说明谁正在执行。再设想把说明塞进脚本开头，宿主为了列出任务标题先执行一次程序，会不会连带询价两次？把说明放在参数里，宿主就能先检查，再决定何时允许运行。

在 `go` 目录运行

```sh
go run ./cmd/learn 165
go test -v ./_work -run '^Test165'
```

在 `_work/165_flowmeta.go` 补全 `PlanTitle`。先读[用例](../go/learn/165_flowmeta_test.go)，再对照[参考实现](../go/learn/165_flowmeta.go)。

## 用两个阶段找错

先写一份两行阶段表。第一行是 `quote`，第二行是 `sum`。阶段表用于说明预期步骤，真正运行时脚本会调用 `phase("quote")` 标注当前进度。仅有这两行说明不会替你执行两次询价。

1. 小练习用负一表示工作流本身缺少名字或描述，零表示检查通过，正数表示第几个标题为空。令第二行为空，预期得到 2。没有阶段表也可以运行。
2. 到真实实现改用字段路径。第二行的下标是 1，诊断要指向 `meta.phases[1].title`。给它再加一个不认识的字段 `kind`，两个问题都要保留。不要依赖 Go 遍历 map 的先后次序。
3. 恢复合法标题，把脚本分别写成 `export const meta = {}` 和 `return "export const meta"`。前者是多余的模块声明，后者只是要返回几个字。用包含判断会误伤第二个脚本，测试里专门留下了这个反例。

## 原版 DSH 把编号放在检查之后

先看 [`validateMetaShape`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/meta.ts#L13-L25) 和 [`entry.title`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/meta.ts#L34-L47) 如何定位不合法的键与空文本。然后回到启动入口 [`validateMeta`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/index.ts#L136-L144)，观察生成执行编号之前还经过了哪些步骤。[`assertBodyParses`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/index.ts#L57-L67) 做一次语法解析，不执行脚本。若报 `META_INVALID` 或 `SCRIPT_PARSE`，都不应看到 `run-start`。

## 进阶实作　审核说明与阶段名称

```sh
go run ./cmd/learn -deep 165
go test -overlay=./_deep165/overlay.json -v ./internal/workflow -run '^TestDeep165'
```

在 `_deep165/config.go` 重建 [`metadata`](../go/internal/workflow/config.go)，用[进阶测试](../go/internal/workflow/deep165_test.go)检查。

对照 [Go 的 Prepare](../go/internal/workflow/engine.go) 和 [TS 的 decode](../ts/workflow-config.ts)。Go 用语法树再加独立的 QuickJS 执行环境，TS 在宿主只编译语法，执行交给独立工作线程。原版会构造一份规范化的说明副本，课程引擎只保留实际用到的名字和业务参数。

[164 模型开出一张工作单，谁来核对输入](164-flowinput.md) ← [全书目录](README.md) → [166 脚本算到一半失败，父会话收到什么](166-flowreturn.md)
