# 03 把一句建议变成受约束的函数调用

用户问“买三件要多少钱？”如果模型可以自己传 `price:0`，后台即使认真做乘法也会给出错误报价。本章把单价固定在宿主。模型只拿到两个动作名，可以查目录状态，也可以提交数量。算完的数字来自你的 Go 函数。

## 1　先当一次模型

```go
Call{
    ID:   "call-2",
    Name: "catalog_total",
    Args: json.RawMessage(`{"quantity":3}`),
}
```

这张请求单有三个独立维度。`Name` 决定路由，`Args` 决定业务输入，`ID` 帮我们把结果还给正确的提问。假如同一轮里模型先问 3 件，再问 8 件，两次 `Name` 完全相同。用名称当结果表的键会丢掉一次报价。

现在运行测试。在 `go` 目录操作。

```sh
go run ./cmd/learn 03
go test -v ./_work -run '^Test03'
```

`_work/03_call.go` 里的起点只识别 `catalog_status`。测试会连续打印多条失败，先看 `{"quantity":3}` 那行，应该得到 `total:21`，实际是 `unknown_tool`。不要被其他红字分散注意力，先让这一行变绿。

## 2　先取出对象，再谈业务

把 `"encoding/json"` 和 `"fmt"` 放回 import。先用这个临时版本替换 `Catalog` 函数体。它能算 21，但有漏洞。动手前先预测哪行测试会揭穿它。

```go
if c.Name == "catalog_status" {
    return "catalog:ok"
}
if c.Name != "catalog_total" {
    return "unknown_tool"
}
var args struct{ Quantity float64 }
if json.Unmarshal(c.Args, &args) != nil {
    return "invalid_arguments"
}
return fmt.Sprintf("total:%d", int(args.Quantity)*7)
```

重跑 `go test -v ./_work -run '^Test03'`。当变量 `args.Quantity` 的值是 1.5 时，`int(args.Quantity)` 会截成 1，算出错误的 7。直接在 Go 源码写 `int(1.5)` 则无法编译，因为常量 1.5 不能表示成整数。结构体还会默认忽略没声明的 `price`，缺字段时会保留零值。每种问题都对应一个真实的业务决定。你愿意让后台悄悄接受哪一种？

我们要知道究竟传了哪些键。改用 `map[string]json.RawMessage`，只解析最外层对象。

```go
var fields map[string]json.RawMessage
if json.Unmarshal(c.Args, &fields) != nil || fields == nil {
    return "invalid_arguments"
}
```

`null` 解码到 map 可能没有错误，所以需要第二个条件。`RawMessage` 暂时保存每个值的 JSON 字节，这样 `"3"` 和 `3` 仍然可以区分。

## 3　让成功路径足够窄

在上面这段后面按名称 `switch`。状态工具只收空对象。报价工具走下面的条件。未知名称返回 `unknown_tool`，已知名称不满足条件则在 `switch` 后统一返回 `invalid_arguments`。

```go
case "catalog_total":
    var qty float64
    if len(fields) == 1 && json.Unmarshal(fields["quantity"], &qty) == nil &&
        qty >= 1 && qty <= 100 && qty == float64(int(qty)) {
        return fmt.Sprintf("total:%d", int(qty)*7)
    }
```

按从左到右的短路顺序走一遍。多余字段先出局。只有 `price` 时，查不到 `quantity` 会得到空字节，解码失败。数值先限制到 1–100，再检查有没有小数部分。`100.0` 表示整数值，应得到 700。

| 输入 | 到达的最后一步 | 结果 |
| --- | --- | --- |
| `{"quantity":3}` | 宿主计算 `3*7` | `total:21` |
| `{"quantity":1.5}` | 整数值检查 | `invalid_arguments` |
| `{"quantity":1,"price":0}` | 字段数检查 | `invalid_arguments` |
| `{"quantity":"3"}` | 数值解码 | `invalid_arguments` |

现在再跑测试。通过后增加 `{"quantity":1e2}`。本例采用 Go 和 JS 常见的浮点语义，科学计数法写成的 100 也能通过。若业务要求保留数字原始写法，或拒绝任意精度小数和重复 JSON 键，需要在转成 `float64` 和 map **之前**检查原始 token。这个教学工具没有提供那种保证。

## 4　对照原版 DSH 的执行链

| 动作 | 在原版读什么 | 在课程里如何简化 |
| --- | --- | --- |
| 选择工具 | [`createExecution`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L181-L206) 捕获名字、调用 ID、定义和拒绝条件 | 一个 `switch`。目录数据是本书提供的固定业务。 |
| 固定参数 | [`snapshotJsonValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L228-L236) 分离并冻结参数 | 本地从字节解码出独立 map，业务约束写在处理函数里。 |
| 进入处理函数 | [`dispatchToolBody`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L333-L354) 检查取消、找到捕获的定义，调用 `tool.execute` | 这里只做纯计算。真正的工具还要处理执行中取消、异常及输出规范化。 |

再看 [Go `Registry.prepare` 和 `numberTool`](../go/harness/tools.go) 与 [TS `Registry.prepare` 和 `numberTool`](../ts/tools.ts)。两端运行时先查注册和授权，再解码参数。本章 `Catalog` 先解码最外层，故意把“未知名称加坏 JSON”这个组合留给你。给它补一个测试，解释根据哪一层决定错误优先级。

## 为什么工具错误要交给下一轮

设想输入是 101。第二次模型调用可以解释数量上限，或者请用户修正。若宿主一遇到参数错误就退出，模型连观察错误的机会都没有。下一章把 `invalid_arguments` 当成一条带 ID 的工具消息写回历史。现在已有提问、回复、执行，缺的正是把这三件事串起来的循环。

[失败用例](../go/learn/03_call_test.go) · [Go 参考实现](../go/learn/03_call.go)

---

[02 给模型一份不会被改坏的历史](02-history.md) ← [全书目录](README.md) → [04 两次请求，五条消息，一个回合](04-loop.md)
