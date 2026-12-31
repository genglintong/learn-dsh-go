# 18 工具执行到一半，怎样从历史分支

上一个回合里，模型先读了文件，再决定修改。现在从一半历史创建分支。如果在继承的记录里没见到编辑结果，能断言文件没被改过吗？

把这个问题换成“钱有没有转出去”，答案更容易想清楚。分支只知道自己继承了哪些事实，无法让外部世界倒回去。这就是本章要实现的边界。

## 1　把八条合成事件摆出来

打开 [fork.json](../tests/fixtures/fork.json)。这是刻意设计的**一批三个调用**，便于在一个切点同时看到不同状态。它与第 17 章分三轮逐个执行的轨迹不同。事件从 0 编号，`boundary=4` 表示第 4 号事件也要继承。

| seq | 事件 | 此刻尚待解释的动作 |
| --- | --- | --- |
| 0 | turn/start | 回合打开 |
| 1 | step/start | 步骤打开 |
| 2 | assistant/message | 提出 a 读、b 改、c 读 |
| 3 | tool/call a | 有 a 的开始记录 |
| 4 | tool/call b | 也有 b 的开始记录。**先遮住下面三行** |
| 5 | tool/result a | a 已有结果 |
| 6 | step/end | 步骤关闭 |
| 7 | turn/end | 回合关闭 |

只看 0–4。a、b 的结果都未知，c 尚未见到开始记录。现在拿开遮挡，a 的结果确实存在于父历史。你能把这个结果提前带给 4 号切点的分支吗？不能。否则同一前缀会因父会话后续进展而产生不一样的子历史。

## 2　先用 Go 命令观察补出来的尾巴

```sh
go run ./cmd/dsh fork-seed < ../tests/fixtures/fork.json
```

在输出里找 `inheritedEventCount`。它是 5。输出中从位置 5 开始的部分属于分支自己，父历史中同样序号的记录不会被复用。

```text
5   session/end-seed     标记继承边界
6   tool/result a        TOOL_OUTCOME_UNKNOWN   来源 [3]
7   tool/result b        TOOL_OUTCOME_UNKNOWN   来源 [4]
8   tool/result c        TOOL_NOT_STARTED       没有开始事件可引用
9   step/end
10  turn/end             reason.kind = forked
```

新的事件沿用切点时间 105，不引入当前墙上时钟。先补工具结果再关闭步骤，避免下次构造请求时留下悬空调用。两个错误码都只描述继承范围内的证据，尤其 `TOOL_NOT_STARTED` 不能保证父会话在切点后没有执行它。

## 3　实现一个只读的分支检查器

```sh
go run ./cmd/learn 18
go test -v ./_work -run '^Test18([^0-9]|$)'
```

`_work/18_fork.go` 已经调用 `harness.BuildForkSeed`，却没有报告缺失结果。先把解析错误交还上层。空数组没有第 0 个事件，显式指定这个边界应返回 `INVALID_BOUNDARY`。再按下面的顺序取出缺口。

```go
seed, err := harness.BuildForkSeed(input)
if err != nil {
    return nil, err
}
var missing []Missing
for _, e := range seed.Events[seed.Inherited:] {
    if e["type"] != "tool/result" {
        continue
    }
    data, _ := e["data"].(map[string]any)
    result, _ := data["message"].(map[string]any)
    failure, _ := data["error"].(map[string]string)
    id, _ := result["toolCallId"].(string)
    if id == "" || failure["code"] == "" {
        return nil, harness.Code("session_corrupt")
    }
    missing = append(missing, Missing{CallID: id, Code: failure["code"]})
}
return missing, nil
```

有两个容易忽略的 Go 细节。第一，`seed.Events[seed.Inherited:]` 直接排除了父历史里已有的真实结果。第二，这里读取的是 Go 构造器内存中的合成对象，`error` 按 `map[string]string` 创建。若换成把命令输出的 JSON 再解码到 `any`，嵌套对象的动态类型会变，建议给跨进程版本写专门的解码结构。

