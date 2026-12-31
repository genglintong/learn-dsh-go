# 166 脚本算到一半失败，父会话收到什么

## 返回一次结果需要两份信息

程序里已经有一个 42。接下来可能执行 `return 42`，也可能在交付前抛出异常，还可能是用户中止了整个请求。如果调用者只看这个数字，就分不清它是正式报价还是半成品。让工作流同时交出结束原因和候选值。

在 `go` 目录运行

```sh
go run ./cmd/learn 166
go test -v ./_work -run '^Test166'
```

在 `_work/166_flowreturn.go` 补全 `FinishPlan`。先读[用例](../go/learn/166_flowreturn_test.go)，再对照[参考实现](../go/learn/166_flowreturn.go)。

## 用同一个候选值试四条路

| 程序停在哪里 | 小练习看到什么 | 真实工具还要做什么 |
| --- | --- | --- |
| 正常返回 42 | `42` | 加入名称和已启动成员数 |
| 没写返回语句 | `null` | 把缺省返回转换为能传输的值 |
| 计算后抛错 | `RUN_FAILED` | 保留能说明具体故障的错误码 |
| 调用者中止 | `ABORTED` | 交回宿主已有的取消身份 |

练习用空串表示没有返回值。真实 JSON 里的空字符串包含一对引号，和 `null` 可以区分。再试一次带循环引用的对象。它在解释器里合法，却不能直接作为 JSON 离开解释器。遇到这种值时，工作流要明确报错，不能把丢掉字段的对象冒充报价。

## 原版 DSH 怎样跨过解释器边界

[`drive`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L97-L113) 负责观察顶层脚本是否完成。跟到 [`materializeResult`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L126-L138)，看看脚本内部的对象怎样复制为普通数据。再到工具层的 [`stopReasonError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src/index.ts#L199-L216)，核对调用者撤销与工作流自身出错的不同含义。注意这一步已经不再执行 JavaScript。

## 进阶实作　区分返回值与中止原因

```sh
go run ./cmd/learn -deep 166
go test -overlay=./_deep166/overlay.json -v ./internal/workflow -run '^TestDeep166'
```

在 `_deep166/engine.go` 重建 [`Output`](../go/internal/workflow/engine.go)，用[进阶测试](../go/internal/workflow/deep166_test.go)检查。

把 [Go 的 guest.js](../go/internal/workflow/guest.js) 中的 `plain` 和 [TS 端的 snapshot](../ts/workflow-guest.ts) 放在一起看。复制时允许不同路径指向同一个值，遇到仍在当前递归路径上的对象才判定成环。最后读 [Go 的 Output](../go/internal/workflow/engine.go) 与 [TS 工具出口](../ts/workflow.ts)。进阶测试刻意让错误旁边也带上 42，检查错误结果没有把这个数字泄露给下一步。

[165 标题写在说明里，为什么不能塞进代码](165-flowmeta.md) ← [全书目录](README.md) → [167 同一段结果为什么有三种长度](167-flowclip.md)
