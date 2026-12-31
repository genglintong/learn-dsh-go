# 双语言验收与扩展练习

[本单元与原版 DSH 的逐步对照](../original-dsh.md#10-合起链路把未知留在证据里)

第 090 课完成了课程的 stdio 路由。这一单元给合成目录加一个标签插件 `catalog_label`，再用真实进程把它接到权限、会话和 RPC 上。最终实验由 Go 写入一笔记忆，TS 通过 RPC 执行标签通知并回忆，再让 Go 读取 TS 提交的记录。

## 实验与起点

在仓库根创建练习目录。实现和黑盒证据分别在 [Go 扩展](../../go/harness/extensions.go)、[TS 扩展](../../ts/extensions.ts) 与 [共享契约](../../tests/course-contract.mjs)。

```sh
git worktree add --detach ../dsh-practice-label lesson-07-start
cd ../dsh-practice-label
npm ci
npm run lesson -- 07
```

这一步有两项失败。未启用插件时 `label 3` 实际返回 `echo: label 3`，目标是执行期得到 `unknown_tool`。在回环 HTTP 测试里，启用后的模型请求仍缺少 `catalog_label`。做完 096 后继续跑同一命令，确认两项均通过。对照 main 时直接在课程根目录运行 `npm run lesson -- 07`。

本单元的命令都从已经构建的目录运行。

```sh
unset DSH_STORE DSH_SESSION DSH_PROVIDER DSH_PROFILE DSH_EXTENSIONS DSH_MAX_ROUNDS
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node ./dist/ts/cli.js "$@"; }
```

## 091 从错误的外观定位产生位置

从同一个终端发出坏参数、无法结束的回合和语法损坏的 RPC。它们分别停在工具校验、回合控制、传输解析三个位置。只有分清每层拥有的状态，才能断言进程、回合或工具究竟哪一步失败。

**动手**　依次执行 `go_dsh run 'total bad'`、`DSH_MAX_ROUNDS=2 ts_dsh run loop`、`printf 'malformed\n' | go_dsh rpc`。每条命令后立即用 `echo $?` 检查状态，并区分 stdout 与 stderr。

**验收**　第一条 exit 0，`tool.result.code` 为 `invalid_arguments`，模型收到相同文本作为工具结果后完成回合。第二条 exit 1，stderr 为 `round_limit`，没有 JSON 结果。第三条 exit 0，stdout 有一条 `id:null`、`error.code:-32700` 的响应，App 未收到 turn。

**对照原版 DSH**　[`turnEnds`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L384-L411) 将失败归入结构化终止原因。课程要结合宿主返回码与审计记录，才能区分同一份空输出背后的原因。 [Go 主线 10](../../book/10-audit.md)

**排查**　分别记录进程退出码、RPC 错误和工具结果。只看退出码会把处理过的工具错误和无错误的回答混在一起。

## 092 给共享测试一个相关性断言

工具名和文本正确仍可能把结果回填给错误的调用。把断言落到 `callId`，让两个子进程用一个场景验证请求与结果是否一致。这条用例放在现有 `chapter 02 tool calls preserve order` 测试体内，沿用 `run` 会执行双端并比较输出的入口。

**动手**　在该测试体末尾补下面三条断言。运行 `npm run lesson -- 02`，在自己的练习分支把期望 ID 临时写成 `call-2`，再跑一次，随后恢复正确断言。

```js
const one = run('total 1');
assert.equal(one.text, 'total:7');
assert.deepEqual(
  one.events.filter(event => event.tool === 'catalog_total').map(event => event.callId),
  ['call-1', 'call-1'],
);
```

**验收**　正确期望通过，故意写错 ID 时在事件相关性断言失败。模型文本那条断言仍然成立，这说明回归可以抓住只影响工具关联的错误。

**对照原版 DSH**　[`toolCallId`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L511-L520) 同时验证次数和第二次请求中的关联。只检查最后一句 done 会放过结果配错 ID 的问题。 [Go 主线 08](../../book/08-trace.md)

**排查**　保留最终文本，只改断言中的 ID。若测试仍绿，先确认改动所在的测试文件确实被当前命令加载。

## 093 写出插件状态能从外部观察的断言

一个标签请求有四种可辨认的结果。插件关闭时，脚本已经能发出 tool call，registry 找不到定义。插件启用后，合法参数执行。非法参数被工具校验拦住。profile 拒绝发生在已注册的工具执行之前。

**动手**　在起点打开 `chapter 07 installs an opt-in tool plugin`，读出下面四个预期。用 `npm run lesson -- 07` 观察第一个失败位置，再用两端 CLI 分别运行四组命令，核对当前缺少哪一步。

| 输入和配置 | 最终 `text` | 第 4 个事件的 `code` |
| --- | --- | --- |
| `label 3`、默认配置 | `unknown_tool` | `unknown_tool` |
| `label 3`、启用 `catalog-label` | `label:3` | 字段省略 |
| `label 0`、启用 `catalog-label` | `invalid_arguments` | `invalid_arguments` |
| `label 3`、启用插件及 `status-only` | `tool_denied` | `tool_denied` |

**验收**　起点第一个断言实际看到 `echo: label 3`。做完 094–096 后，四次请求都 exit 0，都有 `tool.result` 和 `turn.completed`。错误写进工具结果时，仍可由模型生成答复。

**对照原版 DSH**　原版 [`execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L498-L506) 的 echo 把输入变成可断言的工具输出。课程标签插件改变业务数据，保留可从外部核查的调用链。 [Go 主线 03](../../book/03-call.md)

**排查**　四组输入一次只变一个配置。未安装时得到 echo，先检查脚本是否发起了调用，再检查扩展注册。

## 094 把插件装配在启动边界

插件名 `catalog-label` 由启动配置解释。工具名 `catalog_label` 作为 schema 和 dispatch 键。两端统一使用 `numberTool` 参数校验，`id` 必须是 1–100 的整数。先扩展 registry 构造参数，再把定义从 `boot` 注入。loop 继续消费同一套 registry。

**动手**　在 Go `ConfiguredTools` 按逗号拆配置，下面片段放在对应 `switch` 分支。`boot` 根据其返回值调用 `NewRegistry(profile, extensions...)`，并传播装配错误。

```go
case "catalog-label":
    tools = append(tools, numberTool("catalog_label", "Label a catalog ID", "id",
        func(id int) string { return "label:" + strconv.Itoa(id) }))
```

TS 在 `configuredTools` 拆配置后返回定义，`boot` 把集合交给 `new Registry(profile, configuredTools(config))`。

```ts
if (name === 'catalog-label') {
  return numberTool('catalog_label', 'Label a catalog ID', 'id', id => 'label:' + id);
}
```

**验收**　重建后用 `DSH_EXTENSIONS=catalog-label,catalog-label` 启动两端处理 `hello`，都退出 1，stderr 为 `duplicate_tool`。把配置改成 `typo` 得到 `invalid_config`。两个错误都在首个模型请求之前。

**对照原版 DSH**　[`register`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L166-L184) 返回随插件生命周期清理的注册效果。课程在启动时装配列表，注册后的卸载不属于同一实验。 [Go 主线 05](../../book/05-policy.md)

**排查**　重复配置在第一次请求时才报错，说明启动阶段没有完成去重。用不触发标签的 hello 隔离注册与执行。

## 095 让脚本模型发出标签请求

脚本模型需要能请求一个尚未注册的工具，才能走完关闭插件时的反例。将 `label <id>` 和现有 `total` 一起解析，再单独打包 `{"id":3}`。执行层仍负责判断当前是否装配、授权以及参数范围。

**动手**　在 Go `Scripted.Complete` 的数值解析分支接上 `label`。先把 `action == "label"` 加进解析条件，沿用解析后的 `quantity`。

```go
if action == "label" {
    params, _ := json.Marshal(map[string]any{"id": quantity})
    return assistantCalls(toolCall("call-1", "catalog_label", string(params))), nil
}
```

在 TS `scripted.complete` 的 prompt 正则添加 `label` 后，在已有 `match` 分支中同样包装。

```ts
if (match[1] === 'label') {
  return assistantCalls(toolCall('call-1', 'catalog_label', JSON.stringify({ id: quantity })));
}
```

**验收**　重建后在两端运行 `DSH_EXTENSIONS=catalog-label go_dsh run 'label 3'` 和 `DSH_EXTENSIONS=catalog-label go_dsh run 'label 0'`，用 `ts_dsh` 重复。事件 3、4 的关联 ID 都是 `call-1`。合法输入的工具文本和最终文本均为 `label:3`。数字 0 的工具文本与错误代码均为 `invalid_arguments`。

**对照原版 DSH**　[`toolCallResponse`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/tests/loop.spec.ts#L492-L506) 用模拟模型明确发出请求。只有注册没有请求时，工具执行路径完全没被触及。 [Go 主线 04](../../book/04-loop.md)

**排查**　标签结果和总价结果混淆时，先看调用名和参数键。标签消费 id，总价消费 quantity。

## 096 分开验证 schema 和 dispatch

`status-only` 在模型请求里应仅曝露 `catalog_status`，也要拒绝模型仍然发出的标签调用。只看脚本回填无法证明 schema 已正确过滤。只截获 HTTP 请求也无法证明进程会拒绝未授权的 tool call。

**动手**　两端分别运行 `DSH_PROFILE=status-only DSH_EXTENSIONS=catalog-label go_dsh run 'label 3'` 和对应的 TS 命令。然后运行 `npm run lesson -- 07`，在回环用例中打开 `requests.at(-1).body.tools` 的两个断言。

**验收**　脚本路径接到 `tool_denied`。本地 HTTP 夹具在默认 profile 看到 `catalog_status, catalog_total, catalog_label`，在 `status-only` 仅看到 `catalog_status`。两个运行时都按同一份工具能力表曝光与执行，两项阶段契约通过。

**对照原版 DSH**　对读 [`projectToolSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/schema.ts#L644-L649) 与 [`tool.execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L333-L352)。能在目录中看到插件和真正进入插件函数需要两份证据。 [Go 主线 05](../../book/05-policy.md)

**排查**　能看到 schema 却得到 unknown_tool 时，核对枚举定义与执行查表是否来自同一份注册表。

## 097 把插件结果交给另一个进程读取

前面已经验证启动、执行和参数错误。现在把它们接到持久化路径。Go 的第一次提交提供 recall 的历史，TS 的通知追加标签结果。下一条有 ID 的 RPC 只有在前一条处理结束后才会执行。

**动手**　用一个全新目录跑下面的接力。RPC 的前一条是合法通知，省略 `id`。这些命令只写合成目录数据。

```sh
dsh_capstone_store="$(mktemp -d)"
DSH_STORE="$dsh_capstone_store" go_dsh run 'remember 合成批次'
printf '%s\n' \
  '{"jsonrpc":"2.0","method":"run","params":{"prompt":"label 3"}}' \
  '{"jsonrpc":"2.0","id":2,"method":"run","params":{"prompt":"recall"}}' \
  '{"jsonrpc":"2.0","id":3,"method":"replay","params":{"session":"demo"}}' \
  '{"jsonrpc":"2.0","id":4,"method":"shutdown"}' |
  DSH_STORE="$dsh_capstone_store" DSH_EXTENSIONS=catalog-label ts_dsh rpc
DSH_STORE="$dsh_capstone_store" go_dsh replay demo
```

**验收**　TS 只返回 ID 2、3、4。ID 2 的文本为 `recall: 合成批次`，ID 4 返回 `null`。RPC 回放与 Go 回放在解析后相等。正式文件 `00000002.json` 由通知提交，含 `user → assistant → tool → assistant` 四条消息，tool 消息为 `{"role":"tool","content":"label:3","tool_call_id":"call-1"}`。三个记录的 revision 为 1、2、3。

**对照原版 DSH**　[`deriveMessages`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L778-L798) 决定一个新请求能看见哪些历史。课程通过跨语言读回检查存储，原版还会解释插件贡献的投影。 [Go 主线 09](../../book/09-store.md)

**排查**　通知不会返回结果。若少一条响应，先数带 ID 的请求，再数落盘记录，两个数量可以不同。

## 098 用已有记录判断是否重新执行

`session_conflict` 发生在模型已经答完之后。收到错误后，先 replay 找到胜者的记录，再根据业务需求决定是否重新发出请求。重发时 App 重新加载 history 和 revision。存在真实副作用的工具应有自己的幂等键，课程的目录查询和标签生成都是纯计算。

**动手**　执行 `node --test --test-name-pattern 'concurrent Go and TS' tests/contract.mjs`，在纸上给两个进程标出「Load 空历史 → 回环模型响应 → 尝试 revision 1」。然后对 097 的工作目录执行 `DSH_STORE="$dsh_capstone_store" DSH_EXTENSIONS=catalog-label go_dsh run 'label 3'`，检查这个新的重发如何落盘。

**验收**　并发夹具只有一个正式文件，一端退出 1，错误为 `session_conflict`。手工重发基于 097 已有的三条记录，产生独立的 revision 4。两条成功的标签记录都能出现 `call-1`，这个 ID 关联回合中的工具消息，无法作为跨回合去重键。

**对照原版 DSH**　[`surfaceOp`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L131-L145) 只在识别到有效追加的结果后删除待配对项。重放已存结果与重新执行工具的风险完全不同。 [Go 主线 18](../../book/18-fork.md)

**排查**　把竞争与重发画成两条时间线。只有两个写入者读到相同旧版本时，才会争用同一个正式文件名。

## 099 沿一条工具消息回到上游

在 097 的 revision 2 中，`assistant.tool_calls[0].function.name` 说明调用哪个工具。紧随其后的 `tool_call_id` 给出对应结果，首条 `user` 保留通知中的业务输入。要确认请求省略了 ID，需要同时检查 097 的输入帧与输出帧。课程还记录事件序号，方便把磁盘中的结果和执行流程对齐。

**动手**　用 `node -e 'const r=require(process.argv[1]); console.log(r.messages); console.log(r.events.map(e=>[e.seq,e.type,e.callId]))' "$dsh_capstone_store/demo/00000002.json"` 提取这三类线索，再沿下方四个上游入口，给每个环节记下接收的数据、产生的数据和持有状态的对象。

**验收**　能用第 3、4 个事件的 `call-1` 对齐助手的调用和工具回复。上游 loop 传入 tool blocks 并等待工具批次，工具 registry 拥有可见定义，session surface 拥有可投影的消息节点，SDK 可以用通知推送这些事件。课程 RPC 通知只触发执行和提交，结果由下一条带 ID 的 replay 读回。

**对照原版 DSH**　沿 [`sourceEventSeqs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L252-L266) 从结果追到调用事件，再找原始助手声明。课程公开事件可以通过调用 ID 配对，缺少完整的原版来源图。 [Go 主线 18](../../book/18-fork.md)

**排查**　沿 call-1 分别寻找声明和回复。上游的事件序号用于定位日志位置，不能拿来替代协议里的调用 ID。

## 100 从干净入口核对交付

门禁证明已覆盖的契约在两端成立。实际命令再验证交付物可以从用户入口运行。记录构建、脚本模型、回环 SSE、stdio 和磁盘接力分别是哪条证据。

**动手**　在练习目录执行 `npm ci && npm run verify`，然后用两端分别执行 `run 'report 3'`。在包含课程文档的当前工作树中，`npm run lesson -- 100` 会调用该工作树的完整 verify。

**验收**　两个 CLI 均返回 `catalog:ok | total:21` 和 8 个事件，工具结果依序为 `catalog:ok`、`total:21`。阶段 07 的两项契约、097 的进程接力与总门禁都有各自的证据。本实验的 HTTP 请求发往回环测试服务，实际模型服务需单独验证。继续 [尝试日志实验](../labs/attempts.md) 时保留同一套会话与工具契约，再加回放之外的失败证据。

**对照原版 DSH**　从 [`child.stdout`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/client/src/client.ts#L276-L284) 找官方客户端接入点。仓库验收覆盖课程进程，客户端兼容、原版进程和真实网关要分别提供运行证据。 [Go 主线 17](../../book/17-repair.md)

**排查**　先确认所处工作树和标签。旧练习树的 verify 只覆盖当时已有的契约，完整交付还要回到 main 核对当前课程。

## 上游源码对照

1. `NativeToolRegistry.register` 把定义交给 `ToolEntries`，注册操作返回卸载函数。registry 可以包含其他 registry 的动态视图。课程在启动时构造一份静态定义表，重复名立即返回 `duplicate_tool`。 [NativeToolRegistry.register、include、getAll](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/native-registry.ts#L12-L34)
2. `Agent.step` 先把助手内容追加到 session，再从内容中取出 tool-call blocks 并调用工具批次。上游支持并行调度、取消和追加上下文。课程依据调用数组顺序 dispatch，把工具结果放进同一个内存 Draft。 [Agent.step 的工具路径](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L555-L578)
3. `Session.deriveMessages` 从 surface 选取拥有消息语义的事件。课程磁盘记录同时保存完整的回合增量与独立事件，用前者构造模型历史。 [Session.deriveMessages](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L760-L798)
4. `HarnessSdkJsonRpcServer.prompt` 将输入交给已打开的 Agent，立即返回 `messageId`，session 事件随后通过 `session.event` 通知发出。课程带 ID 的 `run` 等回合提交后返回最终文本，省略 ID 的通知也会走完提交。 [HarnessSdkJsonRpcServer.prompt](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L354-L381) · [SDK session.event 通知](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sdk/server/src/server.ts#L221-L228)

[上一单元 · 把 Harness 变成可驱动的进程](09-rpc.md) · [课程目录](README.md) · [源码索引](../sources.md) · [继续 · 失败尝试与中断](../labs/attempts.md)
