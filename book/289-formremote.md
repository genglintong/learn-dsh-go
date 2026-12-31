# 289 怎样让调用者知道该刷新还是改输入

界面只收到“保存失败”。如果分数是 21，应该提示输入范围。如果另一人刚写了新配置，应该展示最新值，请用户决定怎么合并。把两者都改成自动重试，会有什么后果？

在 `go` 目录运行

```sh
go run ./cmd/learn 289
go test -v ./_work -run '^Test289'
```

在 `_work/289_formremote.go` 补全 `FormReply`。先读[用例](../go/learn/289_formremote_test.go)，再对照[参考实现](../go/learn/289_formremote.go)。

## 让错误指导下一步

| 结果 | 调用者可以做什么 |
| --- | --- |
| `gateway/bad-request` | 检查请求是否缺少页面名 |
| `settings/rejected` | 检查字段、类型和写入权限 |
| `settings/conflict` | 读最新页面，展示差异后决定是否再提交 |
| `gateway/internal` | 检查服务是否仍存在，重新读取后确认保存结果 |
| 新描述 | 以服务返回的脱敏快照刷新控件 |

成功时也不能直接把刚才发出去的对象显示出来。继承层、缺省和只写字段都需要重新处理。失败时更不能把原始输入或文件路径附在错误上。

## 进阶实作　把版本冲突交还给调用者

```sh
go run ./cmd/learn -deep 289
go test -overlay=./_deep289/overlay.json -v ./internal/settings -run '^TestDeep289'
```

在 `_deep289/controller.go` 重建 [`Write`](../go/internal/settings/controller.go)，用[进阶测试](../go/internal/settings/deep289_test.go)检查。

## 让两个真实会话验证一次保存

在仓库根目录执行以下命令。实验只启动回环服务和临时配置目录。

```sh
npm run build
node --test --test-name-pattern='SDK settings host ' tests/contract.mjs
```

打开 [跨进程测试](../tests/sdk-default-model.mjs)。先用旧默认模型问一次。按版本 0 替换默认模型，观察到版本 1。再次提交版本 0 得到冲突，返回的 `expected` 为 0，`actual` 为 1。旧会话继续提问，另开一个会话再问，回环服务看到的模型顺序应为旧、旧、新。最后在外面改文件，确认下次保存也能发现冲突。

## 原版 DSH 哪一层提供这些动作

从 [`SettingsController`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/settings-controller/src/index.ts#L76-L87) 进入 [`write`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/settings-controller/src/index.ts#L187-L202)，读失败分支的 [`rejected`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/settings-controller/src/index.ts#L257-L268)，再读成功分支的 [`namespaceView`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/settings-controller/src/index.ts#L203-L213)。原版由 Typert 挂载服务。课程沿用已有的本地 `lesson-controller`，把四个动作装到 [Go](../go/cmd/dsh/sdk_settings.go) 和 [TypeScript](../ts/sdk-settings.ts) 的 JSON-RPC 入口，只暴露默认模型这一页。它们是教学宿主扩展，不能拿这些方法名去断言原版最小 SDK 支持相同的线协议。

[原版组件实验](../tests/settings-peer.mjs) 直接调用固定版本控制器的方法，用临时目录和注入的文本打开器检查成功与取消。课程没有远程启动本机编辑器，也没有让模型取得设置写入工具。

[288 旧设置怎样只导入一次](288-legacyform.md) ← [全书目录](README.md) → [290 插件列表错在第几层](290-presetshape.md)
