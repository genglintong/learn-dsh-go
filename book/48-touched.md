# 48 读到子目录，哪一步开始看到新规则

现在模型已经知道项目的通用规则。它第一次提到 `lib/db/price.go`。这个文件旁边有一份 `AGENTS.md`，要求查询必须带超时。**哪一次请求才能看到这条说明？**

先预判四个动作。模型在回复中写出路径、调用 `read` 失败、用 `apply_patch` 创建文件、成功读取该文件。固定版本里，只有最后一个能触发这次下钻。若第一个动作就查磁盘，模型随便写个路径就能让我们读取没有触及的目录。

## 第一步　从已经结束的调用筛出路径

在 `go` 目录运行，先读 [Test48](../go/learn/48_touched_test.go)，再打开 `_work/48_touched.go`。

```sh
go run ./cmd/learn 48
go test -v ./_work -run '^Test48'
```

`BelowCWD` 这次收到的是调用结果，脚本已把事件里的参数解析成 `FileUse`。先沿着 `Test48PositiveEvidence` 写出期望，只有 `lib`、`lib/db`、`lib/cache`，恰好各一次。

1. 在工具返回之后筛选。原版 DSH 的 [`tools/result`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L358-L374) 检查执行结果、所属 Agent 和取消信号。Go 在 [SDK 的 tool.result 分支](../go/cmd/dsh/sdk_session.go) 检查 `IsError` 和 `ctx.Err()`，写入结果后再记录符合条件的路径。
2. 按 [`filePathFromExecution`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L75-L83) 的名单只认 `read`、`write`、`edit`。原版拿的是这一次调用参数里的 `file_path`。`apply_patch` 一次可涉及多条路径，这个监听器没有把补丁展开。练习里故意塞了一条带路径的补丁来检查你的筛选。
3. 先转成相对当前目录的**父目录**，再拆层。`lib/db/a` 需要看 `lib` 和 `lib/db`。`../foreign/a` 不应进入。`filepath.IsLocal` 做词法检查，实际读文件时还需要根目录约束。原版 [`descendantDirsBetween`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/files.ts#L276-L283) 同样从目标的父目录开始，不过对 `..` 开头的名字有更宽的前缀排除。
4. 一批里第二个路径是 `lib/cache/a`，不要再加一次 `lib`。对照 [Go 参考实现](../go/learn/48_touched.go)，把最后一次去重删掉，看看哪个目录多出现了几次。

## 第二步　为什么不能一读完就立刻调用模型

假设第 1 步一次请求三个工具。最快的工具先读完，另外两个还没有结果。过早发下一次请求，会把一个工具批次切断。原版 [`projectTouch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L311-L328) 把正在执行步骤里的路径先放进 `stepTouches`，等到 `step/end` 才让投影队列处理。[`syncInbox`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L245-L270) 还能替换尚未交付的说明。

```text
请求 1   用户问题、根目录说明、工作目录快照
         工具调用 → 持久化工具结果 → step/end
         next-step 队首加入一条说明 → 下一步领取
请求 2   step/start → user/message
         最后一组内容里同时有 tool_result 和子目录说明
```

用 [Go 的 queueInstructions](../go/cmd/dsh/sdk_instructions.go) 与 [TS 的 queueInstructions](../ts/sdk.ts) 跟一遍。课程在下一步开始前合并本批路径，最多写一条说明。原版按路径串行投影，还能汇总嵌套执行。多个工具同时完成时，中间队列更新次数不能用这幅图推断。

## 进阶实作　辨认可以触发检查的调用

```sh
go run ./cmd/learn -deep 48
go test -overlay=./_deep48/overlay.json -v ./cmd/dsh -run '^TestDeep48'
```

[进阶测试](../go/cmd/dsh/deep48_test.go) 直接传入 `harness.ToolCall`。在 `touchedInstructionPath` 中先检查函数名，再把 `Function.Arguments` 解到只含 `file_path` 的结构体。缺字段、值是数字、JSON 破损都不产生路径。保留对参数的类型检查，即使上游已经验证过工具输入。

**回到开头的超时要求。** 读文件这一步发出的请求尚未看到子目录说明。读取结果回来之后，模型才有机会按新规则修改代码。因此不能把项目说明当作读写授权。工具本身能否执行仍由[第 5 章](05-policy.md)的权限入口和[第 39 章](39-verdict.md)的检查决定。

[47 425 字节的预算怎么发出了 526 字节](47-budget.md) ← [全书目录](README.md) → [49 文件变了、删了、暂时读不了，分别说什么](49-refresh.md)
