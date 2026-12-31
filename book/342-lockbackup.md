# 342 原本没有锁文件该怎样恢复

换一个软件源重试以前，先去看第一条命令留下了什么。它可能已写入 `package.json`，还把一个全新的 `pnpm-lock.yaml` 放到目录里。第二次运行若把这些半成品当起点，最终成功也可能引进一个根本没有请求过的依赖。

在 `go` 目录运行

```sh
go run ./cmd/learn 342
go test -v ./_work -run '^Test342'
```

在 `_work/342_lockbackup.go` 补全 `RestoreAction`。先读[用例](../go/learn/342_lockbackup_test.go)，再对照[参考实现](../go/learn/342_lockbackup.go)。

## 没有文件与空文件

把现场缩成两个字符串指针。旧指针为空，说明原来没有文件。旧指针指向空串，说明有文件且长度为零。直接用空串代表这两种情况，遇到新生成的锁文件时就不知道该清除还是写回空内容。

| 之前 | 现在 | 应怎样恢复 |
| --- | --- | --- |
| 不存在 | 新锁 | 移除新锁 |
| 空文件 | 新锁 | 写回空内容 |
| 旧锁 | 新锁 | 恢复原文 |
| 旧锁 | 旧锁 | 保持 |

## 进阶实作　恢复清单和锁文件原来的形态

```sh
go run ./cmd/learn -deep 342
go test -overlay=./_deep342/overlay.json -v ./internal/plugin -run '^TestDeep342'
```

在 `_deep342/package_verify.go` 重建 [`restore`](../go/internal/plugin/package_verify.go)，用[进阶测试](../go/internal/plugin/deep342_test.go)检查。

## 恢复范围先说清楚

进阶题对同一份临时清单做三次破坏，每次连锁文件也一起改。修完后重新取快照，比较是否存在和全部字节。Go 用空切片与 `nil` 表达两种状态，单独调用 `bytes.Equal` 无法分辨二者，先看存在性再比内容。

原版 DSH 的 [`RESTORED_FILES`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L101-L104) 明确列出两份文件。[`readRestoredFiles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1299-L1306) 先取快照，[`restoreFiles`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1309-L1314) 按照原状态选择重写或移除。对照 [TS 的 restore](../ts/plugin-package-verify.ts)，其中 `undefined` 与空字符串的角色分别是什么？

上个单元写入的构建许可在另一份策略里。申请批准和安装失败可以同时成立。这里只承诺恢复这两份文件，真正的依赖目录是否也恢复，要到第 345 章另外验。

[341 上一个安装进程真的退出了吗](341-runrecord.md) ← [全书目录](README.md) → [343 安装命令成功后到底装了谁](343-installedid.md)
