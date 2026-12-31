# 双语言验收与扩展练习

用一项小业务扩展同时检查两种实现，最后返回上游源码，检验自己是否能解释整条链路。

从 lesson-07-start 开始，对照 lesson-07。本单元阶段门禁用 `npm run lesson -- 07`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/tools.go](../../go/harness/tools.go)、[TS tools.ts](../../ts/tools.ts)。再沿调用查看 [Go harness/runtime.go](../../go/harness/runtime.go)、[TS runtime.ts](../../ts/runtime.ts)。上游从 [源码索引](../sources.md) 找 包地图和工具、会话、SDK 三处扩展边界。

## 091 练习一笔失败输入的排查

稳定输出只是起点。后台工程师还需要把错误归类到它真正发生的位置。

**动手**　将 `total bad`、`loop`、损坏的 RPC 一行分别走一次，记录最早报错的模块。

**验收**　依次定位参数校验、agent round 上限、transport 解析，能解释三种外部输出为何不同。

## 092 补一个成对契约用例

新增回归由共享测试启动独立进程，两种实现要对同一场景给出一致行为。

**动手**　为 `total 1` 添加共享断言，确认结果与 tool.result 的 ID。

**验收**　门禁断言的 text 为 `total:7`，结果 ID 与工具请求一致。

## 093 为工具写可观测反例

工具参数校验必须能从外部看到。可以先固定错误代码再添加实现。

**动手**　在练习分支准备一个 `catalog_label`，先测试输入 `label 3` 的成功及 `label 0` 的失败。

**验收**　初始失败能归因为功能缺失，目标分别为 `label:3` 与 `invalid_arguments`。

## 094 注册业务扩展

把新工具塞进 loop 会混淆扩展和编排。handler 适合留在工具目录。

**动手**　按 `catalog_total` 模式在 [Go extensions.go](../../go/harness/extensions.go) 与 [TS extensions.ts](../../ts/extensions.ts) 登记 catalog_label，参数是 1–100 的整数 ID。让两边的 boot 用 `DSH_EXTENSIONS=catalog-label` 注入该工具。

**验收**　新工具有一致名称和范围，两端核心 for 循环无需修改。

## 095 让脚本模型触发扩展

脚本 provider 可以把固定的实验 prompt 变成工具调用，验证完整回填。

**动手**　为脚本模型加 `label` 分支。设置 `DSH_EXTENSIONS=catalog-label`，在两个 CLI 中分别运行 `label 3` 和 `label 0`。

**验收**　真实 CLI 上分别出现 tool.result 与结果回填，保留 report 等既有输出。

## 096 保护新增工具的 profile

扩展完成后，能力集也要验证。默认开放一个能力不会扩大 status-only 的权限。

**动手**　在共享测试中加同时配置 `DSH_PROFILE=status-only` 和 `DSH_EXTENSIONS=catalog-label` 的 `label 3`，并观察请求 schema。

**验收**　工具不可见且实际执行被拒绝，结果带 `tool_denied`。

## 097 复演跨语言接力

独立执行加共享磁盘比比较源码更能验证兼容性。

**动手**　用 README 的重启示例，以 Go 写、TS 读的方式走一遍，再交换语言。

**验收**　两次均能回忆预设的合成订单，回放记录数和 revision 符合操作次数。

## 098 说明一次冲突的重试语义

读取陈旧快照后的失败提交若要重试，应先加载当前状态。

**动手**　运行并发契约并画出胜者与失败方的时间线。在练习笔记写出调用方处理顺序。

**验收**　正确方案先重新读取 revision，再重新发起 turn。能解释固定纯工具使实验不会出现业务副作用。

## 099 验收上游的职责映射

源码拆解需要能从现象定位真实符号，否则只记住目录。

**动手**　为一条 `report 3` 写出上游的 agent、tool pipeline、persistence 和 SDK 四处入口。

**验收**　每处至少列出一个固定 commit 路径及职责，并说清课程做了何种简化。

## 100 从干净起点完成项目验收

手工示例证明操作路径，总门禁负责覆盖全部实现阶段。

**动手**　从新终端在根目录执行 `npm ci && npm run verify`，再任选一种语言跑 `report 3`。

**验收**　所有门禁退出 0，终端结果为 `catalog:ok | total:21`。记录实际 API 调用是否另行验证。

[返回课程索引](README.md)
