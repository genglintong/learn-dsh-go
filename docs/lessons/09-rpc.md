# 用 JSON-RPC 驱动另一个进程

给同一个 App 接第二种入站适配器。让其他语言的进程也能驱动回合和回放。

从 lesson-05 开始，对照 lesson-06。第 082 课异常字节加练可对照 lesson-07-start。本单元阶段门禁用 `npm run lesson -- 06`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go cmd/dsh/rpc.go](../../go/cmd/dsh/rpc.go)、[TS rpc.ts](../../ts/rpc.ts)。再沿调用查看 [Go harness/app.go](../../go/harness/app.go)、[TS app.ts](../../ts/app.ts)。上游从 [源码索引](../sources.md) 找 SDK transport 与 SDK server。

## 081 先启动可持续读行的进程

一条请求一行 JSON。运行完一条以后仍可以消费下一行。

**动手**　执行 README 的 `printf ... | go_dsh rpc` 示例，再把命令换为 TS。

**验收**　两端给出同一结果与同一请求 ID。

## 082 把输入 framing 放在 transport

CLI 行边界和业务消息字段是独立层次。

**动手**　在 Go 找 Scanner，在 TS 找 inputFrames，再找它们把一行交给 dispatch 的位置。用回归里的裸 CR 和坏 UTF-8 复现边界。

**验收**　LF 切帧，CRLF 一并支持。非法 UTF-8 和裸 CR 拼接的两段 JSON 都返回 `-32700`，下一条合法请求仍执行。

## 083 把 id 原样关联到调用

调用方用 id 配对响应，字符串和数字均要区分类型。

**动手**　输入 id 为数字 1、字符串 "1" 的两条 run request。

**验收**　第一个响应 id 是数字，第二个是字符串。

## 084 识别通知与 null id

缺失 id 表示通知。显式 null 仍按本课的请求处理。

**动手**　连续输入无 id 的 hello、id 为 null 的 hello、id 为 2 的 shutdown。

**验收**　只有后两条有响应，第一条无 stdout 行。

## 085 把参数错误留在 RPC 层

方法参数的形状与运行时失败需要不同错误码。

**动手**　对 run 分别传数字 prompt 和空白字符串 prompt。

**验收**　数字返回 `-32602`。空白字符串到 App 后返回 `-32000` 及 `invalid_prompt`。

## 086 解析错误后继续读

一行损坏不应污染后面的合法请求。

**动手**　先送 `malformed` 然后送有效的 run，再发送未知 method。

**验收**　依序收到 `-32700`、成功 result、`-32601`，进程持续工作。

## 087 让 RPC 复用 Session

回合仍用同一个 App.load 和 App.commit，RPC 不应该实现第二份存储。

**动手**　启用临时 store，把 run 的 session 设为 rpc-demo，再发送 replay 获取同一 session。

**验收**　回放包含 revision 1。换另一个进程用 CLI replay 也能读到。

## 088 用 shutdown 收口

父进程可以主动请求结束。transport 先发响应再退出。

**动手**　从同一 stdin 发送 shutdown 和下一条合法 run。

**验收**　shutdown 的请求收到 result null，之后的行没有响应，进程退出 0。

## 089 用两种语言对比实际 wire

共享测试启动的是二进制和编译后的 Node 进程，可以覆盖入口和序列化。

**动手**　运行 `npm run lesson -- 06`，在测试中找到 Go、TS 相同与不同的启动参数。

**验收**　协议对象用结构断言比较，测试通过不依赖两边 JSON 字段书写顺序。

## 090 阅读上游 SDK 的进程边界

上游客户端用 profile 启动完整进程，并接收运行事件。课程只提供请求响应和逻辑回放。

**动手**　从上游 SDK 包地图进入 server，找到 transport 与推送通知，再对照课程方法。

**验收**　能列出课程三个方法并指出上游可额外观察的 session 事件。

[返回课程索引](README.md)
