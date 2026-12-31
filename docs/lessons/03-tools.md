# 工具的协议与执行

练习只实现两个固定业务工具。围绕它们建立参数、调用 ID 和失败语义。

从 lesson-01 开始，对照 lesson-02。本单元阶段门禁用 `npm run lesson -- 02`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/tools.go](../../go/harness/tools.go)、[TS tools.ts](../../ts/tools.ts)。再沿调用查看 [Go harness/runtime.go](../../go/harness/runtime.go)、[TS runtime.ts](../../ts/runtime.ts)。上游从 [源码索引](../sources.md) 找 registry.ts 和 pipeline.ts。

## 021 先拿一个无参数工具练手

状态查询只需空对象，便于只验证工具协议。

**动手**　实现 `catalog_status` 的 body，用 `run status` 查看事件。

**验收**　`tool.request.tool` 是 `catalog_status`，工具结果和最终文本均为 `catalog:ok`。

## 022 区分名字和调用 ID

工具名选 handler。调用 ID 让下一轮区分同一工具的不同调用。

**动手**　查看 `report 3` 的两个 request/result 对，列出每对 ID。

**验收**　状态对用 `call-1`，总价对用 `call-2`，一对的 ID 在请求和结果间一致。

## 023 参数在 wire 上是字符串

模型协议把参数放在 JSON 字符串里，分片也按字符串累计。

**动手**　跟到 `toolCall`，记录 `total 3` 的 arguments 类型和内容。

**验收**　arguments 是字符串 `{"quantity":3}`。进入 handler 前解码为对象。

## 024 解析后再判断对象形状

可解析 JSON 可能是 null、数组或数字，handler 要求键值对象。

**动手**　在练习脚本模型把 status 参数改成 `null`、`[]` 和 `{}`，逐个运行。

**验收**　前两个结果带 `invalid_arguments`，最后一个为 `catalog:ok`。

## 025 数量有整数范围

类型和值域都属于业务契约。一个能乘以 7 的值也可能无效。

**动手**　运行 `total 0`、`total 1`、`total 100`、`total 101`。

**验收**　四个结果依次为参数错误、`total:7`、`total:700`、参数错误。

## 026 额外字段同样需要行为定义

多余字段可能暴露客户端和服务端的契约漂移。

**动手**　在练习模型把 total 参数设为 `{"quantity":3,"currency":"CNY"}`。

**验收**　在执行边界返回 `invalid_arguments`，结果没有乘价。

## 027 找不到工具时回填错误

模型有机会根据无法完成的工具调用调整答复。

**动手**　运行 `missing-tool`，对照 `model.request` 次数和工具错误字段。

**验收**　第一轮 `tool.result.code` 为 `unknown_tool`，第二轮仍发请求。

## 028 整批调用先校验

重复 ID 会让回填含义不明确，整批检查应先于第一次 dispatch。

**动手**　在练习模型让 `report 3` 的第二次调用复用 `call-1`，并在工具入口计数。

**验收**　两端以 `invalid_model_response` 失败，工具计数为 0。

## 029 保证结果次序

课程顺序执行工具。下一轮消息列表使用同一批调用的顺序。

**动手**　运行 `report 3`，在纸上将两个结果交换，再对照脚本模型的连接规则。

**验收**　正确输出 `catalog:ok | total:21`，交换后字符串也会逆序。

## 030 从规范追到函数体

调用规范、registry 接口和本地 handler 属于三个边界。

**动手**　读官方工具文档里的消息回填，再到上游 `ToolExecutionPipeline` 及课程 `dispatch`。

**验收**　能指出谁发参数、谁执行、谁用 call ID 归并，并说出课程按顺序执行。

[返回课程索引](README.md)
