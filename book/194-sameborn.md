# 194 同名的购物篮还是昨天那个吗

## 在同一位置又建了一个篮子

把昨天的 `demo` 删掉，今天在同名目录创建一个空篮子。缓存还留着昨天的标题和 7 元。如果代码只检查文件是否存在，新篮子会在第一次打开时就凭空多出 7 元。这里要判断的是这份记录还属于哪一次创建。

从[样本](../tests/fixtures/checkpoint.json)抄出两处。日志头的 `createdAt` 是 23，起点是 `/example`，`isSeeded` 是假。缓存的 `identity` 也记了这三样。文件名已经帮你选中了一个候选，接着还要查它的来源。

在 `go` 目录运行

```sh
go run ./cmd/learn 194
go test -v ./_work -run '^Test194'
```

在 `_work/194_sameborn.go` 补全 `SameGeneration`。先读[用例](../go/learn/194_sameborn_test.go)，再对照[参考实现](../go/learn/194_sameborn.go)。

## 让三个判断各失败一次

1. 只把右边的创建时刻改成 24。这模拟同名重建，查询应该未命中。
2. 时刻还原，目录改成 `/other`。注意我们读的是创建时的目录。后来通过工具把当前目录切到别处，这个头不会跟着改。
3. 把目录还原，只改 `Seeded`。真表示该会话开头继承了另一份日志的一段历史。它跟从空白开始的会话有不同的恢复条件。

Go 里直接比较两个 `LogBirth` 也可以。练习特意分三句，是为了把它们和完整日志头里的其他字段区分开。把格式版本也塞进这个类型会妨碍稍后单独处理升级。

## 原版 DSH 分开核对的理由

[`checkpointIdentity`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/spec.ts#L52-L58) 允许老记录少带一些字段。[`lifecycleIdentityOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L406-L414) 从头里提取无需展开正文就能知道的信息。[`lifecycleIdentityMatches`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L463-L470) 核对来源，缺失的继承标志按假处理。创建时刻缺失则连记录外形都过不了。

## 进阶实作　判断两个头的来源

```sh
go run ./cmd/learn -deep 194
go test -overlay=./_deep194/overlay.json -v ./internal/projection -run '^TestDeep194'
```

在 `_deep194/registry.go` 重建 [`sameLife`](../go/internal/projection/registry.go)，用[进阶测试](../go/internal/projection/deep194_test.go)检查。

在 [TS 的读取流程](../ts/projection-cache.ts) 找到 `get`，再看 [Go 的 get 与 base](../go/internal/projection/cache.go)。前者先排除不同来源，后者还会为重放追加条件。试把同一个分支的继承长度从 1 改到 2，保持其余字段不变。这层检查应该继续相等，涉及继承历史的计算要在第 200 章另做判断。

[193 价签没写过，怎样保存这个事实](193-rowstamp.md) ← [全书目录](README.md) → [195 同屏两列数字能保证新到哪一条](195-publiccut.md)