重跑 `go test -v ./_work -run '^Test18([^0-9]|$)'`。在切点 2、4、5、7 分别应报告 3、3、2、0 项。第 6 号已经关闭步骤，算法不会擅自改写已经关闭的部分。这里没有任何 `Dispatch` 或重试动作。

## 4　进阶，自己重建一次状态机

先合上参考实现，在纸上实现一份只支持一回合一步的 `observe`。需要一个按 ID 查找的 map 和一份保持提出顺序的列表。按下表逐个消费，最后再打开 [Go `forkTail.observe`](../go/harness/fork.go) 和 [TS `buildForkSeed`](../ts/fork.ts) 核查。

| 输入 | 状态转移 | 原版 DSH |
| --- | --- | --- |
| 指定切点 | 校验边界，只复制含端点的前缀 | [`_forkBoundary`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L1168-L1190) 与 [`buildForkSeed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/fork.ts#L21-L30) |
| assistant/message | 按内容块顺序登记待配对调用 | [`pendingCalls`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L116-L132) |
| tool/call | 为相应调用记下开始序号 | [`callSeq`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L131-L136) |
| tool/result | 只删除同回合、同步骤且确实追加到可见消息的配对项 | [`surfaceOp`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L136-L145) |
| 到达切点 | 为遗留调用产生有来源的错误结果 | [`results`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L154-L194) |
| 仍有开放步骤或回合 | 先收步骤，后收回合 | [`closers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L80-L97) |

再出一道题。a 已经完成，同一步里随后提出了另一个 ID 也叫 a 的请求。只存名字的旧列表会把新的 a 报告两次。Go 实现用每次请求的对象身份区分它们，TS 的 Map 在删除后重新插入会排到最后。[双端测试](../tests/contract.mjs) 中的 `chapter 10 fork seed` 专门留了这个反例。

## 进阶实作　用两种索引跟踪一次调用的身份

上面已经有了状态表。现在删除运行时观察事件的那部分逻辑，自己按表恢复。先画一条只含 `a` 的历史，再画 `a` 结束后又出现同名 `a` 的历史。

```sh
go run ./cmd/learn -deep 18
go test -overlay=./_deep18/overlay.json -v ./harness -run '^TestDeep18([^0-9]|$)'
```

编辑 `_deep18/fork.go` 的 `observe`。[本关测试](../go/harness/deep18_test.go) · [运行时原文件](../go/harness/fork.go)

`observe` 的起点接受所有事件，却什么也不记。第一次运行在切点 2 发现少了三项。故意让这个失败从 2 移到 3，再移到 5，最后消失。

