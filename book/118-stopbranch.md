# 118 父任务退出后谁还能叫停孙任务

## 停止信号和结束通知走不同的方向

回到[第 25 章](25-interrupt.md)。价格助手把算术交给 math，自己先结束了。现在根任务要取消这次计算。谁可以发中断？谁会收到最终答复？两次查询使用不同的关系。

在 `go` 目录运行

```sh
go run ./cmd/learn 118
go test -v ./_work -run '^Test118'
```

在 `_work/118_stopbranch.go` 补全 `MayStop`。先读[用例](../go/learn/118_stopbranch_test.go)，再对照[参考实现](../go/learn/118_stopbranch.go)。

## 先写一个会误伤的版本

试着用 `strings.HasPrefix(target, caller)`。对 `price/math` 正确，对 `price2/math` 也返回真。后者的直接父级是 price2。在调用者末尾补上一个斜线，再单独处理根、自身和空目标。参数必须来自同一棵已核验的树，路径判断本身没有赋予外部字符串任何权限。

## 把执行顺序固定住

在仓库根目录运行 `node --test --test-name-pattern='SDK nested .* interrupts a running' tests/contract.mjs`。打开[回环模型](../tests/sdk-nested.mjs)找到 `entered` 和 `closed` 两个信号。

1. 故意让 math 的 HTTP 响应保持打开。等它已经到达服务器且 price 发出结束事件，再查清单。此时只占一个名额。
2. 根发送 `interrupt_agent`。工具先回执，随后服务端观察到未正常结束的连接关闭。返回成功只说明停止请求已处理。
3. 等全树静止，核对 math 的结束事件仍指向 price。根没有收到一条冒充直属孩子的 math 总结，price 也没有为了收通知再次启动。

## 对照原版 DSH 的授权与归属

[`parentAgentPath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/names.ts#L54-L57) 只找直接父级。[`interrupt`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L216-L249) 从当前实例和目标的祖先编号验证权限，目标已经离线时可以直接返回。[`notifySettlement`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1324-L1340) 则只找最后一位祖先，父级不在线就停止投递。根订阅的生命周期事件与发给模型的消息是两种通道。

[Go 控制入口](../go/cmd/dsh/sdk_control.go)与 [TS 调用处](../ts/sdk.ts)先定位这棵树的目标，再检查可寻址成员的路径关系。[Go 的收尾](../go/cmd/dsh/sdk_spawn.go)通过持久父编号决定发给谁。课程没有实现原版的远程用户中断授权。

## 进阶实作　准确划出调用者能停止的范围

```sh
go run ./cmd/learn -deep 118
go test -overlay=./_deep118/overlay.json -v ./internal/agenttree -run '^TestDeep118'
```

在 `_deep118/tree.go` 重建 [`Descendant`](../go/internal/agenttree/tree.go)，用[进阶测试](../go/internal/agenttree/deep118_test.go)检查。

再让题目中的调用者改成 tax，保持目标不变。即使两个成员都能在清单里看到对方，同级也没有替对方取消工作的权限。

[117 重启以后怎样按顺序列出整棵树](117-preorder.md) ← [全书目录](README.md) → [119 一份分支日志为何有两份身份](119-forkowner.md)
