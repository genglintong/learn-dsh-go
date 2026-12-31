# 450 两张收据只有一张存在时应该交付几张

模型制作了价目表和收据，最后调用 `present`。第一张已经落盘，第二张还没有生成。用户看到一张孤零零的价目表，可能会以为任务已完成。这里要让交付声明整批成功，或者一张也不发布。

先理解 `present` 的作用。它记录用户接下来可以打开的文件位置，不复制文件内容。文件之后被移走，旧记录也不会神奇地恢复原文件。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 450
go test -v ./_work -run '^Test450'
```

打开 `_work/450_apppresent.go`，补全 `PresentDesk`。先读[测试输入和预期](../go/learn/450_apppresent_test.go)，再核对[参考实现](../go/learn/450_apppresent.go)。

## 分开校验、暂存、发布

1. 把 `publish` 写成测试可以接管的函数，让它记录调用次数和收到的路径。先保证空数组和超过上限的数组不会触发任何调用。
2. 逐个把已经确认的普通文件放入局部切片 `staged`。其中一个不符合就直接返回。这个切片尚未交给调用者。
3. 循环结束后再检查复核结果。只有成功才把整份切片传给 `publish`。测试在函数退出后还会修改原始输入，确认已经交出的清单没有跟着改变。
4. 真正的文件系统分三步。`Lstat` 看末端本身是什么，拒绝拿符号链接冒充文件。再解析路径中的目录别名，最终检查目标还是同一个普通文件。

假设把 `maxFiles` 配成 1。即使第一个文件存在，提交两份也要在查磁盘前被拒绝。工具提示里的建议数量和配置里的执行上限各有用途。

### 先用纸笔跑一次失败

把 [Test450PresentDesk](../go/learn/450_apppresent_test.go) 里的第二组输入单独拿出来。调用者要交付 `price` 和 `receipt`，第二项不存在。先画两列，左边是本次调用可以丢弃的暂存清单，右边是用户已经看见的清单。练习通过后，把这段放到自己练习目录的 `Test450PresentDesk` 函数末尾，重跑本章的 `go test -v` 命令。

```go
names := []string{"price", "receipt"}
kinds := map[string]string{"price": "file", "receipt": "missing"}
calls := 0
done := PresentDesk(names, kinds, true, func(batch []string) {
    calls++
})
t.Log(done, calls)
```

| 走到哪一步 | 本次暂存 | 已发布 |
| --- | --- | --- |
| 进入函数 | 空 | 0 次 |
| 第一项是普通文件 | `[price]` | 0 次 |
| 第二项缺失，返回 `false` | 丢弃 | 0 次 |

反过来，把 `receipt` 改成 `file`，同时把第三个参数改成 `false`。此时两项都合法，复核却没有放行，所以 `done` 仍是 `false`、`calls` 仍为 0。两次运行的返回值相同，第一次应停在文件检查，第二次应停在发布前。对应到下面的原版代码，先找 `pending` 在哪里创建，再找谁有权把它转成用户可见的事件。

## 用反例检查实现

先把 `publish` 挪到循环里。第二张缺失时会返回失败，第一张的发布次数却已变为 1。测试既查布尔结果又查调用次数，才抓得住这种假失败。

另一个真实的错误来自检查顺序。输入 `{"path":"missing","description":5}` 时，过早读取路径会先报文件不存在。原版先验证整份输入声明，正确结果是描述必须是字符串。运行时先校验完整参数，之后再查文件。

## 原版 DSH 怎样处理这一步

- [`maxFiles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/deliverables/tool-present/src/index.ts#L79-L87)　原版先确认会话和开放回合，再检查文件数量上限。它与描述里建议的数量是否相同？
- [`pending`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/deliverables/tool-present/src/index.ts#L88-L98)　对比 lstat、resolve 和 stat 的职责。整个循环之后才有 pending 记录，哪个分支能阻止留下前缀？
- [`deliverables/presented`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/deliverables/tool-present/src/index.ts#L101-L109)　找到 pending 的取出和删除。工具结果被复核改成失败时，交付事件还会出现吗？

原版用按工具执行对象索引的 WeakMap 暂存结果。工具完成后取出并删除，成功才追加交付事件。Go 把待发布列表放到 `ToolOutput.Meta`，由 [工具结果提交处](../go/cmd/dsh/sdk_tools.go)检查错误和合成结果。TS 在 [SDK 结果处理](../ts/sdk.ts)完成对应工作。这能防止部分清单被发布，不保证路径指向的文件以后永远不变。

## 进阶实作　两张收据只有一张存在时应该交付几张

```sh
go run ./cmd/learn -deep 450
go test -overlay=./_deep450/overlay.json -v ./cmd/dsh -run '^TestDeep450'
```

编辑 `_deep450/sdk_present.go` 中的 `collectPresentation`。检查[进阶断言](../go/cmd/dsh/deep450_test.go)，再对照 [Go 运行时](../go/cmd/dsh/sdk_present.go)和 [TypeScript 的 `presentTool`](../ts/app-tools.ts)。

先跑进阶测试，它只验证“准备交付”。再回仓库根执行 `node --test --test-name-pattern='^DSH sdk .*(validates delivery|records only complete)' tests/contract.mjs`。检查事件依次为 `tool/call → deliverables/presented → tool/result`，编号来自同一次调用。移动文件后重启并再次提交，确认新路径和新回合编号都发生了变化。

收据交出后，店主希望定期核对价格。转到[日程投递实验](../docs/labs/sdk-app.md#6到期提醒怎样进入会话)，用同一套方法区分到期、收件箱确认和模型完成。

[449 查不到接口时模型能据此修正什么](449-appinspect.md) ← [全书目录](README.md) → [独立实战](cart.md)
