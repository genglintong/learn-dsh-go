# 24 追问 price 时，怎样接回它的上一轮

第一次请 `price` 报价，得到未含税的数。程序退出，第二次你只说“把税也算上”。如果模型反问“哪件商品”，某一层可能把追问送成了一次新委派。

先约定验收方式。第二次启动必须复用同一个子会话 ID，子模型既看得到旧商品和旧报价，又只收到一次新要求。父会话自己的两句指令不能混进去。即使回答看上去正确，也要拿到这四项证据。

## 1　收件人不是文件名

在 `go` 目录运行。先看为什么一个看起来很顺手的实现会失败。

```sh
go run ./cmd/learn 24
go test -v ./_work -run '^Test24Resume$'
go test -v ./_work -run '^Test24([^0-9]|$)'
```

`_work/24_followup.go` 一找到 `price` 就返回 `p1`。结果 ID 是对的，`Resume` 却是 `false`，读盘次数为 0。[测试](../go/learn/24_followup_test.go)先清空了 `Live`。重启后没有 goroutine 能接收这封消息了。

用上一章之前的 [Roster](22-roster.md) 做一个很小的路由器。`read` 由调用方提供，传给它的值只能来自当前树持有的目录。把查找的起点改成下面这样。

```go
if address == "lead" { return DeliveryPlan{}, ErrNoAuthority }
for _, member := range r.Catalog {
    if member.Name != address && member.ID != address { continue }
    if member.ID == "" || member.ID == r.RootID {
        return DeliveryPlan{}, ErrNoAuthority
    }
    // 在这里处理已经找到的成员
}
return DeliveryPlan{}, ErrNoMember
```

原版 DSH 的 [`resolveName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/index.ts#L349-L360) 先处理根的别名，再在这棵树内解析名字。找不到的多段路径是名字错误，单个词还可能是一个会话 ID。接着才由 [`sendMessage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L588-L604) 检查能否交付。这里先练根向孩子发送，完整的 Go [deliverMessageLocked](../go/cmd/dsh/sdk_message.go) 还会核对发送者的存活实例，允许孩子给根和同树其他成员发消息。

## 2　同一个名字，有三种时机

| 观察到的状态 | 要做的事 | 做错了会怎样 |
| --- | --- | --- |
| 孩子的回合正在运行 | 把消息放进它的下一步 | 再开一个会话会丢失刚查得的上下文 |
| 它刚停下来，还握着写锁 | 保留执行者的所有权，等待交接后重新判断 | 立即打开可能撞锁，持根锁等待会妨碍清理 |
| 它已经退出 | 检查名额，打开对应的旧档并校验 | 仅凭同名就打开可能读到另一次创建的会话 |

先在注释处接上前两个分支，想想 `if r.Live[member.ID]` 会遗漏表中哪一行。

```go
if _, exists := r.Live[member.ID]; exists {
    return DeliveryPlan{ID: member.ID}, nil
}
if len(r.Live) >= r.Limit {
    return DeliveryPlan{}, ErrNoSeat
}
```

单跑 `Test24Live` 和 `Test24NoGuess`。测试中的 `read` 被调用一次就失败。它们要求在查磁盘之前，先判断谁已经占有写锁、有没有名额。基础练习只告诉外层“已有执行者负责”，真实服务遇到正在退出的实例会释放根锁，等 `settled` 关闭后再查一次。

原版 [`deliverToMember`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1370-L1396) 为同一收件人串行处理恢复，[`agent.steer`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L824-L837) 让正在工作的目标从下一步拿到消息。Go 当前通过根锁协调同树成员，同时打开不同孩子也会串行。TS 的 [sendMessage](../ts/sdk.ts) 也在进入异步读取前协调发送者和收件人。三者都要避免两次并发追问各自启动一个写入者。

## 3　证明打开的是当初创建的那个孩子

把目录当成父亲保留的存根，把旧档当成孩子自己的说明。只看其中一方都不够。

```text
父目录    ID=p1   名字=price   创建时刻=9
子文件头  ID=p1   父级=desk    创建时刻=9
子描述    mode=continuable     provider=spawn
```

把子文件头的创建时刻改为 10。阅读器里的“换过旧档”演示了这一步。即使 ID 和名字都没变，也必须停止，不得用下一条消息去修复那份不相干的文件。

