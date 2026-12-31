# 268 换个模型为何强度也应该变

现在把茶价换回真实的模型选择。用户先选了一个快模型并关闭思考。第二次换成小模型，没碰强度开关。菜单旁边还显示一句推荐理由。关掉程序再打开，哪些信息应该留下？

在 `go` 目录运行

```sh
go run ./cmd/learn 268
go test -v ./_work -run '^Test268'
```

在 `_work/268_savedefault.go` 补全 `CopySelection`。先读[用例](../go/learn/268_savedefault_test.go)，再对照[参考实现](../go/learn/268_savedefault.go)。

## 先分开三个容易混淆的输入

```json
{"provider":"deepseek-official","model":"store-small"}
```

只写这两个字段，表示下次请求让适配器决定强度。加上 `"reasoningEffort":"off"`，表示用户明确要求关闭思考。给一个空字符串则属于课程拒绝的输入。用 Go 读映射时，若只写 `raw["reasoningEffort"]`，缺省与显式空值都得到空字符串，必须同时取存在性标志。

试试把整个菜单条目原样返回。测试会发现描述字段也穿过了边界。再试着把旧选择当起点，覆盖上面这两个键。上次的 `off` 仍然会被带进新对象。正确做法是从新的身份字段开始构造，只有本次真的给出强度才添加它。

## 进阶实作　只复制模型选择所需字段

```sh
go run ./cmd/learn -deep 268
go test -overlay=./_deep268/overlay.json -v ./internal/profile -run '^TestDeep268'
```

在 `_deep268/default.go` 重建 [`SelectionFrom`](../go/internal/profile/default.go)，用[进阶测试](../go/internal/profile/deep268_test.go)检查。

## 把可变映射留在入口

看 [Go 的 Selection](../go/internal/profile/default.go)。解析函数把映射缩成三个字符串。保存时 `Fields` 再创建一个新映射，并省略没有指定的字段。拿到选择的读者即使改动自己的副本，也不能改动运行中的配置。进阶测试还要求身份字段必须齐全。

```sh
go test -v ./internal/profile -run '^(TestProfileDefaults|TestDeep268Fields)$'
```

第二个检查点在文件里。分别比较 `Inherited` 和 `Override`。旧的强度可以保留在继承来源中，新覆盖却不应写入它。回到第 257 章，请求头中的实际强度还要结合 `adapterDefaults` 才能判断是用户给出还是适配器代填。

## 原版 DSH 从哪一刻读取设置

[`selection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts#L35-L43) 提取公开字段，[`currentSelection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts#L68-L74) 每次取出当前配置值再构造对象。[`saveSelection`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model/src/index.ts#L83-L92) 重新构造下一次要交给编辑器的配置。对照 [TS 的 selection 和 AgentDefaultModel](../ts/profile.ts)。课程用显式编辑器快照代替 Cordis 的动态配置包装。名称与强度的实际可用性留给第 272 章的目录校验。

[267 文件已替换就算改成功了吗](267-reactivate.md) ← [全书目录](README.md) → [269 第一次保存失败会堵住第二次吗](269-saveticket.md)
