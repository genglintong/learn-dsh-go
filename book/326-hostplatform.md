# 326 写了支持 Linux 就一定能加载吗

一个库存插件只支持 WSL，也就是 Windows 下运行的 Linux 子系统。读者在普通 Linux 服务器上尝试启用。两边进程看到的平台都可能叫 `linux`。如果把 WSL 直接替换成 Linux，服务器也会误入支持范围。

在 `go` 目录运行

```sh
go run ./cmd/learn 326
go test -v ./_work -run '^Test326'
```

在 `_work/326_hostplatform.go` 补全 `HostSupports`。先读[用例](../go/learn/326_hostplatform_test.go)，再对照[参考实现](../go/learn/326_hostplatform.go)。

## 先分离事实与判断

让调用方提供平台和是否处于 WSL 这两项事实，练习内部不要读机器环境。这样在任何系统都可以跑出下面的三种结果。

| 允许列表 | 当前事实 | 结果 |
| --- | --- | --- |
| linux | 普通 Linux | 直接支持 |
| wsl | 普通 Linux | 缺少证据 |
| wsl | Linux 并有 WSL 标志 | 支持 |

再加一个反例。把宿主换成 `win32`，即使调用方误传了 WSL 标志，也不该放行。最后比较没有声明范围和给出空列表，只有前者意味着不限制。

## 进阶实作　区分格式错误和平台不支持

```sh
go run ./cmd/learn -deep 326
go test -overlay=./_deep326/overlay.json -v ./internal/plugin -run '^TestDeep326'
```

在 `_deep326/compatibility.go` 重建 [`Check`](../go/internal/plugin/compatibility.go)，用[进阶测试](../go/internal/plugin/deep326_test.go)检查。

## 第一个名字匹配时仍要继续读

把清单换成 `["linux", "nonsense"]`。第一项命中，第二项拼错了。进阶实现先遍历完整清单，遇到未知名字返回 `ErrManifest`。只有清单本身合法且没有命中，才返回 `ErrPlatform`。界面可以据此告诉使用者应该修清单还是换环境。

原版 DSH 的 [`NODE_PLATFORMS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/bundle-platform.ts#L4-L6) 使用 Node 的词汇。对照 [Go 的 Platform](../go/internal/plugin/inventory.go)，找出 `windows` 和 `solaris` 被翻译成什么。[`assertBundlePlatform`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/bundle-platform.ts#L27-L32) 先验证整个数组，[`isWsl`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/bundle-platform.ts#L33-L35) 在需要时才使用额外事实。[TS 的同名函数](../ts/plugin-compatibility.ts)也逐项处理。进阶用例从[共享数据](../tests/fixtures/compatibility.json)取输入，因此在一台机器上就能练习不同平台的决策。这些注入事实的测试没有启动其他操作系统。

[325 把开关拨回去为什么少了一行](325-togglepatch.md) ← [全书目录](README.md) → [327 预发布版本落在允许区间里吗](327-releasewindow.md)
