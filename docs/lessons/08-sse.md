# 从 SSE 分片还原助手消息

用几个可控的回环响应训练边界意识。网络分片、SSE 帧和助手消息是三件事。

从 lesson-04 开始，对照 lesson-05。本单元阶段门禁用 `npm run lesson -- 05`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/deepseek.go](../../go/harness/deepseek.go)、[TS deepseek.ts](../../ts/deepseek.ts)。再沿调用查看 [Go harness/runtime.go](../../go/harness/runtime.go)、[TS runtime.ts](../../ts/runtime.ts)。上游从 [源码索引](../sources.md) 找 上游 SSE parser 与 assistant stream。

## 071 区分字节块和事件帧

一次 socket read 可以只接到 UTF-8 字符一部分，也可以带多个事件。

**动手**　查看 Go Scanner 和 TS TextDecoder，再在回环响应里分两次写一个中文字符的 UTF-8 字节。

**验收**　最终 `text` 中仍是该中文字符，没有替换符或漏字。

## 072 按空行提交一帧

SSE 事件以空行结尾。收到一行 data 只能暂存。

**动手**　在实验响应同一 JSON 对象中，在逗号后换行写第二个 `data:`，末尾再加空行。

**验收**　正确运行时把 data 行用换行拼回合法 JSON。

## 073 兼容 CRLF 行尾

代理或实现可能写 CRLF。去掉每行尾部的 CR 后，空行仍能触发帧。

**动手**　读测试的 `streamed`，确认帧使用 CRLF，再改成 LF 做对照。

**验收**　两种格式的最终 text 和 events 一致。

## 074 跳过注释和非 data 字段

SSE 允许用 `:` 开头的心跳行，也可能送 id 字段。

**动手**　在回环用例首帧前插入 `: keepalive` 和 `id: 7`。

**验收**　它们不进入 JSON body，仍正常接收原有结果。

## 075 逐段累积助手文本

delta 是补丁片段，后到字符应追加到已有回复。

**动手**　看 HTTP 回环响应的两个内容片段，追踪 Go Builder 与 TS 字符串数组。

**验收**　`合` 与 `计` 最终组成 `合计`，两端只输出一个 CLI 结果。

## 076 按工具 index 聚合片段

若多个工具交织到达，按收到的直接顺序拼接会串线。

**动手**　检查测试里先收到 index 1 又收到 index 0 的用例，画两条独立累计记录。

**验收**　第 0 个工具仍是 catalog_status，第 1 个工具名最终为 catalog_total。

## 077 完整后才解码参数

单独的 arguments 片段通常不是合法 JSON。

**动手**　在测试中定位 `{"quantity":` 和 `3}`，跟到两端的 dispatch。

**验收**　adapter 按 index 拼出整个字符串，registry 到执行前才 JSON 解析。

## 078 把 DONE 视为提交信号

读到文本但流在末尾断开，客户端不能确认完整性。

**动手**　运行流错误用例，比较 `invalid` 和 `truncated` 的回环响应。

**验收**　两端都返回 `provider_stream`。对截断的流不生成成功结果。

## 079 对上游 finish 原因作判断

max length 或过滤等终止原因应和正常 stop 区别，并保持失败路径可测。

**动手**　在回环用例加一个 `finish_reason:"length"` 后带 DONE 的响应。

**验收**　即使有 DONE，两个 adapter 仍返回 `provider_stream`。

## 080 标出课程中流式输出的末端

本课消费 SSE 并聚合回复，终端会在 round 成功后收到结果。

**动手**　沿 `readAssistant` 返回值跟回到 CLI，读上游 assistant stream 对照事件位置。

**验收**　能区分已经流式接收的 provider 数据和终端的一次性输出。

[返回课程索引](README.md)
