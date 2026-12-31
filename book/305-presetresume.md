# 305 重启后该恢复哪一次选择

把前面的实验串起来。安装默认值是只读货架，用户在第一句话前选了整理清单。会话关闭后，默认值又被改成无工具。换一门语言的运行时打开旧日志，模型应该收到哪张表？

在 `go` 目录运行

```sh
go run ./cmd/learn 305
go test -v ./_work -run '^Test305'
```

在 `_work/305_presetresume.go` 补全 `RecoverPreset`。先读[用例](../go/learn/305_presetresume_test.go)，再对照[参考实现](../go/learn/305_presetresume.go)。

## 先手算，再跨进程验证

| 证据 | 旧会话 | 新会话 |
| --- | --- | --- |
| 创建时会话头 | observer | empty |
| 之后的选择 | organizer | 无 |
| 当前工具 | todo_write | 无 |

先令 `id` 等于创建值。逐条回放有效选择，最后才看是否仍然缺少编号。早期会话没有记录时可以尝试当前默认值。但一条明确声明切换却没有编号的事件已经损坏，不能用“默认值”掩盖它。

进阶测试用同一段函数同时检查会话头和当前绑定。保存的创建值仍是 `store`，后来的选择使当前值成为 `gift`。若把两个变量合并，重启后虽然可能碰巧有正确工具，回看历史时却丢失了起点。

## 进阶实作　以投影恢复已有会话的选择

```sh
go run ./cmd/learn -deep 305
go test -overlay=./_deep305/overlay.json -v ./cmd/dsh -run '^TestDeep305'
```

在 `_deep305/sdk_presets.go` 重建 [`restorePreset`](../go/cmd/dsh/sdk_presets.go)，用[进阶测试](../go/cmd/dsh/deep305_test.go)检查。

## 跟着原版恢复一个代理

原版 DSH 用 [`presetForObservation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/agent.ts#L484-L489) 取得会话投影。[`composeAgent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/agent.ts#L263-L276) 把预设编号和实际挂载回调准备好。[`resume`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller/src/agent.ts#L304-L317) 之前还要检查会话身份和子代理归属。原版的控制器不需要自己逐行解析日志，投影服务已经做了那部分工作。

Go 的 `restorePreset` 和 [TypeScript 的 restorePreset](../ts/sdk-presets.ts)在课程日志上重放选择，再向当前注册表申请绑定。此处保存的是编号，进程内的旧版本引用不会跨机器保存。同名插件已换版时要区分“恢复了选择”和“恢复了全部旧实现”。

## 在仓库根目录验收

```sh
npm run build
node --test --test-name-pattern='SDK preset host ' tests/contract.mjs
```

[这组实验](../tests/sdk-preset-host.mjs)自动组合[示例补丁](../examples/presets.patch.yml)和本地模型，覆盖先选后聊、首轮前切换、对话中拒绝、普通日志、压缩日志分支与空白会话重开。再看 [原版组件实验](../tests/preset-peer.mjs) 中的 `Renew` 和 `Select`，它们使用预设服务。这里的 `lesson-controller` 是教学控制器，原版最小 SDK 并没有这套扩展调用。

[304 工具变少后怎样重写委派说明](304-presetprompt.md) ← [全书目录](README.md) → [306 为什么一个表情会把插件链接切错](306-pluginmention.md)
