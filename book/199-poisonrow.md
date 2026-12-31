# 199 只有一行坏了，另外一行还能信吗

## 用两个不同的结果辨认恢复路径

在 `go` 目录再运行一次。请看最后两行。

```sh
go test -v -count=1 ./internal/projection -run '^TestBasketCheckpoint$'
```

[演示程序](../go/internal/projection/example_test.go)故意把第 1 号时的金额从 7 改成 99，保留合法的数字类型。版本、身份和序号都对。接着应用第 2 号的加 1，得到 100。这说明缓存的结构校验确实允许沿用这笔旧数。文件能通过类型检查，不能证明里面的金额来自原日志。

再把标题行的值从字符串改成布尔值。试着用这份记录准备会话，标题解析失败。丢开这组候选值，拿最初那四条事件从零重放，金额回到了 8。

在 `go` 目录运行

```sh
go run ./cmd/learn 199
go test -v ./_work -run '^Test199'
```

在 `_work/199_poisonrow.go` 补全 `RepairPair`。先读[用例](../go/learn/199_poisonrow_test.go)，再对照[参考实现](../go/learn/199_poisonrow.go)。

## 三种失败的责任不同

| 输入 | 处理位置 | 可查证的结果 |
| --- | --- | --- |
| 行缺少 `val` | 存储域 | 不合法的记录会被备份隔离 |
| 标题的类型不对 | 单元恢复 | 准备会话时用完整日志再试一次 |
| 日志自己缺号 | 事件校验 | 第二次仍失败，不能编出一条记录 |

## 进阶实作　用完整日志重建所有单元

```sh
go run ./cmd/learn -deep 199
go test -overlay=./_deep199/overlay.json -v ./internal/projection -run '^TestDeep199'
```

在 `_deep199/cache.go` 重建 [`Hydrate`](../go/internal/projection/cache.go)，用[进阶测试](../go/internal/projection/deep199_test.go)检查。

将 [TS 的 hydrate](../ts/projection-cache.ts) 与 [Go 的 Hydrate](../go/internal/projection/cache.go) 对读。再去 [SDK 验收](../tests/sdk-projection-cache.mjs) 搜 `complete rebuild`。我们在临时缓存里写入 147 次提问，同时破坏系统提示段、重试项或沙箱模式中的一种。修复前，两端都曾留下 147。补齐内部类型检查后，与原版一样恢复成 1。

## 原版 DSH 何时有条件重试

[`stateSchema`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/system-prompt/src/projection.ts#L23-L27) 要求系统提示段的名称和正文是字符串，顺序是数字。[`hydratePrepared`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection-cache/src/index.ts#L223-L246) 在手边有完整日志时可以丢下所有缓存再试。[`hydrate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-projection/src/index.ts#L769-L813) 把恢复结果放回活动会话的单元，并保护更新的进度。冷查询只拿到尾段时没有这个前提。SDK 的工具授权和真实对话仍由日志及当前配置决定，不能从一份可改写的列表缓存直接恢复权限。

[198 已经加过的七块钱不能加第二遍](198-rowresume.md) ← [全书目录](README.md) → [200 分支再分支，哪一条划出本代起点](200-lastseed.md)
