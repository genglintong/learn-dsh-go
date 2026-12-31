# 314 安装日志里有三条报错先信哪一条

有了回退列表，店员又问“安装失败，能不能换一个镜像试试”。假定日志里同时出现 `ENOTFOUND` 和 `E404`。一个像网络故障，一个像包不存在。哪个先出现才算数？再加一个条件，包管理器根本没有启动，日志里的文字还有多少参考价值？

在 `go` 目录运行

```sh
go run ./cmd/learn 314
go test -v ./_work -run '^Test314'
```

在 `_work/314_installfault.go` 补全 `PackageFault`。先读[用例](../go/learn/314_installfault_test.go)，再对照[参考实现](../go/learn/314_installfault.go)。

## 给错误证据排顺序

先不要解析字符串。在同一份日志上做四次实验，只改变运行器交给你的事实。

| 超出期限 | 命令不存在 | 输出中的标记 | 结论 |
| --- | --- | --- | --- |
| 是 | 是 | E404 | timeout |
| 否 | 是 | E404 | pnpm-missing |
| 否 | 否 | ENOTFOUND E404 | not-found |
| 否 | 否 | ENOTFOUND | network |

第一行是故意构造的冲突，实际运行未必会出现。把两条判断交换，它恰好能指出差异。第三行再把两个标记对调一次，结论应该不变。若按提取到的第一个字符串决定，日志里多一句提示就可能改变重试策略。

## 进阶实作　按确定的证据顺序归类失败

```sh
go run ./cmd/learn -deep 314
go test -overlay=./_deep314/overlay.json -v ./internal/plugin -run '^TestDeep314'
```

在 `_deep314/source.go` 重建 [`ClassifyInstallFailure`](../go/internal/plugin/source.go)，用[进阶测试](../go/internal/plugin/deep314_test.go)检查。

进入真实分类器。Go 用 `errors.Is(cause, fs.ErrNotExist)` 检查启动失败，允许上层给错误加过说明。剩下的规则用有顺序的切片保存。不要把诊断和正则放进一个靠遍历选第一项的 Go 字典。

查看[样例](../tests/fixtures/plugin.json)的 `failure`，专门找一条构建受阻、一条磁盘写满、一条无法识别。安装器需要为三者做出不同的后续安排。无法识别时只留下 `unknown`，不要把整段包管理器输出直接作为公开回答。

## 原版 DSH 如何做出稳定结论

[`InstallFailureFacts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-failure.ts#L8-L20) 把运行结果和文字分开建模。[`classifyInstallFailure`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-failure.ts#L37-L40) 依次检查执行期限和启动错误，再扫描 [`LOG_KINDS`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/install-failure.ts#L21-L31)，命中一条就返回。对照[课程 TS](../ts/plugin-spec.ts)和 Go 的完整表，看为什么构建受阻的诊断优先于网络词。此时我们只知道故障的类别，下一章才定位故障发生在哪里。

[313 私有软件源出错能自动换镜像吗](313-registryplan.md) ← [全书目录](README.md) → [315 访问代码托管站超时换镜像有用吗](315-registryblame.md)
