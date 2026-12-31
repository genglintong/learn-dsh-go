# 注册、权限与插件装配

把选用哪些工具变成启动决策，验证模型看到的工具与实际可执行工具一致。

从 lesson-02 开始，对照 lesson-03。本单元阶段门禁用 `npm run lesson -- 03`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/tools.go](../../go/harness/tools.go)、[TS tools.ts](../../ts/tools.ts)。再沿调用查看 [Go cmd/dsh/main.go](../../go/cmd/dsh/main.go)、[TS cli.ts](../../ts/cli.ts)。上游从 [源码索引](../sources.md) 找 Cordis 架构与 sdk-minimal 的配置。

## 031 把配置集中到装配入口

环境变量一旦漏进核心，就难以控制测试和复用场景。

**动手**　沿两份 `boot` 定位 profile 读取和 Registry 创建处，列出传下去的对象。

**验收**　运行时接收已构建的 registry，核心不自行读取 `DSH_PROFILE`。

## 032 用同一条定义服务两个方向

工具定义供 provider 序列化，处理函数供运行时调用。二者按工具名绑定。

**动手**　按两份 `catalogTools` 把总价工具的 name、description、parameters、run 写成四列。

**验收**　能解释前三项对模型的作用，并在 handler 找到对应的值域检查。

## 033 定义 schema 的键集合

工具参数的 schema 应给模型类型、必填项和边界。

**动手**　在 `definition` 找 `required` 和 `additionalProperties`，比较两个工具。

**验收**　状态参数无必填字段，总价的 `quantity` 必填，两个工具均关闭额外字段。

## 034 把 profile 当成能力集合

一个部署可以选择更窄的工具能力，不用改 Loop 源码。

**动手**　分别运行默认及 `DSH_PROFILE=status-only` 下的 `report 3`。

**验收**　前者状态与总价都成功，后者只执行状态并回填 `tool_denied`。

## 035 隐藏 schema 是第一道检查

模型通常根据已知 schema 生成请求，缩小目录会直接影响模型可见上下文。

**动手**　先检查 Registry.definitions。完成 05 阶段后看回环 HTTP 请求里的 `tools`。

**验收**　status-only 的请求数组仅包含 `catalog_status`。

## 036 实际 dispatch 再检查一次

即使调用没有出现在 schema，旧历史或测试 provider 也可能交来这条请求。

**动手**　沿 `status-only` 的总价调用走查查找、授权、解析、执行顺序。

**验收**　授权失败在 JSON 参数解析之前，handler 不执行。

## 037 未知和禁止有不同成因

诊断时需要知道是部署配置太小，还是模型调用了不存在的名字。

**动手**　在 status-only 下分别运行 `missing-tool` 和 `total 3`。

**验收**　结果码分别为 `unknown_tool` 和 `tool_denied`。

## 038 拒绝拼写错误的 profile

启动时把拼写错误当默认值会扩大权限范围。

**动手**　运行 `DSH_PROFILE=stauts-only go_dsh run hello`，再运行 TS。

**验收**　两端退出 1，且在运行模型前返回 `invalid_config`。

## 039 定位上游装配层

Cordis 将装配和能力所有权放进配置树。课程用启动阶段直接构造对象重现依赖方向。

**动手**　打开固定 commit 的 sdk-minimal patch，找到至少一个服务及一个使用它的插件配置。

**验收**　能描述配置行、服务接口和实现的关系，并指认课程里注入的等价依赖。

## 040 验证权限在两个接缝生效

一项授权的验收应覆盖曝光与执行。

**动手**　先用 `npm run lesson -- 03` 验证脚本模型越权请求，再用成品运行 05 阶段门禁。

**验收**　一个检查断言拒绝执行，另一个检查实际 HTTP 请求没有被隐藏工具的 schema。

[返回课程索引](README.md)
