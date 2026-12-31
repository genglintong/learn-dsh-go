# 257 重启后该记住上次的强度吗

周一，同一位店员连续问价，路线默认使用 `low` 和 1024。周二，维护者把默认值改成 `max` 和 4096。店员继续原会话，既没改模型也没点过强度。你希望日志仍能解释周一的请求，同时让周二的调用用上新设置。怎样兼得？

在 `go` 目录运行

```sh
go run ./cmd/learn 257
go test -v ./_work -run '^Test257'
```

在 `_work/257_defaultmarker.go` 补全 `EffortAfterResume`。先读[用例](../go/learn/257_defaultmarker_test.go)，再对照[参考实现](../go/learn/257_defaultmarker.go)。

## 先复原意图，再生成请求

把第一次的内容抄成两行。第一行是请求真的用了哪些值。第二行给代填字段打上标记。然后另拿一张纸作为下一次请求的草稿。只在草稿上删去代填项，重新读取当前提供方。不要回头修改第一次的记录。

再做反例。让店员周一明确选了 `low`，其余条件不变。第二行里强度不再有标记。恢复同一模型时，这次要保留 `low`。切换到其他模型时，旧选择也不能不经验证地沿用。基础题把路线比较放在一起，进阶题只负责从请求头取回选择，可沿 `currentSelection` 继续看待处理的模型切换。

## 进阶实作　只恢复用户做过的选择

```sh
go run ./cmd/learn -deep 257
go test -overlay=./_deep257/overlay.json -v ./cmd/dsh -run '^TestDeep257'
```

在 `_deep257/sdk_request_header.go` 重建 [`selectionOfSDKHeader`](../go/cmd/dsh/sdk_request_header.go)，用[进阶测试](../go/cmd/dsh/deep257_test.go)检查。

## 原版 DSH 怎么把事实和提议分开

原版 [`selectionOfHeader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent/src/model-selection.ts#L59-L61) 从旧头部取出明确选择。[`requestProposal`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L76-L82) 复制参数后独立去掉代填的长度和强度。[`prepareCall`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L617-L629) 再依据这一次的模型资料生成请求。[TypeScript 对照](../ts/sdk-request-header.ts) 可以先看 `headerSelection` 和 `resumeControls`。课程 SDK 的显式长度属于本次启动参数，不承诺把每个上游运行入口的临时控制持久化。

## 亲手重启两种实现

在仓库根目录装好依赖后运行下面两条命令。测试会创建独立的临时目录，保存第一次请求，关闭第一个进程，重写补丁，再启动第二个进程恢复同一会话。模型端只用本机回环服务。

```sh
npm run build
node --test --test-name-pattern="recomputes defaults" tests/contract.mjs
```

默认运行 Go 与 TS 的四种交接。按[对照说明](../docs/original-dsh.md#官方目录与有效请求)接入固定版本原版后可跑九种。验收看三处。第二次请求头原因是 `resume`，正文用新的 4096 和 `max`，没有重复的 `request/context`。只看最终回答会错过这三处差异。

[256 窗口大小和历史更新能分开吗](256-catalogwindow.md) ← [全书目录](README.md) → [258 新价格为何抹掉旧标签](258-patchorder.md)
