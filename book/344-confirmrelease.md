# 344 预检通过后为什么还要查磁盘

管理器查到 `fruit@2.0.0` 可以运行，命令也以零退出。打开实际安装目录，版本却是 1.0.0。只看查询答复和退出码，两条信息都没错，用户要求的升级却没有发生。

在 `go` 目录运行

```sh
go run ./cmd/learn 344
go test -v ./_work -run '^Test344'
```

在 `_work/344_confirmrelease.go` 补全 `ExpectedRelease`。先读[用例](../go/learn/344_confirmrelease_test.go)，再对照[参考实现](../go/learn/344_confirmrelease.go)。

## 先把预期和实际值分开

为更新请求保存预期包名和精确版本。读实际清单时另开一组变量，别直接用实际值覆盖前面的期望。名字或版本不一致先报告身份不符。二者都相同，再看有没有 `dsh.bundle` 声明。普通依赖也能成功安装，却没有可供宿主装配的功能。

把包名相同、版本错误的样例也改成没有声明。身份错误应该优先，先解决装到哪一个包的问题。

## 进阶实作　核对真正装入的包和组件

```sh
go run ./cmd/learn -deep 344
go test -overlay=./_deep344/overlay.json -v ./internal/plugin -run '^TestDeep344'
```

在 `_deep344/package_verify.go` 重建 [`verifyPackageFiles`](../go/internal/plugin/package_verify.go)，用[进阶测试](../go/internal/plugin/deep344_test.go)检查。

## 内部模块也会提出要求

在进阶测试最后，直接依赖 `extra` 仍是正确的版本。现在把它的补丁换成引用 `price`，在包内再放一份 `price/package.json`，声明要求 `engines.dsh >=9`。当前宿主不能满足，预期结果是 `incompatible-version`。只验证最外面一层就会误放行。

原版 DSH 在操作前用 [`namedSpecManifest`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L182-L195) 尝试取到初步要求。执行后又用 [`expected`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L496-L516) 检查落盘结果，继续从 [`bundleComponentManifests`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L518-L528) 查实际引用。Go 可沿 [directFiles 和 checkMembers](../go/internal/plugin/package_verify.go) 阅读，另看 [TS 的 verify](../ts/plugin-package-verify.ts)。实验查直接依赖和包内声明实际指向的模块，无法据此断言任意传递依赖都能在所有宿主上运行。

[343 安装命令成功后到底装了谁](343-installedid.md) ← [全书目录](README.md) → [345 恢复了清单为何插件仍然不能用](345-treefix.md)
