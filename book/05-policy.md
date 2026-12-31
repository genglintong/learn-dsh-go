# 05 从工具清单到执行权限

报价工具上线了，有个客服账号只允许看目录是否可用。你从给模型的工具清单里去掉了 `catalog_total`。昨天的对话还留着这个工具的名字，模型又提出同样的调用。**只改菜单时，谁拦得住它？**

## 1　先证明动作真的发生过

```sh
go run ./cmd/learn 05
go test -v ./_work -run '^Test05'
```

`_work/05_policy.go` 里的 `Guard` 直接把 `next` 返回给调用者。`next` 是一个 `Execute`，也就是第 3 章的 `func(Call) string`。测试给它包了一层计数器，函数一进门就加一。预测前先分清下面三个量。

| 观察位置 | 起点 | 目标 |
| --- | --- | --- |
| `p.Visible()` 准备展示的名称数 | 1 | 1 |
| `report` 给出的调用数 | 2 | 2 |
| `next` 真正进入的次数 | 2 | 1 |

本章的 `Model.Complete` 只接收历史。我们先单独检查 `Visible()`，第 06 章再把这份清单通过 HTTP 真的发出去。测试中的模型对权限变化一无所知。刻意这样设计，可以模拟旧历史、过期缓存或模型生成了清单之外的名字。假如模型自动配合不再提第二个要求，这个测试就没法检验执行权限了。

## 2　先认识两份拷贝

查看 `Permit` 和 `Visible`。把它们想成权限配置的入口和出口。

```go
names := []string{"catalog_status"}
p := Permit(names...)
names[0] = "catalog_total"
p.Visible()[0] = "catalog_total"
```

第一次改写来自配置的原持有人。第二次来自拿到清单的使用者。回想上章 `history` 的底层数组。`Permit` 接收可变参数，`names...` 仍可能与调用者共享底层数组。第一个 `slices.Clone` 防止配置被外部悄悄修改。第二个保证展示清单的人也没有修改授权的能力。这里元素是字符串，拷贝一层就足够。

试着分别去掉一次克隆。先把下一节的 `Guard` 写好再做这步，观察哪项工具反倒被允许了。最后恢复这两份克隆。

## 3　把决定放在最后一道门上

在 `Guard` 里返回一个闭包。`p` 和 `next` 在组装时确定，`c` 到每次调用时才出现。

```go
return func(c Call) string {
    if !slices.Contains(p.allowed, c.Name) {
        return "tool_denied"
    }
    return next(c)
}
```

把闭包传给 `Loop`。原有循环完全不用改。按这条顺序跟一次栈。

```text
Loop → Guard(call-1) → Catalog → catalog:ok
     → Guard(call-2)           → tool_denied
     → model.Complete          → catalog:ok | tool_denied
```

运行 `go test -v ./_work -run '^Test05'`。注意用例末尾还有一个故意缺参数的请求。被禁止的调用连参数解析也不应进入。若先执行、再把结果改成拒绝，最终文字相同，计数器会把这个问题揪出来。

## 4　对照原版 DSH 的三种检查

- **声明给模型。** [`projectToolSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L143-L150) 从当前作用域或这一步的声明生成 schema。跟着 `declared` 往下读，注意可见工具的描述与已知名称是分开的。我们现在只暴露名字，第 6 章补上字段描述。
- **调用时再查。** [`execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L506-L525) 选择当前根注册表，用这一步的声明与仍然有效的定义做检查，再交给批调度器。试想插件刚好被卸载，本章静态的名字切片表达不了“同名定义已更换”。
- **执行前再决定。** [`prepare`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L261-L296) 可以得到允许、询问或取消等决定，还要检查守卫。这里的闭包只有允许与拒绝两个出口。第 13 章再单独处理逐次审批。

打开 [Go `Registry.Definitions` 与 `prepare`](../go/harness/tools.go) 和 [TS `Registry.definitions` 与 `prepare`](../ts/tools.ts)。找到两次 `allowed` 的用途。项目能先区分工具是否已注册，再区分当前身份能否用。小练习碰到清单外的陌生工具一律答 `tool_denied`。

## 5　同一个 call-2，原版给模型看什么

先猜一遍。如果算价工具不能用，第二次请求里会少掉一条消息吗？工具结果会写“没有权限”，还是“没有这个工具”？把两个问题分别写下答案，再运行这一组。

```sh
go test -count=1 -v ./_work -run '^Test05Replay$'
```

