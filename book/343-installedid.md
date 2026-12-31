# 343 安装命令成功后到底装了谁

子进程报告安装成功，接下来要把哪一个名字放进启用列表？管理员输入的可能是本地压缩包 `stock.tgz`，里面声明的名称却叫 `fruit`。用压缩包文件名当包名会把下一步引到错误的目录。

在 `go` 目录运行

```sh
go run ./cmd/learn 343
go test -v ./_work -run '^Test343'
```

在 `_work/343_installedid.go` 补全 `ChangedDependency`。先读[用例](../go/learn/343_installedid_test.go)，再对照[参考实现](../go/learn/343_installedid.go)。

## 从直接依赖找变化

原来只有 `pear=1`。第一次运行以后多了 `fruit=2`，唯一变化是 `fruit`。第二次什么都没变，但请求明确指向已存在的 `pear`，说明可能是同版重装。第三次同时把 `pear` 变成 2，又新增 `fruit`，现在有两个候选，必须停止。

比较时遍历新的直接依赖表，按名称检查旧值。位于依赖树深处的库可能很多，它们不会自动成为当前配置的插件。旧包被移除也不能算成新装的目标。

## 进阶实作　识别唯一目标并拒绝歧义

```sh
go run ./cmd/learn -deep 343
go test -overlay=./_deep343/overlay.json -v ./internal/plugin -run '^TestDeep343'
```

在 `_deep343/package_verify.go` 重建 [`installedName`](../go/internal/plugin/package_verify.go)，用[进阶测试](../go/internal/plugin/deep343_test.go)检查。

## 一份可以说明歧义的报错

进阶用例把输入组装成 `manifestView`。先构造两个映射，找出所有值发生变化的键。如果恰好一个，直接返回。如果没有变化，只有已经知道包名且它还在清单里才可返回那个名字。其余返回 `ambiguous-install`。

原版 DSH 在尝试前用 [`specPackageName`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1024-L1031) 记下可确认的身份，成功后用 [`installed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1119-L1125) 对比依赖。找到唯一 [`target`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1126-L1131) 后继续检查该目录是不是可用的包。读 [TS 的 installedName](../ts/plugin-package-verify.ts)，比较它和 Go 怎样表达找不到身份的情况。将额外变化写进[命令模拟器](../tests/plugin-offline.mjs) 的 `multi` 场景，能看到外层安装逻辑在拒绝后恢复原来的清单。

[342 原本没有锁文件该怎样恢复](342-lockbackup.md) ← [全书目录](README.md) → [344 预检通过后为什么还要查磁盘](344-confirmrelease.md)
