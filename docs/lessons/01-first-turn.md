# 终端请求与最小模型

把一次 CLI 请求变成可测试的模型调用，再判断哪些职责应该留在运行时。

从 lesson-00 开始，对照 lesson-01。本单元阶段门禁用 `npm run lesson -- 01`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go cmd/dsh/main.go](../../go/cmd/dsh/main.go)、[TS cli.ts](../../ts/cli.ts)。再沿调用查看 [Go harness/runtime.go](../../go/harness/runtime.go)、[TS runtime.ts](../../ts/runtime.ts)。上游从 [源码索引](../sources.md) 找 agent.ts 的 run 与 turn。

## 001 最小的黑盒入口

从后台服务角度，CLI 是入站适配器。业务函数只需要收到 prompt。

**动手**　安装依赖并构建两端，分别运行 `go_dsh run hello` 和 `ts_dsh run hello`。在骨架上先记录 unimplemented。

**验收**　实现后两边退出 0，各输出一个可解析的 JSON 对象，`text` 为 `echo: hello`。

## 002 把正文写到 stdout

机器消费的输出需要独立通道。诊断混在 stdout 会让调用方无法解析。

**动手**　在两份 CLI 中找到写 stdout 和 stderr 的位置。捕获 `run hello` 的两个流。

**验收**　stdout 恰好一行，stderr 为空，序列化顺序可以不同。

## 003 把用法错误与运行错误分开

调用参数缺失可以在进运行时前拒绝。退出码能让脚本区分调用错误和业务失败。

**动手**　对成品用 `go_dsh run` 和 `ts_dsh run`，再对比带一个空白参数的情况。

**验收**　缺参数退出 2 并输出用法。空白 prompt 退出 1，stderr 为 `invalid_prompt`。

## 004 验证输入的位置

RPC 将来也会复用运行时，所以 prompt 校验放进 `Run/run`。

**动手**　给两端传 `run '   '`，尝试仅在 CLI 做校验，再解释替换入站适配器后的结果。

**验收**　参考实现里运行时在调用 provider 之前拒绝纯空白输入。

## 005 只保留一个模型接口

模型接口接收消息并返回助手消息，运行时编排这次调用。调用方可以注入任何符合契约的实现。

**动手**　在 Go 定义 `Model` 接口，在 TS 定义 `Model` 类型契约。让装配层注入脚本模型。

**验收**　入口到脚本模型只有一次动态接口调用，脚本模型不读 CLI 参数和环境。

## 006 角色来自运行时

用户创建 prompt，运行时决定给模型的消息角色。

**动手**　在参考实现的第一个请求之前断点，或给临时脚本模型加断言。检查第一条消息的两个字段。

**验收**　消息是 `{role:"user",content:"hello"}`，角色由代码填充。

## 007 用脚本模型固定结果

确定性 provider 让失败可以重演，门禁也不接触网络。

**动手**　把第 00 阶段骨架改为给输入加 `echo: ` 前缀。输入 `你好 Harness`。

**验收**　两个实现返回 `echo: 你好 Harness`，可直接做文本断言。

## 008 事件记录运行边界

事件是给调试者看的观察记录，消息是要再次送给模型的数据。

**动手**　把 `run hello` 的事件按顺序抄下来，并在两个实现中找到每个发出位置。

**验收**　序列为 `turn.started → model.request → turn.completed`。消息里的 `role` 无需出现在事件上。

## 009 序号不依赖时间

离线验收关注顺序。固定顺序可以不引入时钟、等待或系统日期。

**动手**　紧接着运行两次 `run hello`，逐项比较 `seq` 及 `round`。

**验收**　两个回合的 `seq` 皆为 1、2、3，模型请求的 `round` 为 1。

## 010 画出第一条调用链

明确调用方向以后，后续才能替换模型而保留 CLI 与运行时。

**动手**　用四个节点画两种语言共有的调用链，再运行 `npm run lesson -- 01`。

**验收**　能写出 CLI → Run → Model.complete → Result。门禁里有两端结果对比且通过。

[返回课程索引](README.md)
