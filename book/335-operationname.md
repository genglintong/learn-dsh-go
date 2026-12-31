# 335 操作失败时日志能写原始输入吗

在自己的终端里敲了一次本地插件目录，结果安装失败。若把原始请求直接拼进诊断事件，机器目录、项目名和私人文件也可能进入导出的排障记录。管理员真正需要关联的是哪一次操作、进行到哪一步、最终结果如何。

在 `go` 目录运行

```sh
go run ./cmd/learn 335
go test -v ./_work -run '^Test335'
```

在 `_work/335_operationname.go` 补全 `ReportedPackage`。先读[用例](../go/learn/335_operationname_test.go)，再对照[参考实现](../go/learn/335_operationname.go)。

## 只保留能确认的名称

把三种输入分别送进去。`@shop/fruit@1.2.0` 可以取得注册表包名 `@shop/fruit`。`../fruit` 是目录，不能取末尾那一段冒充注册表包。含空格的非法名称也不展示。

练习只演示识别包名这一件事，去掉版本再校验可见字符。真实代码还要先用之前的[安装说明解析器](309-pluginaddress.md)验证整段输入。先剪掉后面的内容可能把坏说明误当好包名。

## 进阶实作　把内部目标投影成可公开名称

```sh
go run ./cmd/learn -deep 335
go test -overlay=./_deep335/overlay.json -v ./internal/plugin -run '^TestDeep335'
```

在 `_deep335/manager.go` 重建 [`identity`](../go/internal/plugin/manager.go)，用[进阶测试](../go/internal/plugin/deep335_test.go)检查。

## 操作没有目标还能追踪吗

原版 DSH 的 [`installOperationTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L297-L302) 只为注册表类型发出名称。[`operationTarget`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1472-L1478) 在处理单个实例时会用实际条目验证编号。进阶题里的 `include:unknown` 看起来很像合法实例，但它在加载器中不存在，不能原样回显。反过来，`include:managed` 有证据，所以可以返回。

继续追到 [`reportOperation`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L1456-L1469)，同一操作的开始和结束共享操作编号，末尾可以只带应用结果与错误类别。对照 [TS 管理器](../ts/plugin-profile.ts)和 [Go 的操作测试](../go/internal/plugin/manager_test.go)。后者保留三对事件，既检查成对关系，也检查序列化后的事件里搜不到虚构路径。课程的控制器还检查可展示字符，只在进程内保留最近 128 条事件。

[334 已经停用为什么还提示先停止宿主](334-stopprofile.md) ← [全书目录](README.md) → [336 没传开关和明确关闭有何区别](336-pluginrequest.md)
