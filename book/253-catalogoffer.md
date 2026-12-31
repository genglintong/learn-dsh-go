# 253 空目录能说明服务离线吗

模型选择器突然只剩空白。你准备在列表长度为零时自动补上内建表。先别改代码，想想下面三次打开选择器遇到的事，哪一次才应该显示本地备用模型？

在 `go` 目录运行

```sh
go run ./cmd/learn 253
go test -v ./_work -run '^Test253'
```

在 `_work/253_catalogoffer.go` 补全 `OfferIDs`。先读[用例](../go/learn/253_catalogoffer_test.go)，再对照[参考实现](../go/learn/253_catalogoffer.go)。

## 分清状态归谁

第一位读者没有授权。第二位已经有授权，但新进程第一次读取目录就收到了 503。第三位也有授权，成功收到合法的空列表。三种情况下远端可读的模型行数都是零。只给界面传这个数，就不可能恢复正确决定。

先把 `authorized` 存在访问视图里，再用 `listed` 标记有没有取得可用的目录快照。最后才读取模型行。练习的第二种情况采用本地两行，第一种与第三种都展示零行，经过的分支却不同。

## 进阶实作　按授权和结果决定展示

```sh
go run ./cmd/learn -deep 253
go test -overlay=./_deep253/overlay.json -v ./internal/discovery -run '^TestDeep253'
```

在 `_deep253/official.go` 重建 [`Directory`](../go/internal/discovery/official.go)，用[进阶测试](../go/internal/discovery/deep253_test.go)检查。

进阶实验构造一个可替换的读取函数。一次返回错误，一次返回非空指针指向的空目录，另一次故意不给授权。让计数器记录它被调用几次。未授权时计数必须为零，另外两次均为一。随后在[目录缓存](../go/internal/discovery/cache.go)跟一下 `settled` 和 `listing`。上面说的是冷启动。已经有成功快照以后刷新失败，仍可能展示旧快照。

## 原版 DSH 的界面和会话读两份数据

[`discoverModels`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/index.ts#L114-L123) 表明即使部署只提供手写模型表，选择器仍要确认有访问权限。[`connectionOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/index.ts#L73-L84) 把提供方声明与服务返回的事实拼在一起。[`offered`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-api-key/src/index.ts#L118-L123) 所在分支只交付当前可选的模型。恢复会话则要查解析表，明确的版本拒绝还要独立处理。

在 [TypeScript](../ts/official-provider.ts) 找到 `list` 和 `policy`，把它们的返回类型抄在纸上。前者是供界面遍历的一组行，后者只回答本轮选中的那个名字能怎样发送。把前者当成白名单，会让未列出但没有明确拒绝的旧模型无法恢复。

如果你用课程的 `lesson-controller`，可通过 `models/list` 观察已初始化路线的公开元数据。原版对照走模型服务的原生接口。这里没有给原版最小 SDK 添加新的 RPC。

[252 凭据没填和填错在哪一步分开](252-absentkey.md) ← [全书目录](README.md) → [254 一次请求里三种长度谁优先](254-modellimit.md)
