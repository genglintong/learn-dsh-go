# 店铺刚换了工具，打印机到底收到了几次请求

从[第 426 章](../../book/426-listingid.md)开始。沿用上一个店铺实验里的同一个问题，**一个工具调用何时还能发生副作用**。这次把静态禁用换成运行中的目录更新。先跑前四步，只有 Go 也能做完。

## 1　让打印机自己计数

所有命令都从仓库根目录运行。下面这条命令在内存里接了一家店铺，工具名为 `mcp__shop__label`。打印服务在收到一条 `tools/call` 时才分配一个序号。

```sh
(cd go && go test -v -count=1 ./internal/mcp -run '^TestShopListingBoundary$')
```

先把第二、三行的结果遮住。假设你是准备点“一次允许”的人，写下你认为第一次请求会得到的标签编号。再和每行最后两个数字比对。

| 换表的时点 | 策略检查次数 | 第一次回执 | 首次请求结束时已打印 | 新请求拿到 |
| --- | --- | --- | --- | --- |
| 没有换表 | 1 | `label #1` | 1 | `label #2` |
| 模型回复之前 | 1 | `UNKNOWN_TOOL` | 0 | `label #1` |
| 等待审批期间 | 1 | `UNKNOWN_TOOL` | 0 | `label #1` |
| 模型回复前换表，策略也拒绝 | 1 | `HOOK_DENIED` | 0 | `label #1` |
| 打印机已经接单 | 1 | `label #1` | 1 | `label #2` |

[Go 实验](../../go/internal/mcp/listing_lab_test.go)用真实的 `Host.Tools`、`Registry.RunSubcalls`、策略回调和 MCP 结果解析。这里的网络、模型和人工等待由可控的函数替身代替。策略次数包含程序性检查，并不表示弹出过一个界面。第五步再接独立的 MCP 进程、SDK、模型回环和审批请求。

## 2　只移动一次换表

用下列两条命令比较同一份目录。两次测试都只有一个会话发起打印、一个固定连接、同一个名字和同一份参数声明。

```sh
(cd go && go test -v -count=1 ./internal/mcp -run '^TestShopListingBoundary$/^等待审批时$')
(cd go && go test -v -count=1 ./internal/mcp -run '^TestShopListingBoundary$/^调用发出后$')
```

| 时刻 | 审批中换表 | 发送后换表 |
| --- | --- | --- |
| 发出请求 | 捕获 A | 捕获 A |
| 工具准备 | 确认 A 仍有效 | 确认 A 仍有效 |
| 等待策略 | 店铺发布 B | 仍然是 A |
| 执行入口 | 比较失败，返回错误 | 比较成功，发送一次 |
| 打印机接单 | 没有收到请求 | 分配 1 号，店铺发布 B |
| 结果 | 未发送 | 按 A 的规则结算 |

在 [`server.tool`](../../go/internal/mcp/host.go) 给 `Current` 下断点。`s.active` 和 `g` 指向同一个对象吗？再看 [`Registry.prepare`](../../go/harness/tools.go) 中进入 `run` 的那一步。最后在 `labelPrinter.exchange` 检查计数器。改变发生的时刻，决定了这个断点是否会被命中。

`Current` 在读锁下检查店铺当前代和会话选择。锁在返回检查结果时释放。实验将进入工具体作为分界点。程序没有跨外部网络调用一直持有锁，远端服务同样需要自己管理撤销、幂等和重复提交。

## 3　分清下架和暂时掉线

```sh
(cd go && go test -v -count=1 ./internal/mcp -run '^TestDeep(426|427|430)')
```

[第 427 章](../../book/427-loadmemory.md)把完整发布、连接撤回、加载选择拆开。临时断线期间看不到工具，原来加载过哪些名字还留着。发布一份成功读取的新目录且真的没有 `lookup`，才会从每个 Agent 的已选清单删除它。重新上架后要主动加载。确认这一步时要比较 `Loaded` 和 `Already loaded`，只看最终能不能查价会漏掉区别。

## 4　为什么同样找不到工具，策略可能运行也可能跳过

```sh
(cd go && go test -v -count=1 ./harness -run '^TestDeep(428|429|431|432)')
```

把 `read` 放进程序工具的绑定表，模型只能直接调用 `run_code`。再虚构工具 `not_registered`。给这两个名字应用同一个拒绝策略。

| 直接点名 | 经过策略 | 观察结果 |
| --- | --- | --- |
| 只供程序内部使用的 `read` | 否 | `UNKNOWN_TOOL`，并提示能直接调用 `run_code` |
| 完全陌生的名字 | 是 | `HOOK_DENIED` |
| 普通已失效的远端工具，策略允许 | 是 | `UNKNOWN_TOOL`，提示里没有额外的入口列表 |

阅读[原版的 21 个对照点](../../book/reading.md#四十九工具换了旧请求怎么办)。先到 `execute` 看根目录的 `reject`，再到 `createExecution` 看 `visible` 和 `refusal`，最后读 `capturedDefinition`。审批放行不会为旧请求增加新的定义。

## 5　让两个会话共用一个真正的 MCP 进程

先按[来源索引](../sources.md#工具目录更新与调用时点)接好原版发行包和命令 Hook。只有本仓库时也可以运行下面的命令，默认只验证 Go 与 TS。测试使用本机回环服务和合成数据。

```sh
npm run build
node --test --test-name-pattern='checks the exact offered definition|forgets a withdrawn on-demand name|finishes a body already dispatched|lets pre-execution policy deny|refuses program-only bindings|declares only run_code with tool bindings' tests/contract.mjs
```

1. [模型等待](../../tests/sdk-mcp.mjs)中，第一个会话的模型答复暂时挂起。第二个会话触发 `tools/list_changed`。必须从真实模型请求看到旧工具消失、同名标签工具的结构仍相同，才放开第一个答复。第三个调用发往另一家店，必须仍能算出 `amount=21`。
2. 审批实验等到 SDK 发出 `approval/request`，才让观察者换表。确认换表后回复 `allowed-once`，检查旧工具没有打印。再用新请求打印，回执应为 `label #1`。
3. [店铺进程](../../examples/mcp-server.mjs)的 `hold-label` 分支在收到第一次调用之后才通知换表。它把答复暂存起来，直到新的标签调用到达才交付。两个请求应该分别拿到第 1 号和第 2 号。
4. [程序工具对照](../../tests/sdk-ptc.mjs)检查回执文本、策略次数和程序内部调用事件。普通未知名字与被根目录拒绝的程序绑定会进入不同路径。

进阶练习改动请放在各章的 `_deepNNN` 目录。所有用例都应从函数入口、调用次数和实际结果三处取证。本组覆盖 MCP 工具和已有的程序入口。更换任意 Cordis 根目录、第三方插件的自定义作用域及远端服务撤权仍在本次验证范围外。
