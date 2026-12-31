# 13 发出编辑请求之后，谁有权放行

前面一直在查价格。现在让 Agent 修好算价的程序。练习用的 `price.go` 存在一个内存对象里，模型可以申请 `read`、`write` 和 `edit`。用户同意让它看看代码，还没同意它动手。一份列出三个名字的工具清单，能表达这个区别吗？

## 1　先看拒绝失效时发生了什么

```sh
go run ./cmd/learn 13
go test -v ./_work -run '^Test13([^0-9]|$)'
```

`13_gate_test.go` 里有个每次都返回 `false` 的审批函数。起点 `_work/13_gate.go` 直接放行所有调用。读到第一条失败时，先不看模型的回答，看两个事实，`n` 是否等于 1，`w.Source("price.go")` 里还在不在 `return q + 7`。

为什么要同时断言？如果你的代码根本没询问，直接把所有工具拒绝，文件也不会变化。如果先写再询问，问了一次却已经改了文件。只有观察**审批次数、文件内容和返回结果**，才区分得开这几种实现。

## 2　先弄清两个 nil 各自代表什么

找到 [`SDKToolGate` 的定义和 `Registry.prepare`](../go/harness/tools.go)。第 5 章已经处理名称授权，这里接收通过注册表解析后的调用、参数和取消信号。返回类型是 `(*harness.ToolOutput, error)`。

| 返回值 | 调度器接下来做什么 | 例子 |
| --- | --- | --- |
| `nil, nil` | 继续检查取消状态，然后允许进入工具 | 在练习文件里读取 |
| 非空结果，`nil` | 用这份结果结算，跳过工具体 | 模型收到 `approval_denied` |
| `nil, err` | 沿宿主错误路径返回 | 上下文已取消 |

关键在于第二行。用户拒绝一次修改，模型还可以据此解释为什么没有改。若把它当成一次网络故障，上层可能会自动重试同一个本应被阻止的动作。

## 3　用一次性判定替换永久开关

在 `EditGate` 返回的函数体里逐项实现。首先检查 `ctx.Err()`，已经取消时连审批人都别打扰。然后只给已知的只读工具放行。对于会改内容的工具，先确认路径是非空字符串，再询问。任何未识别的动作都落到末尾。

```go
if err := ctx.Err(); err != nil {
    return nil, err
}
if call.Function.Name == "read" {
    return nil, nil
}
name, _ := args["file_path"].(string)
known := call.Function.Name == "write" || call.Function.Name == "edit"
if known && name != "" && allow != nil && allow(ctx, name) {
    return nil, nil
}
return &harness.ToolOutput{
    Text: "approval_denied", Code: "approval_denied",
}, nil
```

重跑 `go test -v ./_work -run '^Test13([^0-9]|$)'`。这一次，脚本模型先读到加法，申请编辑被拒绝，最后回答 `repair incomplete`。它没有权限修改源码。读操作不触发审批，写操作没有审批人时也不自动放行。

接着看测试末尾的 `once`。同一个 `write`、同一个文件，第一次同意，第二次拒绝。把决定缓存到路径上会让第二次写入自动继承第一次的同意。审批的有效期应属于哪一个动作？

## 4　从原版 DSH 的代码里找出审批在等谁

1. [`tools/pre-execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L261-L279) 先创建执行上下文，处理调用方已取消，再接收插件的判定。这里把多个插件收缩为一个回调。
2. [`serviceAsk`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L522-L555) 在需要询问时查找审批服务。找到 `approval.request` 的参数，观察 `callId`、`toolName` 和 `signal` 怎样把人的选择绑到某次调用。没有服务或无法路由也有明确结果。
3. [`checkGuards`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L281-L303) 在同意后仍检查守卫和调用方取消。对照 [Go `prepare`](../go/harness/tools.go) 与 [TS `dispatchSDK`](../ts/tools.ts)，看看等待期间取消如何阻止随后进入工具。

本章只把路径交给同步回调，而且可读内容仅限合成工作区。真实项目会涉及补丁内容、操作类型、调用者身份、目录和用户界面。继续看仓库的 [Go SDK 审批](../go/cmd/dsh/sdk_approval.go) 与 [TS SDK 审批](../ts/sdk-approval.ts)，把“发起请求”和“收到决定”分别圈出来。不要直接把练习中的“所有 read 都允许”搬到用户目录。

## 复盘

如果批准后文件被另一个调用改过，刚才审批的是哪份内容？下一章在编辑点再检查要替换的旧文本。它能拦下一部分过期请求，但还不能保证整个文件版本没有变化。

[失败用例](../go/learn/13_gate_test.go) · [Go 参考实现](../go/learn/13_gate.go)

---

[12 三次查询，两个槽位，按什么顺序交卷](12-batch.md) ← [全书目录](README.md) → [14 安全修改一行 Go 代码](14-edit.md)
