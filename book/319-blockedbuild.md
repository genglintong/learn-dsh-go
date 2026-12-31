# 319 构建被阻止时哪些名字可以交给人决定

现在假设包管理器报告某些构建脚本被阻止。用户上一步同意获取文件，尚未决定要不要执行包附带的程序。一个待批准项必须足够具体，让用户知道将允许哪个包做什么。

在 `go` 目录运行

```sh
go run ./cmd/learn 319
go test -v ./_work -run '^Test319'
```

在 `_work/319_blockedbuild.go` 补全 `BuildNames`。先读[用例](../go/learn/319_blockedbuild_test.go)，再对照[参考实现](../go/learn/319_blockedbuild.go)。

## 先从这行诊断取数据

```text
Ignored build scripts: stock, *, fruit?, @shop/box
```

按逗号拆开得到四项。第一项 `stock` 可以请人判断。第二项是通配符，第三项也能匹配多个名字，将来另一个包可能在没有被看见的情况下得到同意。第四项是一个具体的作用域包，不能因为它带 `@` 就丢弃。期望结果是 `stock` 和 `@shop/box`。

再换成普通文字 `installing stock`。里面虽然有包名，程序并没有报告构建受阻，结果必须为空。先查固定的诊断标记，再取名字，这个顺序避免把每条安装消息都变成授权请求。

## 进阶实作　把受阻构建转成具体审批项

```sh
go run ./cmd/learn -deep 319
go test -overlay=./_deep319/overlay.json -v ./internal/plugin -run '^TestDeep319'
```

在 `_deep319/builds.go` 重建 [`BlockedBuildNames`](../go/internal/plugin/builds.go)，用[进阶测试](../go/internal/plugin/deep319_test.go)检查。

Git 依赖还有一种不同的准备阶段。打开[夹具](../tests/fixtures/plugin.json)的 `block`，看 `ERR_PNPM_GIT_DEP_PREPARE_NOT_ALLOWED` 后面给出的构建键。里面可能同时有空格、冒号和子目录，不能按第一个冒号截断。完整实现要识别这段结构，再让两路结果共用最后的筛选。

## 原版 DSH 如何缩小授权范围

[`IGNORED_BUILDS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L11-L15) 与相邻的 Git 准备模式负责找到候选。[`carriesCredential`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L21-L25) 识别带有不宜保存的身份信息的键，[`blockedBuildNames`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/build-approval.ts#L78-L83) 排除空白和通配。[课程 TS](../ts/plugin-builds.ts)与 Go 再检查地址结构。合约只用演示域名和构造出来的诊断。

做一个分层检查。把此函数返回的名单打印到纸上，然后问“到这里有哪一个脚本会运行”。答案是零。这一步连策略文件都没改，下章才记录待定状态。

[318 本地有源码为什么仍然找不到官方包](318-officialtarget.md) ← [全书目录](README.md) → [320 再次安装会把之前的拒绝冲掉吗](320-pendingbuild.md)
