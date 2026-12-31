# 320 再次安装会把之前的拒绝冲掉吗

上章的输出再次出现。`stock` 之前已经被允许，`box` 上一次被明确拒绝，这次只有 `fruit` 第一次出现。若用本次诊断覆盖整个策略表，过去两次决定都会被重置。更坏的情况是把“拒绝”和“还没决定”合并，让同一个请求每次安装都打扰用户。

在 `go` 目录运行

```sh
go run ./cmd/learn 320
go test -v ./_work -run '^Test320'
```

在 `_work/320_pendingbuild.go` 补全 `MergeBuildQueue`。先读[用例](../go/learn/320_pendingbuild_test.go)，再对照[参考实现](../go/learn/320_pendingbuild.go)。

## 分开记住名字和值

1. 复制当前表。`stock` 和 `box` 都在表里，后者的值即使是拒绝也占一个位置。
2. 在复制出的表中判断 `_, known := out[name]`。只有不存在的键才加入，并写成待定。
3. 再让 `fruit` 出现一次。这时它已经出现在新表中，不能新增第二个请求。最终有三个键，待定列表里只有一个新名字。

把查询改成“是否同意”试试。第一次处理 `box` 时你就会覆盖掉拒绝。这里要问的是有没有历史决定，布尔值本身回答不了这个问题。

## 进阶实作　读回策略并只追加未知项目

```sh
go run ./cmd/learn -deep 320
go test -overlay=./_deep320/overlay.json -v ./internal/plugin -run '^TestDeep320'
```

在 `_deep320/builds.go` 重建 [`RecordPendingBuilds`](../go/internal/plugin/builds.go)，用[进阶测试](../go/internal/plugin/deep320_test.go)检查。

真实文件叫 `pnpm-workspace.yaml`。进阶用例多放一个旧的待定项 `pear`。连续执行两次后，等待队列始终是 `pear、fruit`，原来两个布尔值保持不变。现在再跑 `go test ./internal/plugin -run 'TestPlugin(Policy|Stale)'`，调试一个键重复或引用了别处节点的文档。坏文档必须返回错误，原文件内容逐字节保留。

## 原版 DSH 把决定写到哪

[`readPolicy`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L28-L41) 从 YAML 文档取 `allowBuilds`，检查映射、锚点和别名。[`pending`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L45-L50) 单独列出仍需答复的键，[`recordPendingBuilds`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L63-L71) 只写未知项目。原版按读入时已有的键筛选，本次新增的同名项可能在返回列表中重复。Go 和[课程 TS](../ts/plugin-builds.ts)还会把本轮刚加入的键登记好。

待定在文件里是一个指定字符串，同意与拒绝则是布尔值。不要用字符串的“非空”判断能否运行，否则待定也会变成同意。

[319 构建被阻止时哪些名字可以交给人决定](319-blockedbuild.md) ← [全书目录](README.md) → [321 点击批准前另一人改了策略怎么办](321-builddecision.md)
