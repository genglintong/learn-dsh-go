# 304 工具变少后怎样重写委派说明

上一章的执行权限正确了，模型仍可能收到一句过时的提示，建议它使用已经收回的 `subagent_fork`。提示和执行表由两段不同的代码构造，需要用一份输入同时检查两边。

在 `go` 目录运行

```sh
go run ./cmd/learn 304
go test -v ./_work -run '^Test304'
```

在 `_work/304_presetprompt.go` 补全 `PresetDelegates`。先读[用例](../go/learn/304_presetprompt_test.go)，再对照[参考实现](../go/learn/304_presetprompt.go)。

## 沿着名字找到提供方

| 启动方式 | 交给模型的名字 | 共享提示段 |
| --- | --- | --- |
| spawn | subagent | tool:subagent |
| fork | subagent_fork | tool:subagent |

先把两种启动方式都装在宿主上，再让预设只保留第一种。模拟一次错误做法，把 `spawn` 放进允许列表。到了模型工具表里这项找不到，正常的委派也消失了。改用 `subagent` 后再看说明，若只是保留整段，第二种名称还会残留。

现在用可用成员重新拼接说明。剩下一个就写一个，两个都没有才移除整段。进阶测试还带上一组后台任务工具，确认 `tool:jobs` 不会因为没有叫 `jobs` 的工具就被误删。

## 进阶实作　按实际可用成员生成分组提示

```sh
go run ./cmd/learn -deep 304
go test -overlay=./_deep304/overlay.json -v ./cmd/dsh -run '^TestDeep304'
```

在 `_deep304/sdk_presets.go` 重建 [`applyPreset`](../go/cmd/dsh/sdk_presets.go)，用[进阶测试](../go/cmd/dsh/deep304_test.go)检查。

## 提示应该由谁生成

在原版 DSH 的委派工具里，[`toolName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L162-L166) 与提供方分开配置。注册工具时用 [`DELEGATION_SECTION`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L218-L224) 指定同一段说明，回调收到 [`available`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L220-L225) 后才生成文字。新增或撤销某个成员时，提示有依据随之变化。

课程 [Go 的模块映射](../go/internal/preset/host.go)和 [TypeScript 的 hostModules](../ts/sdk-presets.ts)仅接纳已经实现的两种名称配对。一个自称委派工具的扩展无权把任意名称塞进许可表。

最后检查[双端父子用例](../tests/sdk-preset-host.mjs)。本地模型发出一次真实工具请求，子代理独立向回环服务发出下一次请求。父子各自只有 `read`、`subagent`，角色提示都存在，说明里都没有 `subagent_fork`。只检查父请求无法覆盖继承代码。

[303 不把工具列给模型就够了吗](303-presettools.md) ← [全书目录](README.md) → [305 重启后该恢复哪一次选择](305-presetresume.md)
