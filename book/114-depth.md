# 114 子任务还能继续派活吗

## 第 21 章的孩子也想找帮手

根任务让 `price` 核实报价，`price` 想再叫 `math` 计算总价。工具列表里明明有 `subagent`，第二次调用仍然失败。先记下两个问题。是谁数错了层数？为什么不能把最深一层的工具直接藏起来？

在 `go` 目录运行

```sh
go run ./cmd/learn 114
go test -v ./_work -run '^Test114'
```

在 `_work/114_depth.go` 补全 `NextDepth`。先读[用例](../go/learn/114_depth_test.go)，再对照[参考实现](../go/learn/114_depth.go)。

## 先给每一次调用写一张小票

1. 在纸上画 `lead → price → math`，根旁写 0。`price` 接单时是第 1 层。它的每一次模型请求都属于这同一个任务，模型多答一轮不会让深度变成 2。
2. 轮到 `price` 派活，计算 `next = current + 1`。默认上限为 1，尝试进入第 2 层会得到 `DEPTH_EXCEEDED`。若先检查 `current > limit` 就会多放一层。
3. 在 Go 中用 `*int` 区分“没写配置”和“明确写了 0”。先设置默认值，再用共享值和工具值覆盖。实验把交由提供方处理编码成内部值 `-1`，配置文件实际写 `provider-managed`，不能在 YAML 直接填负数。

| 当前层 | 共享值 | 工具值 | 下一层 | 应观察到 |
| --- | --- | --- | --- | --- |
| 0 | 0 | 省略 | 1 | 根也不能派活 |
| 1 | 1 | 2 | 2 | 允许 math 启动 |
| 2 | 2 | 省略 | 3 | math 仍能回答，拒绝再派人 |

## 看清原版 DSH 的两次判断

[`delegationDepthOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/depth.ts#L29-L38) 从持久头和运行参数中取较深的值。重开价格助手不会给它重新发一份根预算。[`resolveMaxDepth`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/index.ts#L248-L254) 负责选择上限，[`resolveChildDepth`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/child-agent.ts#L49-L58) 在创建前检查越界。模型能请求这个工具，才有机会拿到带当前层数的明确错误并自己完成计算。

读 [Go 的调用入口](../go/cmd/dsh/sdk_spawn.go)，把深度检查、保留名字、写父目录三行依次圈出来。拒绝时不能把名字留在目录。课程在打开 V4 子会话时核对持久层数与目录路径，层数矛盾就拒绝接管。原版还能接受单独传入的更深运行参数。[TS 的配置入口](../ts/sdk-tree.ts)使用可选属性表述相同的优先级。

## 进阶实作　从三处配置找出有效上限

```sh
go run ./cmd/learn -deep 114
go test -overlay=./_deep114/overlay.json -v ./internal/agenttree -run '^TestDeep114'
```

在 `_deep114/tree.go` 重建 [`Max`](../go/internal/agenttree/tree.go)，用[进阶测试](../go/internal/agenttree/deep114_test.go)检查。

## 用真实子进程查证

在仓库根目录运行。模型应答由本机脚本按输入生成，无需个人密钥。

```sh
npm run build
node --test --test-name-pattern='SDK nested .* (delegates twice|counts the root|defaults to one|tool depth|accepts provider)' tests/contract.mjs
```

打开[配置样例](../examples/nested.patch.yml)和[场景](../tests/sdk-nested.mjs)。`ask-math` 的请求仍带有派活工具，但新请求 `ask-more` 从未抵达模型。把测试里的上限改成 3，再走一遍，应该能看到第三个不同的子会话。

[113 怎样列清插件又不暴露安装路径](113-packages.md) ← [全书目录](README.md) → [115 两位同名助手怎样找到彼此](115-agentpath.md)
