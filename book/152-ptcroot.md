# 152 模型只看到一个工具，读文件的能力去了哪里

## 先数一次模型真正发了几个请求

前面导出会话时，你看到了一条条工具记录。现在反过来做。给一个新会话两份小文件，单价是 7，数量是 6。要求它把两个数相乘，模型只发起一次工具调用。先别急着实现乘法，猜一猜日志里应该有几个编号。

在 `go` 目录运行下面这个本地实验。它在临时工作区写两个数字，启动 Go SDK 进程，模型由回环 HTTP 服务扮演，不需要配置外部账号。

```sh
go test -count=1 -v ./cmd/dsh -run '^TestProgramBoundary$'
```

对照[脚本和事件监听器](../go/cmd/dsh/sdk_ptc_test.go)。模型先发起 `total`，程序发起 `total:ptc:1` 和 `total:ptc:2`，宿主依次回填，下一次模型请求只收到 `42`。这里的宿主就是运行 Agent 的 Go 进程。它让程序提出 IO 请求，自己掌握执行权。把一小段程序当成调用工具的入口，原版称为 Programmatic Tool Calling，简称 PTC。

在 `go` 目录运行

```sh
go run ./cmd/learn 152
go test -v ./_work -run '^Test152'
```

在 `_work/152_ptcroot.go` 补全 `PublicEntry`。先读[用例](../go/learn/152_ptcroot_test.go)，再对照[参考实现](../go/learn/152_ptcroot.go)。

## 把原来的表留给谁

1. 在纸上画两栏。左边列出模型能直接写进调用里的名字，右边列出宿主已经登记好的名字。普通模式两栏都可以有 `read`。
2. 打开[示例补丁](../examples/ptc.patch.yml)。读文件和读图仍然开启，关闭的是对外登记工具的原有入口。加入程序运行时和新注册表后，左侧只剩 `run_code`。右侧的 `read` 改由程序里的 `tools.read` 发起。
3. 试让两个入口同时生效。模型可以绕过程序直接请求文件，会使本章的前提失效。小函数返回空切片表示配置冲突，实际加载器在启动时拒绝。配置正确时，绕过入口直接请求 `read` 得到 `UNKNOWN_TOOL`。

## 原版 DSH 在哪一步固定能力

[`PtcToolRegistry`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/index.ts#L36-L43) 用两套视图。[`getAll`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/index.ts#L92-L100) 只列出公开入口，[`mountRoot`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/index.ts#L168-L185) 把使用方法写进系统提示。沿着 [`declaredBindings`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/index.ts#L196-L203) 找到以工具步骤为键的弱映射，想一想如果提示生成后又拿下一步的工具表执行，刚刚消失的权限或新出现的能力会造成什么混乱。

## 进阶实作　选择唯一的根注册表

```sh
go run ./cmd/learn -deep 152
go test -overlay=./_deep152/overlay.json -v ./internal/ptc -run '^TestDeep152'
```

在 `_deep152/config.go` 重建 [`Valid`](../go/internal/ptc/config.go)，用[进阶测试](../go/internal/ptc/deep152_test.go)检查。

对照 [Go 的 publicRegistry](../go/cmd/dsh/sdk_ptc.go) 和 [TS 的 ProgramOwner.registry](../ts/ptc.ts)。两端都把本步已经解析好的工具交给闭包。读者只需用 Go 就能走完实验，程序输入仍采用原版的 TypeScript 语法。下面几章先写提示，再分开处理执行、记录和恢复。

[151 文件只差最后一个字节还能交付吗](151-zipfinish.md) ← [全书目录](README.md) → [153 让程序知道 read 需要什么参数](153-ptctype.md)
