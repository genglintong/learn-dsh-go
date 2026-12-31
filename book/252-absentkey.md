# 252 凭据没填和填错在哪一步分开

同一个商店项目里，两个开发者都打不开模型。甲没有设置自己的引用，乙复制配置时在中间多留了一个空格。应当阻止他们打开本地对话吗？如果都只返回“配置错误”，前端又怎么区分该引导补填还是重新检查格式？

在 `go` 目录运行

```sh
go run ./cmd/learn 252
go test -v ./_work -run '^Test252'
```

在 `_work/252_absentkey.go` 补全 `KeyDecision`。先读[用例](../go/learn/252_absentkey_test.go)，再对照[参考实现](../go/learn/252_absentkey.go)。

## 先判引用权限，再处理候选

把整个过程拆成四道检查。第一道只看引用名称是否在宿主允许的范围内。第二道才向相应来源取值。第三道判定原始长度。最后一道清理首尾空白并检查剩余字符。顺序很重要，若先清理再判断长度，会把没有设置与填写纯空白混在一起。

| 输入状态 | 失败阶段 | 可见结果 |
| --- | --- | --- |
| 引用越权 | 加载补丁 | `invalid_config` |
| 来源不存在或是空串 | 推理尝试 | `MISSING_CREDENTIAL` |
| 纯空白或含内部空格 | 推理尝试 | `INVALID_CREDENTIAL` |
| 首尾空白包围合法候选 | 继续处理 | 只传清理后的值 |

只在练习中构造固定的普通单词。不要用自己的凭据做断言。基础版用 `TrimSpace` 观察分支，真实实现复用[第 206 章](206-wirevalue.md)更细致的字符处理。测试还会安排一个读到未授权名字就立即失败的取值函数。

## 进阶实作　区分引用权限和凭据状态

```sh
go run ./cmd/learn -deep 252
go test -overlay=./_deep252/overlay.json -v ./internal/credentials -run '^TestDeep252'
```

在 `_deep252/credentials.go` 重建 [`ModelAccess`](../go/internal/credentials/credentials.go)，用[进阶测试](../go/internal/credentials/deep252_test.go)检查。

先让旧版思路在创建模型时返回错误。你会发现第一次 `initialize` 已经失败，根本没有机会产生 `assistant/attempt`。现在打开 [Go 的模型入口](../go/cmd/dsh/sdk_images.go)，让它把固定错误码交给 [Messages](../go/harness/messages.go)。推理时先结束这一次尝试，再由循环把本轮标成错误。这个分支不会处理附件，也不会进入网络传输。

## 原版 DSH 缺失和不合格的分界

[`resolveCredentialRef`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/index.ts#L168-L173) 读取启动环境时会剔除不存在或长度为零的输入。[`normalizeApiKey`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/credentials/credentials/src/api-key.ts#L37-L42) 再清理已提供的候选。[`missingCredential`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/index.ts#L54-L67) 与旁边的格式错误转换分别负责不同结果。原版还支持凭据服务，课程的这条 SDK 路径只用宿主指定的环境来源。

对照 [TS 的 modelAccess](../ts/credentials.ts) 和[三端实验](../tests/sdk-official-provider.mjs)里的 `stops before IO`。同一进程还有另一个可用的默认来源，但指定的引用不可用时绝不偷偷回退。四组断言都看回环请求数、终止块和本轮结束状态。错误正文保持简短，验证时只比较分类。

[251 改了一个端口还会刷新吗](251-followlisting.md) ← [全书目录](README.md) → [253 空目录能说明服务离线吗](253-catalogoffer.md)
