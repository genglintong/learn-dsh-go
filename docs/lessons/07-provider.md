# 把 Prompt 送进 HTTP provider

保留已有模型接口，只把脚本实现替换成可以通过本地回环服务验收的 Chat Completions 实现。

从 lesson-04 开始，对照 lesson-05。本单元阶段门禁用 `npm run lesson -- 05`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/deepseek.go](../../go/harness/deepseek.go)、[TS deepseek.ts](../../ts/deepseek.ts)。再沿调用查看 [Go cmd/dsh/main.go](../../go/cmd/dsh/main.go)、[TS cli.ts](../../ts/cli.ts)。上游从 [源码索引](../sources.md) 找 DeepSeek adapter 和官方 API。

## 061 在 boot 选择 provider

同一应用可以按部署替换模型实现，后续工具轮次仍由同一 runtime 管理。

**动手**　找两份 boot 的 provider switch，设置 `DSH_PROVIDER=typo` 运行。

**验收**　配置被拒绝并返回 `invalid_config`，不会悄悄用脚本模型。

## 062 让模型名称成为显式输入

教学环境和外部服务使用的模型不同。接口配置点需要可替换。

**动手**　读 HTTP 测试设置的 `DSH_MODEL=test-model`，在入站请求断言中找到它。

**验收**　请求的 model 为测试值，运行时不硬编码模型名。

## 063 构造请求 URL

URL 基址和具体 API 路径属于 adapter。测试允许用回环地址。

**动手**　从 `NewDeepSeek` 和构造函数跟到 URL 拼接，再运行 HTTP sends 用例。

**验收**　服务器观察到 `POST /chat/completions`。传入的回环端口没有丢失。

## 064 鉴权和业务参数分开

凭据属于请求头，业务消息和工具 schema 属于请求体。

**动手**　只在回环服务加布尔断言，校验 Authorization 存在和请求体未包含凭据字段。

**验收**　模拟请求通过，控制台和运行结果不需要展示实际头值。

## 065 把消息送到 HTTP 边界

HTTP 请求直接接收运行时提供的消息切片。一个用户输入在不同轮次会生出不同的请求体。

**动手**　看回环用例记录的 requests，比较头两种 `messages` 长度和角色。

**验收**　第一轮只有 user。下一轮带助手的调用声明与两条 tool 消息。

## 066 把工具定义加入 payload

同一 provider 可以随 profile 获得不同工具目录。

**动手**　比较回环用例两条 profiles 的 tools 数组，定位两端序列化入口。

**验收**　默认包含两个名称，status-only 只包含状态工具，协议的 type 为 function。

## 067 显式设置非 thinking 模式

读取 thinking 模式协议可知后续请求保存 reasoning 的要求。课程做文本和函数路径。

**动手**　读官方非 thinking 工具调用例子，检查回环请求字段 `thinking.type`。

**验收**　字段为 `disabled`，课程的 Message 无需管理 reasoning 字段。

## 068 为等待设置边界

外部调用可能在连接或读流时卡住。适配器为 HTTP 生命周期设置上限。

**动手**　比较 Go Client.Timeout 和 TS AbortSignal.timeout 的配置位置。

**验收**　两个都设为 20 秒。它属于一次外部调用，不计入 round 的整数上限。

## 069 把远端失败变成稳定错误

HTTP 状态、传输错误和 provider 流错误触发不同排查方向。

**动手**　运行 `node --test --test-name-pattern 'rejects HTTP failure' tests/contract.mjs`，查看模拟的 429 断言。

**验收**　CLI 仅输出 `provider_http`，stdout 空，测试响应正文未进入日志。

## 070 在工具回填后再次请求

provider 对 round 无感，它只负责一次 complete。runtime 决定何时再调用。

**动手**　在 HTTP 套件里查看最后两个 messages 和对应的 tool_call_id，回指第一轮的调用字段。

**验收**　call-a、call-b 分别关联状态和总价，回环服务因此返回最终文本。

[返回课程索引](README.md)
