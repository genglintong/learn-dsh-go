# 164 模型开出一张工作单，谁来核对输入

## 同样是 7 乘 6，这回让两个同事报数

[第 152 章](152-ptcroot.md)用一个程序读取两份文件。换一个问题。如果单价要询问报价员，数量要询问仓管，文件里没有答案，程序就要安排两个子会话，还要处理其中一位答错的情况。这是本单元所说的工作流。模型写出一段安排工作的代码，宿主按授权为它启动成员、接收结果，最后把总价交回模型。

先在 `go` 目录跑完整的一单。这个实验使用真实的 SDK 子进程、两个子会话和回环 HTTP 服务，服务按固定规则扮演模型。全程无需外部账号。

```sh
go test -count=1 -v ./cmd/dsh -run '^TestWorkflowOrder$'
```

打开[这笔订单的脚本](../go/cmd/dsh/sdk_workflow_test.go)。先圈出 `price`、`qty` 和 `return price * qty`。应看到第一个成员取单价，第二个取数量，最后交回 42。单价的第一次答复是字符串，后面会专门修它。现在先退回到第一条模型请求。

在 `go` 目录运行

```sh
go run ./cmd/learn 164
go test -v ./_work -run '^Test164'
```

在 `_work/164_flowinput.go` 补全 `WorkflowFields`。先读[用例](../go/learn/164_flowinput_test.go)，再对照[参考实现](../go/learn/164_flowinput.go)。

## 先收一张能读懂的工作单

把复杂脚本换成下面的最小输入。这里的 `args` 是给程序的业务数据，`meta` 给宿主说明本次工作的名字和目的。程序体使用 JavaScript。用 Go 写宿主不要求读者先装一套 TypeScript 开发工具。

```json
{"meta":{"name":"order","description":"计算总价"},"script":"return args.price * args.qty","args":{"price":7,"qty":6}}
```

1. 把 JSON 对象当作 `map[string]any`。先用带第二个返回值的类型断言读取脚本，再进 `meta`。直接断言会在坏输入上让整个进程崩溃。
2. 把 `name` 改成数字 7。类型不成立，连脚本解析器也不需要启动。改成空字符串试一次，这次小练习应该通过。内容是否合理留到下一章判定。
3. 把 `args` 改成数组，或把 `run_in_background` 写成字符串。进阶函数要同时列出错误位置，不能只说工作单有问题。

## 原版 DSH 先把什么交给模型

沿着 [`script`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L337-L344)、[`meta`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L344-L355) 和 [`args`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L367-L382) 顺序读工具定义。再看[工作流补丁](../examples/workflow.patch.yml)。提供子会话的服务、解释脚本的引擎和开放给模型的工具是三份职责。只装工作流需要的子会话服务，也可以不向模型直接开放普通的派生工具。

## 进阶实作　逐层检查工作流输入

```sh
go run ./cmd/learn -deep 164
go test -overlay=./_deep164/overlay.json -v ./internal/workflow -run '^TestDeep164'
```

在 `_deep164/config.go` 重建 [`inputIssues`](../go/internal/workflow/config.go)，用[进阶测试](../go/internal/workflow/deep164_test.go)检查。

对照 [Go 参数处理](../go/internal/workflow/config.go)与 [TS 入口](../ts/workflow-config.ts)的 `decode`。两者在创建执行记录前做检查。可用[三方共用案例](../tests/sdk-workflow.mjs)继续追踪后面每一次失败到底发生在哪一层。

[163 会话恢复时为何不再跑一次程序](163-ptcreplay.md) ← [全书目录](README.md) → [165 标题写在说明里，为什么不能塞进代码](165-flowmeta.md)
