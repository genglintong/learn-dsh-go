# 315 访问代码托管站超时换镜像有用吗

同一个安装过程可能先从软件源查元数据，再从代码托管站下载源码。两次连接都有可能超时。把查元数据的镜像换掉，能修好第二台机器上的故障吗？

在 `go` 目录运行

```sh
go run ./cmd/learn 315
go test -v ./_work -run '^Test315'
```

在 `_work/315_registryblame.go` 补全 `MirrorRetry`。先读[用例](../go/learn/315_registryblame_test.go)，再对照[参考实现](../go/learn/315_registryblame.go)。

## 做一组只移动主机名的实验

输入都属于 `network`，源码所在主机都是 `git.example.org`。先给出这两行。

```text
request git.example.org
error mirror.example.org
```

如果用 `strings.Contains(log, host)` 搜整段文字，第一行就会让你以为托管站出了错。其实只有第二行报告了错误。先按换行分开，在同一行找诊断和主机名。这个例子允许考虑其他镜像。

再把第二行改为 `error git.example.org`。这一次，出现故障的正是声明指定的主机。保留原来的镜像也无法改变下载地址，换源会增加一次不必要的访问。第三次把故障类别改成 `integrity`，不再需要猜哪一个请求报错，校验问题应当独立处理。

## 进阶实作　找出应该负责这次失败的主机

```sh
go run ./cmd/learn -deep 315
go test -overlay=./_deep315/overlay.json -v ./internal/plugin -run '^TestDeep315'
```

在 `_deep315/source.go` 重建 [`AttributeFailure`](../go/internal/plugin/source.go)，用[进阶测试](../go/internal/plugin/deep315_test.go)检查。

进阶实现返回三种结论。`registry` 表示可以向下一个软件源求证，`spec-host` 表示声明自己的目标主机被点名，`other` 表示该故障没有换源资格。给压缩包主机换成大写，仍应识别为相同主机。普通注册表声明不携带独立的源码主机。

## 原版 DSH 真的决定重试的地方

先读 [`NEXT_REGISTRY_KINDS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L79-L82)。完整表还包括包未找到、版本未匹配。[`attributeFailure`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/registry.ts#L92-L98) 在 Git 或归档声明上逐行检查。最后到 [`attempts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L945-L953) 看调用者，先记尝试，再检查列表里还有没有下一项、任务是否取消、故障是否属于软件源。

[课程 TS](../ts/plugin-spec.ts)和 Go 复现了分类和归因。这里仍然是一套从诊断文字作判断的启发式规则。两种输入的合约只能证明归因的行为，无法证明真实网络的拓扑。

[314 安装日志里有三条报错先信哪一条](314-installfault.md) ← [全书目录](README.md) → [316 为什么候选版本十一排在二前面](316-nextrelease.md)
