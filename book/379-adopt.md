# 379 同一个会话号为什么换目录就不能继续

两个项目恰好都有 `stock.txt`。恢复旧库存任务时，若先按新目录执行再检查来源，第一条读写就可能命中了另一份文件。

在 `go` 目录运行

```sh
go run ./cmd/learn 379
go test -v ./_work -run '^Test379'
```

在 `_work/379_adopt.go` 补全 `AdoptRun`。先读[用例](../go/learn/379_adopt_test.go)，再对照[参考实现](../go/learn/379_adopt.go)。

## 动手跟一次状态变化

1. **先确认这是根会话**。找到 `if child`。子任务由上级管理，直接运行可能跳过交付关系。这里把来源标志作为简化输入。
2. **读取原始目录**。找到 `if origin ==`。确认记录确实属于当前项目，也要能证明原始目录存在。不能用本次路径补上缺失证据。
3. **在写入前核对预设**。找到 `if preset !=`。未加载历史要求的预设就不能安全接管。真实运行器会在加锁以后再检查一次记录。

## 原版 DSH 在哪里做这件事

- [`assertAdoptable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L191-L208) 拒绝未组成的预设、子任务、缺少来源目录以及目录不同的历史。
- [`observeSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L256-L263) 先读取持久记录和预设投影并校验，确认会话存在后才能请求恢复。
- [`presetForSession`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle/headless/src/index.ts#L263-L268) 获得写租约后复查实际接管的状态，防止观察之后有人切换预设。

## 进阶实作　在租约保护下复查接管条件

```sh
go run ./cmd/learn -deep 379
go test -overlay=./_deep379/overlay.json -v ./cmd/dsh -run '^TestDeep379'
```

在 `_deep379/headless.go` 重建 [`validateAdoption`](../go/cmd/dsh/headless.go)，用[进阶测试](../go/cmd/dsh/deep379_test.go)检查。

复做测试 `adopts only this run`。第一次运行取得会话号，同目录恢复看到第二轮。换目录尝试第三轮，应零模型请求，归档字节保持不变。课程在租约内回放前核对来源，子会话还会在原生日志入口受到限制。

对照 [TypeScript 的 `timeline.origin`](../ts/sdk.ts) 和 Go 的 `validateAdoption`，把身份检查放在任何会修改日志的恢复动作之前。

[378 允许写入隔壁目录也要守住边界](378-grantroot.md) ← [全书目录](README.md) → [380 日志有两轮为什么终端只该看见后一轮](380-runwindow.md)
