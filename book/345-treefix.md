# 345 恢复了清单为何插件仍然不能用

上一章找到版本不对，已经把 `package.json` 和 `pnpm-lock.yaml` 恢复。此时读清单是旧版，打开 `node_modules` 却可能仍是新版。一个用来描述想要什么，一个装着实际执行时会读到的文件。只恢复前一份，宿主仍可能运行那个错误的版本。

在 `go` 目录运行

```sh
go run ./cmd/learn 345
go test -v ./_work -run '^Test345'
```

在 `_work/345_treefix.go` 补全 `RepairOption`。先读[用例](../go/learn/345_treefix_test.go)，再对照[参考实现](../go/learn/345_treefix.go)。

## 为什么出现两种修复命令

```sh
pnpm install --frozen-lockfile
pnpm install --config.lockfile=false
```

这两行用来读参数，不要在自己的项目里执行。第一行要求遵守已有锁文件，适合操作前有锁的配置。原先没有锁时采用第二行，避免为了修复又生成另一份新锁。旧锁为空的情况也要走第一条，是否真的能恢复要以修复命令结果为准。

## 进阶实作　把文件恢复与依赖修复分开报告

```sh
go run ./cmd/learn -deep 345
go test -overlay=./_deep345/overlay.json -v ./internal/plugin -run '^TestDeep345'
```

在 `_deep345/package_verify.go` 重建 [`repairPackageTree`](../go/internal/plugin/package_verify.go)，用[进阶测试](../go/internal/plugin/deep345_test.go)检查。

## 看清两次失败的区别

进阶用例先改坏配置，再启动[另一个 Go 进程](../go/internal/plugin/lesson_driver_test.go)。子进程先读清单，读不到可解释的旧配置就直接失败。因此在修复命令完成后才恢复文件的实现无法通过。再检查子进程记录的参数，先无锁、后有锁跑两次。

原版 DSH 在 [`warnings`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L543-L549) 分支恢复文件，随后用 [`hadLockfile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L550-L555) 选择修复参数，将目录是否已恢复写进 [`restoration`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L557-L565)。课程把这个维度单独放在 `repair`，只出现 `restored` 或 `failed`。两种情况都保留原来的安装错误。[TS 的 repair](../ts/plugin-package-verify.ts) 与 Go 一样单独等待修复结束。另看 [TestPluginPackagesThenFail](../go/internal/plugin/packages_test.go)，其中第一次安装的内容不兼容，第二次修复命令也失败，可以观察两个结果同时存在。

[344 预检通过后为什么还要查磁盘](344-confirmrelease.md) ← [全书目录](README.md) → [346 最后一次可以取消的时刻在哪](346-commitpoint.md)