1. **先建作用域。** 使用已有的 `eventNumber` 读 `turn` 和 `step`。开始回合时拒绝嵌套，开始步骤时确认回合匹配，建立新的 `pending`。关闭步骤还要保留回合，关闭回合才清空整份状态。
2. **再登记请求。** 在 `assistant/message` 的 `content` 数组里只找 `tool-call`。按出现顺序把指针放进 `order`，同时在 `pending[id]` 登记同一个指针。拒绝空 ID 和当前还未结算的重复 ID。为什么不能只遍历 Go map？它不保证迭代次序。
3. **区别未知和未见。** `tool/call` 只能为已有项补上 `started = &seq`，不能凭空登记新调用。零是合法的事件序号，没见过开始记录要用 `nil`。到这里切点 4 应当已经能过。
4. **结算要对证据。** `tool/result` 取 `message.source.callId`，还要匹配回合、步骤和 `appended`。满足才从 map 删除。原版 [`pendingCalls.delete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L136-L145) 同样检查追加方式和归属。课程额外拒绝仍未结算的重复调用 ID，这条防御规则不能外推给原版。

为什么 `order` 不跟着删除？找到 `BuildForkSeed` 的 `tail.pending[call.id] == call`。当第二个 `a` 出现时，老指针和新指针虽然有同一个 ID，只有后者仍占据 map。改成只检查 ID 是否存在，会把旧请求也补一次。用这种反例解释“身份”和“名字”的区别。

```sh
go run -overlay=./_deep18/overlay.json ./cmd/dsh fork-seed < ../tests/fixtures/fork.json
```

预期继承 5 项。工具结果依次为 a 未知、b 未知、c 未见开始。命令使用随书合成数据，避免向终端输出个人会话。

## 5　从种子到能续聊的会话

[原版对照测试](../tests/upstream-http.spec.ts) 在八事件样本上逐个切换 0–7，对原版 `buildForkSeed`、Go 命令和 TS 命令产生的完整事件数组做深比较。到这里为止还没有创建新会话。原版 [`fork`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L1149-L1166) 还会拿着种子、继承条数、工作目录和 `isSeeded` 创建独立的活会话。怎么证明新会话真的能接着用？

先在 `go` 目录运行下面一条。测试会临时构建 Go CLI，再由 Go 测试进程驱动它，限定会话目录，结束后清理。你可以换用 `./_work`，让自己的 `ReviewFork` 和第 15 章的 `Client` 一起参与。

```sh
go test -count=1 -v ./learn -run '^Test18NativeFork$'
```

打开 [Test18NativeFork](../go/learn/18_fork_test.go)，从 `converse` 往下走。下面这张图从中间分开。先遮住最后一行，预测结果。

```text
父   remember 7 → report 3 → 第一项 tool/call → 两个结果 → remember 9
                                       │
                                       └→ 子　补两个结果 → 闭合 → recall
                                                                    ↓
                                                            应当回答 7
```

第一步是找边界。测试从实际的 V4 记录里找第一项 `tool/call`。文件第一行是会话头，后面的事件才从 0 编号。如果把文件行号当成事件序号，就可能多继承一个真实结果。本机这个例子切在事件 18，继承 19 条。测试按类型查找位置，允许前面的配置事件发生变化。

第二步是准备一份可以单独读取的快照。[Go 的 `forkNative`](../go/cmd/dsh/sdk_native_fork.go) 只打开显式指定的本地目录，拿父会话的写锁，读取完整 V4 记录。`nativeForkSnapshot` 校验切点，保留原始前缀的字节，只对新增的尾部做编码。这里多出 5 条。先一个边界标记，再两个结果、一个步骤终点和一个回合终点。对照 [TS 的 `forkNative`](../ts/sdk-native-fork.ts)，检查它怎样避免把未继承的记录带进子会话。

第三步才发布。回到第 9 章的思路，在 [`materializeNativeLog`](../go/cmd/dsh/sdk_native_create.go) 找到新 ID、父工作目录、`isSeeded: true`，再找同目录临时文件和排他发布。上游 JSONL 的 [`persistBatch`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L328-L345) 在存储层完成持久化。两边交接的是 V4 格式，课程的离线命令要求父会话先释放写锁。原版 `SessionStore.fork` 可以直接读活会话的快照。

第四步重新开一个 SDK 进程，调用 `session/resume`，发送 `recall`。测试要求恢复后的工具调用数为 0，回答是 7，再按字节重读父文件。请自己写一个反例，去掉切点，改为继承全部历史。此时答案该变成 9，但父文件仍然不该变化。

## 6　把结果交给原版检验

运行 [双语言进程用例](../tests/contract.mjs) 时，Go 写出的分支会交给 TS 恢复，反方向也测。子会话接着记住 11，再次重启验证。普通 JSONL 和 Zstandard 日志都走相同的步骤。测试还会使两个进程同时争抢一个分支名，检查只有一个发布成功。

[官方发行包实验](../docs/original-dsh.md#复跑的方法) 更进一步。先用原版进程生成读图工具调用，再分别用 Go 和 TS 从工具开始处切开，交回原版进程续聊。回环服务检查下一笔请求里原有的工具调用、补出的错误结果、切点前的一句提示和新问题。切点后改过的数字不能出现。这里验证原版的实际读写路径，响应来自本机测试服务。

## 7　父会话还活着，默认该继承到哪里

假设刚完成一次查价，随后把工作目录从店铺 A 切到店铺 B。换目录会先产生一条事实，再给下一轮模型排一条通知。你想从上一轮结束处开一条旁支。应当继承哪一条？先在 `go` 目录运行实验。

```sh
go test -count=1 -v ./learn -run '^Test18Controller$'
go test -count=1 -v ./cmd/dsh -run '^TestControllerCut$'
```

第一条启动实际 Go 子进程，父会话始终保持打开。第二条只检查切点算法。把下表的最后两列遮住，给每行写一个“留”或“不留”。

| 本次序号 | 事件 | 默认控制器 | 显式指定 `atSeq=20` |
| --- | --- | --- | --- |
| 18 | `turn/end`，回合结束 | 留 | 留 |
| 19 | `workspace-root/change`，工作目录已经改变 | 留 | 留 |
| 20 | `agent/inbox/spliced`，下一轮要消费的消息 | 不留 | 留 |
| 接下来的位置 | 新补 `session/end-seed` | 子会话的 20 | 子会话的 21 |

这里有三条容易混淆的路径。

1. **底层会话库。** 原版 `SessionStore._forkBoundary` 省略边界时取最后一条。课程的离线 `fork` 用这个默认值。
2. **应用控制器。** 原版 [`latestCompletedPrefixBoundary`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L71-L85) 从最近一次 `turn/end` 往后看，直到新的 `turn/start`、追加的用户消息或收件箱变化。没有任何回合结束时，默认请求得不到可用切点。显式给出合法序号则可以截取开放步骤。
3. **官方 SDK。** `sdk-minimal` 没有开放这个控制器方法。课程把实验放在独立的 `--profile lesson-controller` 下，向原来的 SDK 发送 `session/fork` 仍应得到未知方法。见[请求、响应和限制](../docs/protocol.md#在活会话里选择控制器切点)。

打开 [Go 的 controllerCut](../go/cmd/dsh/sdk_controller_fork.go)，只跟两个变量。`last` 是当前最后一个可选位置，`frozen` 表示后面的事实已经属于下一轮。看到 `turn/end` 时重设两者，看到新一轮起点时冻结，遇到目录变化时只在未冻结且已有终点的情况下更新 `last`。试着删掉收件箱这一项，预测哪条断言先失败，再从 [TS 的 controllerCut](../ts/sdk-native-fork.ts) 倒着读一次。两段循环方向不同，结果应一致。

现在看快照从哪里来。原版 [`observeSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L251-L282) 交给控制器一个可释放的观察对象。Go 在追加时用的同一把锁内，按已提交的文件长度做定位读取，不改变写入游标。TS 等待已有写入，再读取固定长度的前缀。两端把种子发布到新 ID。原版 [`parentSource`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/commands.ts#L294-L313) 还要装配模型与工作区。普通分支不带父身份，传 `origin: "side"` 时才把来源会话写进头部。

[三端对照](../tests/upstream-controller.spec.ts) 调用固定提交的控制器，替换会话观察、工作区和 Agent 创建服务，保留真实的切点和修补逻辑。两套 CLI 的种子逐项与它比较。另有[双向进程测试](../tests/contract.mjs)暂停父回合的模型响应，让另一端先打开子会话并发出新请求。如果实现一直等父回合结束才能分支，这个测试就走不下去。

最后用自己的话解释三个限制。课程控制器只接收本进程已打开的 V4 会话，分支落盘后由调用方显式恢复。它不复制子代理树，也不会回退真实文件和外部订单。

## 进入下一章前

不看目录，试着对同一件事讲三遍。先向刚入门的人解释“为什么一个问题要问两次模型”。再向 Go 同事解释“为什么一个工具先返回，结果却要等另一个工具”。最后向维护线上服务的人解释“为什么分支切点里没看到写入结果，也不能马上重试”。

选其中一道，给自己的 `_work` 增加一个会失败的测试，再改实现让它通过。用 `go test ./_work` 验收，带着具体问题去读 [原版源码索引](../docs/sources.md)、[逐项差异](../docs/parity.md) 与 [SDK 进阶实验](../docs/labs/sdk-parity.md)。到这里，你手里既有能运行的 Go 程序，也有检验下一个设计判断的办法。

[失败用例](../go/learn/18_fork_test.go) · [Go 参考实现](../go/learn/18_fork.go)

---

[17 让 Agent 修复一个 Go 函数](17-repair.md) ← [全书目录](README.md) → [19 子任务还没启动完，名字归谁](19-spawn.md)