如果以前已经生成过本章，看到 `no tests to run` 说明旧文件里还没有这组测试。用 `go run ./cmd/learn -solo 05` 另开练习，把你的 `Guard` 填到 `_solo05/05_policy.go`，测试命令中的 `./_work` 同样换成 `./_solo05`。

打开[这组输入和实测预期](../tests/fixtures/turn.json)。两次都问 `report 3`，模型都要求 `call-1` 查目录、`call-2` 算总价。只改当前 Agent 的权限。两次实验的最终回答都固定为 `done`，光看最后一行分辨不出前面发生了什么。

| 观察位置 | 开放两项 | 只开放目录 |
| --- | --- | --- |
| 可见的工具数 / 第一轮提出的调用数 | 2 / 2 | 1 / 2 |
| 进入工具体的顺序 | 查目录、算价 | 只查目录 |
| 第二次请求的消息数，忽略系统提示 | 4 | 4 |
| 交给 `call-2` 的结果，学员 Go 和课程两端 | `total:21` | `tool_denied` |
| 交给 `call-2` 的结果，原版 DSH | `total:21` | `Error: unknown tool "catalog_total"` |

沿着[原版回放测试](../tests/upstream-turn.spec.ts)走三步，弄清最后两行为什么不同。

1. 先在父作用域注册两个工具，再在当前 Agent 上执行 `agent.ctx.tools.restrict({ deny: ['catalog_total'] })`。看 [`restrict`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L271-L294) 怎样复制集合、把限制挂到当前作用域。对照你写的 `Permit`，原版还要处理继承和解除限制。
2. 原版模型适配器的第二次请求能看到两条工具结果。回头查 [`dispatchedDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L140-L144)，准备阶段没有拿到可用定义时，分派会在工具体外停止。这里的 `definition === undefined` 就是本次调用停下来的位置。再看 [`capturedDefinition`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L129-L133)。如果准备后换掉了同名工具，原版还会比较定义的身份。
3. 把 [`ToolNotFoundError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/contracts.ts#L306-L322) 中的 `UNKNOWN_TOOL` 和模型看到的文字分开。前者留在 `tool/result` 事件的错误信息里，后者随消息进入下次请求。课程的 `Guard` 用 `tool_denied` 暴露了“被拒绝”这个区别。仅凭原版这条错误，模型无法断言工具在所有作用域都没有注册。

**动一次手脚。** 在拒绝分支返回前偷偷加一行 `_ = next(c)`，只跑 `go test -count=1 -v ./_work -run '^Test05Replay$/^status-only$'`。两条消息仍然正确，最后一句仍是 `done`。找到失败的那条断言，指出为什么它要记在 `Guard` 内侧，再删掉故障重跑。

这里的 Go 命令运行你写的代码，原版列从同一份样本读取。要亲自从固定提交重建证据，按[三端复跑步骤](../docs/original-dsh.md#同一批调用只改变当前-agent-的权限)运行。原版使用真实循环和工具系统，报价规则与模型均由实验提供。

## 6　第一次运行你自己写的 Agent

第 5 章同时生成了 `_work/cmd/shop/main.go`。打开它看 import，里面的 `learn` 指向你的练习包。你可以先运行下列三组条件，每次只改一项。

```sh
go run ./_work/cmd/shop 3
go run ./_work/cmd/shop -status-only 3
go run ./_work/cmd/shop 101
```

对照三次输出中编号为 4 的工具消息。依次是 `total:21`、`tool_denied`、`invalid_arguments`。前两次是同一份请求遇到不同权限，后两次是不同的拒绝理由。试试在你写的 `Catalog` 里暂时改一下单价，确认第 1 条命令的数字跟着变，后两条不受影响，再恢复单价并跑测试。

现在用仓库的完整 Go 程序做一次对照。

```sh
DSH_PROFILE=status-only go run ./cmd/dsh run 'report 3'
```

找第 5、6、7 个事件。第 5 个 `tool.request` 告诉你模型提出了要求，第 6 个的 `code` 是 `tool_denied`，第 7 个仍是 `model.request`。拒绝也可以是给模型的观察。工具体是否被进入，要回到刚才的计数测试核对。

留一个迁移题。若只允许查询 10 件以下的价格，名字清单够用吗？你得先确认名字允许，再解码和验证数量，最后按参数授权。下一章先看看模型从哪里知道应该传 `quantity`。

[失败用例](../go/learn/05_policy_test.go) · [Go 参考实现](../go/learn/05_policy.go)

---

[04 两次请求，五条消息，一个回合](04-loop.md) ← [全书目录](README.md) → [06 把同一段对话装进 HTTP 请求](06-http.md)
