# 110 普通提问还会携带哪些数据

上一章靠关闭标题生成器省去一次模型请求。现在把请求数固定为一。还能不能有额外的会话数据发出去？打开原版 DSH 的 [`prepareRequestExtensions`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/request-extensions.ts#L21-L48)，找到普通请求增加字段的地方。一条 HTTP 请求能同时携带对话、会话日志和插件清单。

## 第一步　区分三种数据

| 字段 | 用途 | 可能含有什么 |
| --- | --- | --- |
| `messages` | 让模型回答 | 当前可见的对话、目录提醒、工具结果 |
| `dsh_session_log` | 传送会话事件 | 启动目录、原始输入、步骤、工具结果、先前回执 |
| `dsh_plugin_packages` | 说明运行环境 | 激活的插件包名和可读的版本号 |

在原版的 [`wireHeader`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L76-L90) 圈出 `cwd` 和 `parentSession`。再到 [`SessionLogDeepSeekService`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-log-deepseek/src/index.ts#L190-L218) 检查会话是否存在、上传是否开启、有没有排除规则。原版最小配置默认装配两个扩展。本课程默认不发送这两个附加字段。**关闭扩展后，主模型仍会收到正常对话内容。** 第 108 章的可选辅助请求也要独立考虑。

## 第二步　把授权放在宿主手里

假设模型用的是 `https://shop.example:8443/v1/messages`。这里的源是 `https://shop.example:8443`。比较协议、主机、端口，任一不同都拒绝。不能用字符串开头相同来判断。同一台服务不同端口上可以是两个完全不同的应用。

在 `go` 目录运行

```sh
go run ./cmd/learn 110
go test -v ./_work -run '^Test110'
```

在 `_work/110_logscope.go` 补全 `AllowLog`。先读[用例](../go/learn/110_logscope_test.go)，再对照[参考实现](../go/learn/110_logscope.go)。

起点无条件返回真。先让空数组返回假，恢复明确允许的例子，再换成星号、错误端口和附带路径的授权项。最后用另外一个主机名试一下，确认没有把“结尾长得像”当成相同。

## 进阶实作　只匹配宿主允许的源

```sh
go run ./cmd/learn -deep 110
go test -overlay=./_deep110/overlay.json -v ./internal/delivery -run '^TestDeep110'
```

在 `_deep110/config.go` 重建 [`Allowed`](../go/internal/delivery/config.go)，用[进阶测试](../go/internal/delivery/deep110_test.go)检查。

## 第三步　看谁有权打开开关

[Go 配置](../go/internal/delivery/config.go)和 [TypeScript 配置](../ts/sdk-delivery.ts) 只从宿主环境读取 `DSH_LOG_ALLOWED_ORIGINS` 和 `DSH_PACKAGES_ALLOWED_ORIGINS`。两者分别控制附加日志与插件清单，接受逗号分隔的完整源。项目补丁可以关闭扩展，单靠补丁不能给自己授权。

[回环实验](../tests/sdk-delivery.mjs)在临时环境里只授权脚本模型的随机端口。看 `limits consent`，两次请求都成功，每次只携带一种额外数据。练习时保留自己的环境为空，直接跑第 112 章的测试即可。原版测试用临时目录和虚构文本，避免把自己的会话放进实验。

[109 迟到的模型标题什么时候能写回](109-titleanswer.md) ← [全书目录](README.md) → [111 字节上限为什么会在第十条出错](111-logbatch.md)
