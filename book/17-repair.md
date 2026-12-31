# 17 让 Agent 修复一个 Go 函数

这一章请把自己当成调用 Agent 的开发者。验收要求只有一句话，`Total(q)` 应该返回数量乘以单价 7。模型回答“修好了”，你打算把什么证据交给同事？

把前面学过的四个边界放在一起。模型提出动作，宿主控制可用工具，每次编辑需要批准，最后由模型之外的程序决定这次改动能否交付。

## 1　先跑终点，再亲手拆掉它

在 `go` 目录先跑仓库提供的完整版本。它只处理内置的练习源码。默认用脚本模型，不会把你的项目交给外部服务。

```sh
go run ./cmd/repair
```

观察下面四个阶段。第一个和最后一个由 Go 宿主控制，模型只参与中间部分。

```text
原始源码   Total(3) 实际为 10，测试要求 21        → 失败
工具回环   read → edit → read                     → 看见乘法
模型结束   不再请求工具                            → 等待验收
重新测试   Total(1)=7，Total(3)=21，Total(100)=700 → 通过
```

现在生成自己的版本。

```sh
go run ./cmd/learn 17
go test -v ./_work -run '^Test17([^0-9]|$)'
```

`17_repair_test.go` 有个叫 `pretender` 的模型。它一上来就说 `verified: return q * 7`，一次工具也没用。`_work/17_repair.go` 的起点只看 `RunObserved` 有没有报错，于是错误地报告成功。先让这个说谎的模型过不了关。

## 2　让检查器先独立工作

读 `CheckPrice` 和 `priceTest`。测试样例有 1、3、100 三个数量，能抓住把答案硬写成 21 的错误。检查器只接受两份逐字匹配的可信程序，加法版本和乘法版本。通过这道检查后才建临时目录，写固定文件，用 `go test -count=1 price.go price_test.go` 执行测试，再回收目录。

先看它的三种返回。`false, nil` 表示测试真正跑了，且命中了预设的业务失败。`true, nil` 表示检查通过。`err != nil` 可能是源码超出允许范围、Go 无法启动或请求被取消。绝不能把环境故障当作已经复现了 bug。

在 `Repair` 里保留 `w := harness.NewWorkbench()`，再写这个闭包。按需加回 `"slices"`，其余依赖已经被检查器使用。

```go
check := func() (bool, error) {
    src, _ := w.Source("price.go")
    return CheckPrice(ctx, src)
}
ok, err := check()
if err != nil {
    return err
}
if ok {
    return errors.New("fixture must fail before editing")
}
```

这个闭包每次重新读 `w`。如果只在初始时保存一份字符串，最后测试的仍会是旧程序。

## 3　只交出完成任务必需的能力

第 14 章的工作区能读、整文件写和局部编辑。这里只需要其中两个。先删除 `write` 再注册，不把整文件覆盖权交给模型。保留你在第 13 章实现的 `EditGate`。

```go
tools := slices.DeleteFunc(w.Tools(), func(t harness.Tool) bool {
    return t.Definition.Function.Name == "write"
})
reg, err := harness.NewSDKRegistry("", tools...)
if err != nil {
    return err
}
app := harness.App{Registry: reg, Model: model, Rounds: 6}
turn := harness.SDKTurn{BeforeTool: EditGate(
    func(_ context.Context, path string) bool { return path == "price.go" },
)}
if observe != nil {
    turn.Observe = func(e harness.Event, _ int) error { return observe(e) }
}
if _, err = app.RunSDKObserved(ctx, prompt, "demo", turn); err != nil {
    return err
}
```

为什么设 6 轮而脚本只走 4 轮？一轮读，一轮申请修改，一轮读回，最后一轮解释。预算还允许有限度的纠错。`RunSDKObserved` 让审批回调真的接入分派过程。这里直接在 Go 进程内组装 SDK 运行时，无须再跨一次管道。

## 4　独立验收，拒绝只报喜的模型

在 `Repair` 末尾再次调用 `check`。不要把模型说的 `verified` 当条件。

```go
ok, err = check()
if err != nil {
    return err
}
if !ok {
    return ErrUnverified
}
return nil
```

```sh
go test -v ./_work -run '^Test17([^0-9]|$)'
go run ./_work/cmd/repair
go test ./_work
```

第二条命令链接的是**你的练习包**。如果你在第 13 章把所有编辑都拒绝，这里就会失败。先看工具结果和读回顺序，再看独立测试。把 `allow` 暂时改为恒假，确认返回失败后再恢复。最后审查一次，谁能改测试文件？谁能选择要执行的命令？在本实验中两者都由宿主固定。

## 5　对照原版 DSH，哪些职责留给宿主

| 我们串起来的动作 | 原版代码 | 关键差异 |
| --- | --- | --- |
| 把可用工具交给模型 | [`projectToolSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L143-L150) | 课程显式挑两个，原版还由作用域、插件配置和步骤声明共同决定 |
| 审批后实际编辑 | [`checkGuards`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L267-L298) 和 [`applyEditTool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/edit.ts#L76-L102) | 课程只接触内存文件，原版要处理文件系统边界 |
| 等模型停止要求动作 | [`result.concluded`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L566-L581) | 完整回合可以因多种原因终止，模型不再要求动作也不能证明业务正确 |
| 执行外部程序 | [`async execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash/src/index.ts#L524-L553) | 原版有受配置和权限约束的命令工具。本练习把选择命令和运行测试的责任留给可信宿主 |

读 [Go `repairStep`](../go/harness/workbench.go) 与 [TS `repairStep`](../ts/workbench.ts)。两端可比较脚本的工具决策与读回。独立编译和测试由 [Go 验收入口](../go/cmd/repair/main.go) 完成。没有声称 TS 或上游内置了同一套价格测试。

## 选做，换到 HTTP 适配器

运行 `go test -v ./cmd/repair -run '^TestLiveRepairLoopback'`。它会启动带 `-live` 参数的真实命令，把地址指向测试进程内部的 HTTP 服务。服务逐次检查工具清单、调用 ID 和读回内容。可以检验联网路径，全程不需要真实账户。

要使用已获授权的 Chat Completions 服务，另行在环境里配置 `DSH_BASE_URL`、`DSH_MODEL`、`DEEPSEEK_API_KEY` 后执行 `go run ./cmd/repair -live`。会发送练习提示和合成源码，服务可能计费。不要把密钥写进代码、示例或终端截图。外部模型也必须过同一个检查器。哪怕只多了格式变化，严格白名单也会拒绝。这个小练习没有提供运行任意生成代码的隔离环境。

**一次真实排障。** 用 Magpie 的 Kimi K3.1 Pro 试这条路径时，第一笔请求很快就收到了 HTTP 400。还没开始读 SSE，这时去改分片逻辑或延长等待都没有用。保留相同模型和工具，去掉 DeepSeek 专用的 `thinking` 字段，再发送通用 Chat Completions 请求，四轮请求都返回 200。最终是否修好仍看独立的三组 Go 断言。检查 [Go 请求构造](../go/harness/deepseek.go) 和 [双端回归](../tests/course-contract.mjs) 中的 `chat-completions`，区分认证、请求参数、流解析和业务验收这四层。

还剩一个更难的问题。如果用户把历史退回到“刚批准编辑，还没看到结果”，能不能让 Agent 自动再改一次？

[失败用例](../go/learn/17_repair_test.go) · [Go 参考实现](../go/learn/17_repair.go)

---

[16 收到了消息，什么时候才算完成](16-sdk.md) ← [全书目录](README.md) → [18 工具执行到一半，怎样从历史分支](18-fork.md)