```go
saved, err := read(member.ID)
if err != nil || saved.ID != member.ID || saved.Parent != r.RootID ||
    saved.CreatedAt != member.CreatedAt ||
    saved.Mode != "continuable" || saved.Provider != "spawn" {
    return DeliveryPlan{}, ErrNoMember
}
return DeliveryPlan{ID: member.ID, Resume: true}, nil
```

原版 [`restoreTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L1421-L1453) 只折叠本会话自己的描述，拒绝不可继续的来源。[`resolveCreationAncestry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/manager.ts#L606-L638) 从创建边向上找父级，核对父目录并识别环。课程的 [V4 文件头解析](../go/cmd/dsh/sdk_native_timeline.go) 限定直接父级、创建时刻、深度、来源等条件。这一小步先只处理本地 `spawn`。第 5 节会用已有历史打破“首条事件必是描述”的假设。

```sh
go test -v -count=1 ./_work -run '^Test24([^0-9]|$)'
```

`Test24Resume` 应输出“price → p1，打开旧档 true”。再运行 `Test24ChangedGeneration`，逐一观察换父级、改 ID、改创建时间、改模式和改提供者。若你只检查了文件能否解析，五种反例都有机会穿过去。[基础参考实现](../go/learn/24_followup.go)

## 进阶实作　把验证放在修复旧日志之前

```sh
go run ./cmd/learn -deep 24
go test -overlay=./_deep24/overlay.json -v ./cmd/dsh -run '^TestDeep24([^0-9]|$)'
```

[进阶练习](../go/cmd/dsh/deep24_test.go)分两层。`TestDeep24Parent` 验证文件头并证明公共的根恢复入口不能拿孩子的 ID 直接打开。`TestDeep24Descriptor` 给你一条类型正确、内容错误的记录。这就是 `_deep24/sdk_message.go` 里只判断 `Event.Type` 的起点能漏掉的情况。

1. 确认首条记录存在且为 `subagent/descriptor`。不能向后搜索到一条看起来合适的就接受。
2. 用 `json.Unmarshal` 解码到只含 `Version int`、`Mode, Provider, Label string` 的局部结构。文件头是 V4，这里的描述版本却是 **3**。核对版本、模式、提供者和父目录给定的标签。
3. 在 [restore](../go/cmd/dsh/sdk_recover.go) 找到调用处，确认校验在任何尾部修复之前。再回 [reopenChildLocked](../go/cmd/dsh/sdk_message.go) 顺着失败路径检查文件是否关闭。只有启动成功才把写锁交给新的执行者。

## 4　怎么知道恢复的上下文是对的

打开[跨进程测试](../tests/contract.mjs)，查找 `reopens only the named child`。第一次由一个实现写盘并关服，第二次由另一个实现接手。逐项看它检查了什么。

| 证据 | 第一次 | 第二次 |
| --- | --- | --- |
| 身份 | 登记名字，记录创建及模型选择 | 同一个 ID 又收到 `subagent.started`，不再登记 |
| 时间线 | 第 1 回合结束 | 新的消息序号在旧终点之后，第 2 回合开始 |
| 子模型请求 | `remember-item` 得到 `old-price` | 旧问题、旧答案和 `include-tax` 各一次，父级指令不出现 |
| 父级收取 | 未含税的结果 | 收到新的 `new-price` |

这也给第 21 章的观察器划出边界。观察一次新委派时，ID 能联结启动与结束。连续追问同一 ID 时，要把**每次重新激活**分别记账，不能把第二次启动当成重复帧。下一章用两个有先后关系的等待点展示如何取证。

再看一处容易误会的细节。孩子显式给父级发送进展后，紧接着结束。原版 [`omitClosingText`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/continuation-messages.ts#L143-L171) 会让父级的结算通知省去重复的末条文本。SDK 的 `subagent.finished` 仍可带上最后回答。Go 在孩子接受下一条输入或发起另一项工具调用时清除这个省略标记。用 `reports once to lead` 这条契约分别查看模型和 SDK 看到的两个出口。

## 5　让两个孩子分别复核同一份报价

假设第一回合用户说“单价七元”，第二回合才说“数量三件”。你在第二回合同时请两个人复核。给 `subagent` 的任务必须写清单价和数量。给 `subagent_fork` 的任务能省掉哪一个？它能读到七元。它看不到正在进行的第二回合，三件还得写在任务里。

先关掉对答案的猜测，去看实际请求。在仓库根目录执行，使用固定回复，不连接外部模型。

```sh
npm run build
node --test --test-name-pattern='SDK child fork Go (inherits|starts|preserves)' tests/contract.mjs
cd go
go test -count=1 -v ./cmd/dsh -run '^TestChildFork'
```

### 第一步　先找一个切错就能看出来的例子

[三方实验](../tests/sdk-child-fork.mjs)用四个不同的短文本标记前后关系。`prior-request` 和 `prior-response` 是完整的一问一答，`current-turn` 是刚收到的要求，`fork-task` 才是发给孩子的工作。

| 模型实际收到哪一项 | 上一问和答 | 这一轮的要求 | 分给自己的任务 |
| --- | --- | --- | --- |
| 独立创建 | 无 | 无 | 有 |
| 首轮直接 fork | 无 | 无 | 有 |
| 已经完成一轮再 fork | 有，恰好一次 | 无 | 有 |

原版 DSH 的 [`completedTurnPrefix`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent-fork-in-process/src/index.ts#L46-L53) 从事件尾部找最后一条 `turn/end`，取到它为止。[`prepareContinuable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent-fork-in-process/src/index.ts#L60-L78) 在长度为零时省略种子。这里按回合结束事件划界，不根据最后一条回答猜测成功与否。一轮可能还有后续工具。只复制请求不复制对应结果，下一次发模型时就会留下半对工具消息。

### 第二步　把“到此为止”翻译成 Go

跟进 [prepareChildLocked](../go/cmd/dsh/sdk_child_fork.go)。父级握有追加锁，所以直接调用 `committedForkSourceLocked`。若再走一遍外面会加锁的函数，Go 的同一把互斥锁会让本次调用一直等自己释放。接下来只读已经提交的长度，分离文件头，按物理行检查序号。保留原始字节，避免大整数和旧事件在反序列化时被改写。

试着在 [TestChildForkCut](../go/cmd/dsh/sdk_child_fork_test.go) 中画出第 0、2 行的两个回合终点。第 3 行改标题，第 4 行开始新一轮。把 `end` 更新移到条件外面，测试会发现多复制了两行。恢复条件后，孩子拿到第 0 至 2 行。这个测试还把一个超过浮点精确表示范围的整数放进旧事件，检查内容逐字节保留。

### 第三步　分清写盘和通知的起点

| 子档序号 | 磁盘写下什么 | 新订阅者收到什么 |
| --- | --- | --- |
| 0–2 | 上例继承的三条记录 | 无 |
| 3 | `session/end-seed`，标明继承结束 | 无 |
| 4 | 孩子自己的 `subagent/descriptor` | 第一条孩子事件 |
| 5 及以后 | 模型选择、委派设置和任务 | 按次序接收新事件 |

[启动代码](../go/cmd/dsh/sdk_spawn.go)只发布孩子拥有的事件。模型读历史时还会读到父级原来的身份。因此 [enterFork](../go/cmd/dsh/sdk_child_fork.go) 清掉父任务的排队输入、目录名单和权限状态，标记身份需要刷新。即使路径相同，[目录上下文](../go/cmd/dsh/sdk_directory.go)也会再写一份说明，告诉模型当前的名字。比较 [TS 独立实现](../ts/sdk-child-fork.ts) 和 [恢复投影](../ts/sdk-recover.ts) 的相同边界。

### 第四步　关掉进程，再发一条消息

回到仓库根目录，按[原版复跑步骤](../docs/original-dsh.md#在线分支的三方实验)运行。找名字里有 `Go → Original` 的那项。Go 关服后，原版从父档找到同一个孩子。检查孩子的 `turn/start` 依次为 1、2、3，任务和第一次回答各出现一次。若每次追问都重新复制父档，计数就错了。若仍只检查第 0 行，孩子根本打不开。

这个例子先覆盖一层本地委派。[第 119 章](119-forkowner.md)处理父级自己也带有子任务身份的情况。要把任务分给没有权限接触旧材料的人，应选独立创建并只传必要信息。fork 会把先前完整回合中的工具结果也交给孩子。

[23 等待下一步](23-wake.md) ← [全书目录](README.md) → [25 只停下 price，为什么 stock 还要继续](25-interrupt.md)
