# 431 直接点名 read，为什么连审批都没有

模型要求 `read`。配置明明注册了它，执行记录却没有出现审批请求。把调用名换成瞎编的 `ghost`，拒绝策略反而运行了。这两条请求都没有触发读文件，为什么拒绝时点不同？

回到[第 152 章的程序工具模式](152-ptcroot.md)。一个工具可以只允许被 `run_code` 内的程序调用。这里称它为程序绑定。模型本身能直接点名的工具在根目录里。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 431
go test -v ./_work -run '^Test431'
```

打开 `_work/431_rootpath.go`，补全 `RootPath`。先读[测试输入和预期](../go/learn/431_rootpath_test.go)，再核对[参考实现](../go/learn/431_rootpath.go)。

## 用两份名字表找到分叉

令根目录为 `[run_code, status]`，程序可用列表为 `[read, status]`。额外加入 `status` 是为了检查两边同时命中的次序。真实的程序模式实验只把 `run_code` 发给模型。

| 请求 | 根目录 | 程序可用 | 本课分支 | 安装拒绝策略后的效果 |
| --- | --- | --- | --- | --- |
| run_code | 有 | 无 | direct | 正常进入策略 |
| status | 有 | 有 | direct | 根入口优先 |
| read | 无 | 有 | binding | 提前拒绝，提示可直接调用的入口 |
| ghost | 无 | 无 | unknown | 普通未知名字仍会受策略约束 |

1. 在 `RootPath` 先遍历 `direct`。找到名字就返回直接路径。根目录返回成功，后续仍需检查本步声明与当前身份。
2. 根目录确实没有时，再查 `bindings`。已有但只能间接使用的工具，必须在执行前策略之前拒绝。否则用户可能看到一条永远不应允许的直接读取申请。
3. 其他未知名字交给普通准备流程。若策略拒绝就报告拒绝。若策略放行，仍然因为没有捕获到定义而得到 `UNKNOWN_TOOL`。
4. 运行[程序对照](../tests/sdk-ptc.mjs)里的 `refuses program-only bindings`。在两条调用都匹配同一拒绝策略的前提下，只应出现一条拒绝记录。

## 用反例检查实现

如果合并两张表再按名字查，模型将直接够到程序内部的 `read`。如果把根目录查不到的名字一律拦在策略前，`ghost` 又会错误地跳过策略。两个表各保留自己的职责，才能同时通过这两条断言。

## 原版 DSH 怎样处理这一步

- [`root.get`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L506-L516)　根入口可直接解析的名字不触发这次提前拒绝。先跟踪只向模型提供 run_code 的场景。
- [`registered`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L513-L523)　根入口找不到时，原版还会查询工具是否已注册。比较程序内可用的 read 和虚构名字。
- [`refusal`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L189-L204)　核对直接拒绝与普通未知名字的分叉。提前完成的调用不会触发执行前策略。

原版 `get` 负责本步可见性，`reject` 另查根目录和全局注册状态。Go 在[程序入口](../go/cmd/dsh/sdk_ptc.go)给仅含 `run_code` 的表附上原绑定表，TS 在[构造程序目录时](../ts/ptc.ts)保留同样的引用。两端都在 `rejectBinding` 里判断这条特殊路径。课程只复现已有的程序模式，没有实现任意多层注册树。

## 进阶实作　直接点名 read，为什么连审批都没有

```sh
go run ./cmd/learn -deep 431
go test -overlay=./_deep431/overlay.json -v ./harness -run '^TestDeep431'
```

编辑 `_deep431/tools.go` 中的 `rejectBinding`。检查[进阶断言](../go/harness/deep431_test.go)，再对照 [Go 运行时](../go/harness/tools.go)和 [TypeScript 的 `rejectBinding`](../ts/tools.ts)。

在进阶测试中给 `gate` 加计数。先调用内部绑定 `read`，观察零次。再传完全陌生的名字，计数变成一。最后回到绑定前的原目录，验证它没有被永久改写。继续做下一章，把可直接调用的入口写到正确的回执里。

[430 标签已经打印，换表后应由谁交回回执](430-inflight.md) ← [全书目录](README.md) → [432 怎样把拒绝原因交还给正确的那次调用](432-errorticket.md)
