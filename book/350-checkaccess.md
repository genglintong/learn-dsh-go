# 350 为什么查看插件也要先问一次

仓库的资料助手问，库存插件还在吗？上一个实验里你可以直接让宿主列出插件。这次换成模型发出请求。工作目录只准读取，你希望查一次清单。模型下一步还可能请求把插件停掉。上一轮的同意能沿用吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 350
go test -v ./_work -run '^Test350'
```

在 `_work/350_checkaccess.go` 补全 `ManageAccess`。先读[用例](../go/learn/350_checkaccess_test.go)，再对照[参考实现](../go/learn/350_checkaccess.go)。

## 把“谁可以做”放回调用里

把 `mode` 看成会话长久持有的权限，把 `answer` 看成本次有人回答的内容。依次送入四组值。手写一列“是否调用管理器”，再对照结果。

| 当前权限 | 本次回答 | 结果 | 是否调用管理器 |
| --- | --- | --- | --- |
| read-only | 还没有回答 | ask | 等待 |
| read-only | allowed-once | allowed | 是 |
| read-only | 还没有回答 | ask | 再等一次 |
| read-only | rejected | rejected | 否 |

先写提前返回。会话原本拥有 `danger-full-access` 时可以执行。其余情况都需要处理审批结果。不要把第二行的结果赋给 `mode`。否则第三行一开始就会通过，本次操作的同意就被扩大到了后续全部操作。

原版 DSH 的 [`approveEscalation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L105-L113) 放在动作分派之前。今天请求的是 `list_plugins`，仍然要经过这道判断。跟到 [`effectiveMode`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/escalation.ts#L210-L216)，确认它比较的是执行时的权限，再看 [`outcome`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/escalation.ts#L236-L262)。等待的人可能拒绝、取消，也可能根本没有渠道回答。三个分支都停下，但下一次应该给出的说明不同。

## 进阶实作　把一次性决定留在本次调用里

```sh
go run ./cmd/learn -deep 350
go test -overlay=./_deep350/overlay.json -v ./cmd/dsh -run '^TestDeep350'
```

在 `_deep350/sdk_plugin_tool.go` 重建 [`pluginDenial`](../go/cmd/dsh/sdk_plugin_tool.go)，用[进阶测试](../go/cmd/dsh/deep350_test.go)检查。

## 等待审批时为什么先放开锁

想象用户这时点击了拒绝。接收回答的协程要改写会话状态，正在等回答的协程却一直拿着同一把锁。两边都无法前进，结果就是一个永远等不到的答复。

先在 [Go 会话入口](../go/cmd/dsh/sdk_plugin_tool.go) 找 `pluginTool`，用笔圈出加锁和解锁的位置。读取权限之后就要放锁，等待回答期间，处理回答的那一端还要登记事件。再沿 `requestToolApproval` 找到调用编号如何配对。对照 [TS 的权限回调](../ts/sdk.ts) 与[拒绝结果](../ts/sdk-plugin-tool.ts)，把三种失败分别映射成 `SANDBOX_ESCALATION_` 开头的错误。

[共用实验](../tests/sdk-plugin-tool.mjs) 在只读、可写工作区两种模式，连续给出拒绝、一次允许、取消、渠道不可用、再次拒绝。观察这是五次独立请求。原版的理由包含序列化的参数。课程只保留经过检查的动作信息，另有一项测试故意送入多余路径，核对它没进入审批事件。

[349 一次安装从断线到重新启动](349-packagecounter.md) ← [全书目录](README.md) → [351 五行清单怎样分三次取完](351-pluginpage.md)
