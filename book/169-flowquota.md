# 169 拒绝一次请求，会用掉最后的名额吗

## 一张被退回的申请不该占掉唯一机会

接上一章。并发上限是 1，成员完成后还可以启动下一个。现在把一生能启动的成员总数也设为 1。这次先提交不支持的单价约束，捕获错误后，用合法的规则再询价一次。第二次应该成功吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 169
go test -v ./_work -run '^Test169'
```

在 `_work/169_flowquota.go` 补全 `MemberNumbers`。先读[用例](../go/learn/169_flowquota_test.go)，再对照[参考实现](../go/learn/169_flowquota.go)。

## 写两列编号再动代码

| 请求号 | 输入 | 成员号 | 脚本收到 |
| --- | --- | --- | --- |
| 1 | 对整数要求不支持的 `minimum` | 无 | `UNSUPPORTED_SCHEMA` |
| 2 | 合法的询价 | 1 | 第一个成员的结果 |
| 3 | 再问库存 | 无 | `AGENT_CAP` |

原先我们直接拿脚本的请求号当成员序号。第一张申请被拒以后，下一张编号已经是 2，立刻撞上总数限制。另一种修法也有坑。若把所有序号都退回 1，会把第二份答案送给第一份已经结束的等待。

1. 让每次请求都有自己的答复位置。练习里用切片下标表示，零值表示还没有获得成员号。
2. 只在规则通过且仍有余量时递增 `started`。排队的工作已经占用总额，执行结束只归还并发位置。
3. 到真实函数保留 `ticket` 与 `Seq` 两个值。成员 1 的答案要发给请求 2。连续重复一个请求号还应判定为无效输入。

## 原版 DSH 的顺序给出答案

在 [`assertObjectJsonSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L259-L276) 看到结构检查，再回到 [`maxTotalAgents`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/runtime.ts#L161-L177)。先读参数、再查上限、然后递增编号，最后才等空位。沿 [`startChild`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/workflow-ptc/src/host.ts#L215-L225) 找到真正创建会话的路径。脚本层的失败不应该留下虚构的孩子。

## 进阶实作　把答复编号与成员编号拆开

```sh
go run ./cmd/learn -deep 169
go test -overlay=./_deep169/overlay.json -v ./internal/workflow -run '^TestDeep169'
```

在 `_deep169/engine.go` 重建 [`reserve`](../go/internal/workflow/engine.go)，用[进阶测试](../go/internal/workflow/deep169_test.go)检查。

在 [Go 引擎](../go/internal/workflow/engine.go) 找 `admissions.reserve` 与 `answer.member`，对照 [TS 引擎](../ts/workflow.ts) 的 `tickets`。课程把校验留在宿主，所以要显式保存两套编号。运行[三方实验](../tests/sdk-workflow.mjs)里的 `admission charges only validated schemas`，检查唯一一条 `agent-start` 的编号和标签。

[168 只有两个空位，第三个子任务去哪等](168-flowslots.md) ← [全书目录](README.md) → [170 第二件商品先到了，谁能继续下一步](170-flowlane.md)
