# 注册、权限与插件装配

[本单元与原版 DSH 的逐步对照](../original-dsh.md#04-schema-可见性怎样跟上当前能力)

监控进程接到 `report 3` 时，部署只授权它读目录状态。在 `lesson-02` 里给进程加上 `DSH_PROFILE=status-only`，它仍会执行总价工具，输出 `catalog:ok | total:21`。当时工具列表和调用逻辑写死在进程里，环境配置到不了执行路径。把同一份注册表传给模型边界和执行边界后，状态工具仍返回 `catalog:ok`，总价调用回填 `tool_denied`，模型可以据此结束这笔回合。

### 实验起点

从仓库根目录创建练习树。用 main 的同一条检查分别观察起点与当前实现。

```sh
git worktree add -b practice-composition ../dsh-practice-composition lesson-02
npm --prefix ../dsh-practice-composition ci
npm run lesson -- 034 --practice ../dsh-practice-composition
npm run lesson -- 034
```

起点在文本断言处失败，实际为 `catalog:ok | total:21`。main 通过权限和未知 profile 两组断言。历史快照使用两位阶段编号。改完后在练习树重跑 `npm run lesson -- 03`，在当前参考实现可用 `npm run lesson -- 031`。完整门禁见 [课程索引](README.md)。

后续本章命令从完成第 03 阶段并构建后的目录运行。任选一端，比较同一个输入在两种部署配置下的结果。

```sh
export DSH_PROVIDER=scripted DSH_STORE= DSH_EXTENSIONS= DSH_MAX_ROUNDS=4
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node ./dist/ts/cli.js "$@"; }
for dsh in go_dsh ts_dsh; do
  DSH_PROFILE=default "$dsh" run 'report 3'
  DSH_PROFILE=status-only "$dsh" run 'report 3'
done
```

| 顺序 | 两个 profile 共用的输入 | `status-only` 的观察结果 |
| --- | --- | --- |
| 启动 | 注册 `catalog_status` 和 `catalog_total` | 两份定义都有处理函数，允许集合只有 `catalog_status` |
| 第一次模型请求 | `messages` 以 `user: report 3` 结尾 | 模型只收到状态定义。脚本夹具仍按 prompt 固定生成两条调用 |
| 执行 `call-1` | `catalog_status({})` | 名字存在且获准，`seq:4` 的结果为 `catalog:ok` |
| 执行 `call-2` | `catalog_total({"quantity":3})` | 名字存在但未获准，`seq:6` 的结果带 `code:"tool_denied"` |
| 第二次模型请求 | 助手的调用声明后跟两条 `tool` 消息 | 模型组合两条结果，`seq:8` 记录 `turn.completed` |

### 双端实现步骤

`tool` 持有定义和处理函数。整份 registry 在启动时选定 profile。构造的次序是读配置、验证取值、注册、注入。Go 的 `NewRegistry` 返回错误，TS 的构造器抛出 `Failure`，CLI 都在收到应用之前处理它。沿 [Go 启动入口](../../go/cmd/dsh/main.go) 和 [TS 启动入口](../../ts/cli.ts) 找到构造点。第 03 阶段把依赖直接传进运行时。加入持久化后的入口通过 `App` 转交。

```go
// Registry.Definitions 里的筛选，与 Dispatch 共用 allowed。
for _, tool := range r.tools {
    if r.allowed(tool.Definition.Function.Name) {
        list = append(list, tool.Definition)
    }
}
// 运行时按轮交付本轮消息与允许的定义。
answer, err := model.Complete(ctx, messages, registry.Definitions())
```

```ts
// Registry.definitions() 里的筛选。
return this.tools.map(tool => tool.definition)
  .filter(({ function: { name } }) => this.allowed(name))
// run() 里的模型请求。
const answer = await model.complete(messages, registry.definitions())
```

在 [Go 工具注册表](../../go/harness/tools.go) 和 [TS 工具注册表](../../ts/tools.ts) 上把执行顺序做成 `lookup → allowed → decode → run`。以 `catalog_total` 参数为 `{"quantity":3}` 的调用为例，`default` 会解码并计算 `3 × 7`，`status-only` 到 `allowed` 就得到 `tool_denied`。脚本模型按 prompt 固定产生调用，正好可以复现模型请求超出可见工具集合的情况。只给定义列表加过滤会使同一调用落到 handler，入口门禁仍会看到 `total:21`。

### 固定上游对照

- `sdk-minimal` 把 `tools` 服务和 `tool-registry-native` 列成独立配置节点。native 插件通过 `inject` 获得服务，在 `apply` 里对当前上下文执行 `ctx.tools.setRoot(new NativeToolRegistry())`。课程在进程启动时直接构造并注入两个固定目录工具。 [sdk-minimal 配置](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L120-L124) · [native 插件 apply](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-native/src/index.ts#L8-L20)
- 上游 `ToolRegistry` 可以按 Agent scope 读定义，注册和包含操作都返回撤销函数。`Agent` 在组装提示前捕获 `ToolStep`，执行时把同一个 `toolStep` 交给工具服务。`ToolExecutionPipeline.capturedDefinition` 在 dispatch 开始时复查解析结果是否仍是准备好的定义。课程两次调用 `allowed` 都基于进程启动时确定的 profile，工具处理函数依调用顺序串行执行。 [ToolRegistry 接口](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/registry.ts#L17-L48) · [捕获 ToolStep](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L289-L295) · [`tools.execute`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L567-L574) · [dispatch 前复查](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/pipeline.ts#L124-L132)

配置、执行路径与其余包的对应关系见 [源码索引](../sources.md)。

## 031 把配置集中到装配入口

把 `DSH_PROFILE` 读入一个已经存在的回合循环容易做出特例，例如看到 prompt 以 `report` 开头就跳过总价。换个调用来源，这个条件就失效。启动时将字符串转换成已验证的 registry，回合循环便能用相同对象处理脚本、HTTP 和后续的 RPC。

**动手**　在两个练习入口读 `DSH_PROFILE` 并构造 registry，调整 Go `Run` 和 TS `run` 的参数使其接收此对象。运行 `DSH_PROFILE=typo` 下的 `run hello`。

**验收**　即使 `hello` 无须工具，两端仍在调用模型前返回 `invalid_config`。回到循环源码，能从参数找到唯一的 registry 依赖。

**对照原版 DSH**　[`tool-fs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/sdk-minimal/cordis.patch.yml#L47-L53) 是一组具体的插件开关。课程从环境装配工具，原版最小 SDK 在此关闭文本读写和编辑。 [Go 主线 05](../../book/05-policy.md)

**排查**　给无需工具的 hello 配一个错误 profile。仍能得到回显说明装配检查延迟到了第一次工具调用。

## 032 用同一条定义服务两个方向

`catalog_total` 的工具名既在请求的函数定义里出现，又是调用时定位 handler 的键。模型选它时，只会回传名字和参数字符串。若定义写成 `catalog_total` 而 handler 按另一套名字登记，模型第一次照着 schema 调用就会失败。

**动手**　构造一条同时持有 definition 与 handler 的 `Tool` 记录，名称取 `catalog_total`，处理函数对整数数量乘 7。运行 `DSH_PROFILE=default go_dsh run 'total 3'`，再运行 TS。

**验收**　`tool.request.tool` 是 `catalog_total`，对应 `tool.result.text` 是 `total:21`。查表与枚举定义都能沿同一条记录回到该工具名。

**对照原版 DSH**　[`projectToolSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/schema.ts#L644-L649) 投影定义中的名称、说明与参数。执行回调继续留在宿主，试着解释为什么不能把整个注册项序列化。 [Go 主线 05](../../book/05-policy.md)

**排查**　为同一个工具同时比对定义中的名字和请求事件中的名字。单边重命名会让模型能看到却无法调用。

## 033 让 schema 和运行时校验表达同一种输入

`quantity` 的 schema 要求 1–100 的整数。Go 把普通 JSON 数字解成 `float64`，TS 得到 `number`，所以两端都要在 handler 前拒绝小数。即使 `additionalProperties` 为 `false`，模型仍可能返回额外键，按键数复查可让实现守住同一输入域。

**动手**　在 default profile 下对两端分别跑 `run 'total 1'`、`run 'total 100'`、`run 'total 101'`，再跑 `run 'total bad'`。

**验收**　`tool.result.text` 依次为 `total:7`、`total:700`、`invalid_arguments`、`invalid_arguments`。后两个结果都带同名 `code`，回合仍可完成。

**对照原版 DSH**　连读 [`parameterSchemaSpecToJsonSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/schema.ts#L449-L460) 和 [`validateArgs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/schema.ts#L474-L481)，看看原版怎样共享描述与校验的输入。课程还需要用测试抓住两者漂移。 [Go 主线 03](../../book/03-call.md)

**排查**　把上下限分别代入 schema 和处理函数。只看模型声明会漏掉绕开声明直接发来的坏参数。

## 034 让 profile 成为运行期能力集合

部署可以从同一份工具注册目录选择一组能力。以监控进程为例，把状态定义和总价定义都保存在 registry，允许集合只含状态。这样日志能区分工具存在且被拒绝，以及模型拼了一个不存在的名字。

**动手**　实现两端的 `allowed`，分别用 `DSH_PROFILE=default` 和 `DSH_PROFILE=status-only` 跑 `run 'report 3'`。对比两个结果中的 `seq:4` 和 `seq:6`。

**验收**　`seq:4` 均成功。default 的 `seq:6` 为 `total:21`，status-only 的 `seq:6` 带 `tool_denied`。无须新增 prompt 规则。

**对照原版 DSH**　原版 [`toolStep.declarations`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L143-L151) 每一步按作用域装配可见工具。课程启动时选好 profile，后续普通请求复用这份集合。 [Go 主线 05](../../book/05-policy.md)

**排查**　若受限配置连状态工具也拒绝了，从允许集合查起。若总价仍成功，再查执行入口是否复用了同一集合。

## 035 在模型接口上验证可见定义

定义本身带描述与参数，可见性影响模型获得哪些信息。运行时每轮调用 `Definitions/definitions`，取出的数组只含描述数据。脚本模型忽略这个参数，可用回环 HTTP 接收端检查真实序列化。

**动手**　在有 HTTP adapter 的当前参考树运行 `npm run lesson -- 035`，再定位 [契约用例](../../tests/course-contract.mjs) 中筛选 `requests.at(-2).body.tools` 的 Go 和 TS 断言。比较 default 的请求数组。

**验收**　default 的两个函数名按注册顺序出现。status-only 的两端第一轮 HTTP 请求只带 `catalog_status` 的 schema。

**对照原版 DSH**　[`canonicalHeader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L644-L653) 接住这一轮实际要发出的工具。请在模型入口检查清单，注册成功本身并不等于模型可见。 [Go 主线 08](../../book/08-trace.md)

**排查**　检查受限请求时先定位首轮，避免读到已经回填结果的第二轮。把两个语言各自发出的请求成对检查。

## 036 把授权放在参数解码前

第 40 阶段沿原生 SDK 请求再核对一次工具选择。运行 `npm run lesson -- 40`，观察模型默认只收到 `bash` 和 `read_image`。第一步用 `bash` 改目录并设置变量，第二步读回，另一会话的首次调用则从它自己的目录启动。传统目录、总价工具用于显式选择 `DSH_PROFILE=default` 的 SDK 教学调用。 [持久终端实验](../labs/sdk-parity.md#35-默认工具目录与持久-bash)

考虑状态进程收到总价调用，参数却是无法解析的字符串 `{`。用 `lookup → allowed → decode` 处理，首个真实失败点是权限检查。这样总价参数的内容和 handler 行为都不会影响拒绝结果。

**动手**　在练习树的脚本模型 `total` 分支暂用 `{` 作为 arguments，重新构建。以 default 和 status-only 各运行一次 `run 'total 3'`，随后还原此夹具变更。

**验收**　default 的结果码为 `invalid_arguments`，status-only 的结果码为 `tool_denied`。两次调用都有一对对应的 `tool.request` 和 `tool.result`。

**对照原版 DSH**　[`parseArguments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/batch.ts#L61-L72) 已经解析参数，原版稍后才做审批。对照课程先查名称权限的次序，分析两者如何处理坏参数。 [Go 主线 05](../../book/05-policy.md)

**排查**　同一份坏参数若在两个 profile 都返回解析错误，说明拒绝访问之前已经解码了参数。

## 037 让未知工具与禁止工具各有诊断入口

请求名 `missing` 需要修正模型输出或检查工具注册，`catalog_total` 在 status-only 下被拒绝则应先核对部署期能力配置。这两种失败都能放进 `role:tool` 回填，但持有原调用 ID 才能定位到具体请求。

**动手**　在 status-only 下分别运行 `run missing-tool` 和 `run 'total 3'`，抄出两组 `tool.request.tool`、`callId` 和相应 `tool.result.code`。

**验收**　`missing` 对应 `unknown_tool`，`catalog_total` 对应 `tool_denied`。每笔回合的请求与结果都通过 `call-1` 配对。

**对照原版 DSH**　在 [`ToolNotFoundError`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L509-L524) 看原版怎样只提示仍可调用的名称。课程用两个独立错误码表示未注册与被禁止。 [Go 主线 05](../../book/05-policy.md)

**排查**　按名字查注册表，再查允许集合。两步合并成一次过滤查找会失去区分两种错误的证据。

## 038 让错误的配置停在启动阶段

`status-only` 里两个字母写反，部署意图仍是缩小权限，程序却已经收到一个无法解释的值。构造函数显式接收空值或 `default`，其余字符串只有 `status-only` 可以通过，运维可以用进程退出码发现拼写问题。

**动手**　用 `DSH_PROFILE=stauts-only` 调用两端的 `run hello`，分别记录 stdout、stderr 和退出码，再改回 `DSH_PROFILE=status-only` 重试。

**验收**　拼错时 stdout 为空、stderr 为 `invalid_config`、退出码为 1。修正后返回 `echo: hello`，退出码为 0。

**对照原版 DSH**　[`resolveToolCandidate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L164-L175) 在注册时处理冲突。原版还有多层作用域，课程把单一集合里的重名直接当作启动失败。 [Go 主线 05](../../book/05-policy.md)

**排查**　配置拼错仍成功时，区分未设置与未知非空值。默认值只应覆盖约定的缺省输入。

## 039 追踪插件取得注册权的那一步

上游 native 插件独立声明其依赖 `tools`，因此配置中的两个节点有可追踪的调用关系。课程的 registry 直接保存进程内定义。到第 094 课增加 `catalog-label` 后，扩展工厂先返回工具记录，再由启动入口并入同一目录。

**动手**　沿本章的上游链接找到 `inject` 与 `apply`，抄出调用对象和构造对象。然后在当前参考树用 `DSH_EXTENSIONS=catalog-label DSH_PROFILE=default ts_dsh run 'label 3'` 看启用扩展的效果，将 profile 改成 status-only 后重试。

**验收**　上游链是 `apply → ctx.tools.setRoot → NativeToolRegistry`。当前课程两次运行得到 `label:3` 和 `tool_denied`，扩展定义进入现有权限路径。

**对照原版 DSH**　在 [`ctx.tools.register`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/edit.ts#L76-L92) 找文件工具获得注册权的动作。原版可随插件生命周期增删工具，课程用一个显式列表启动。 [Go 主线 14](../../book/14-edit.md)

**排查**　能注册却无法执行时，分开确认扩展是否进入注册表、当前 profile 是否允许它，以及模型是否真的发出了调用。

## 040 用两条断言把权限锁在两处边界

如果后来只保留模型目录过滤，配置看起来仍生效，脚本模型却会执行两条调用。如果后来只保留 dispatch 判定，执行仍会拒绝，却已把被屏蔽的函数定义交给模型。回归门禁需要同时接收来自请求和结果的证据。

**动手**　先跑 `npm run lesson -- 03`。在当前参考树再跑 `npm run lesson -- 040`，找出 [契约用例](../../tests/course-contract.mjs) 上对应的 `events[5].code` 断言及 HTTP 请求的工具数组断言。

**验收**　第 03 阶段锁住 `tool_denied`。第 05 阶段的回环服务收到的 status-only 请求仅含 `catalog_status`，同一个测试收集两端结果并检查相等。

**对照原版 DSH**　比较 [`projectToolSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L143-L150) 和 [`selectRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools/src/index.ts#L506-L525)，分别指出模型看到的定义和宿主执行时再查的定义。两条证据缺一不可。 [Go 主线 05](../../book/05-policy.md)

**排查**　把受限 HTTP 请求中的工具名和脚本路径的执行结果并排看。两条断言各自能抓住另一条漏掉的权限回归。

[上一单元 · 工具的协议与执行](03-tools.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 用进程重启理解 Session](05-session.md)
