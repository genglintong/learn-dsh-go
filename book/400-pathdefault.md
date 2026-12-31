# 400 让同一份声明跟随本次工作目录

两位同学使用完全相同的包，导出的文件系统默认目录却不同。有人建议把第一位同学生成的 Schema 整份放进教材。这样第二位同学拿到的默认目录是谁的？换到另一台机器又会怎样？

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 400
go test -v ./_work -run '^Test400'
```

打开 `_work/400_pathdefault.go`，补全 `SchemaDefault`。先读[测试输入和预期](../go/learn/400_pathdefault_test.go)，再核对[参考实现](../go/learn/400_pathdefault.go)。

## 把稳定声明和调用环境分开

JSON Schema 是描述数据结构和约束的文档。里面的 `default` 可以给编辑器提示，不保证应用已经把这个值写进了配置。练习只做两项已确认的默认值投影。

| 受信任声明里的标记 | 配置根目录 | 工作目录 | 结果 |
| --- | --- | --- | --- |
| `cwd` | `/lab` | `/cart` | `/cart` |
| `office` | `/lab` | `/cart` | `/lab/office-kit/outputs` |
| `cwd` 旁边还有业务字段 | `/lab` | `/cart` | 保留整个对象 |

1. 先检查映射是否只有一个字段。这样即使一个普通对象也碰巧带着同名字段，其他内容也不会被吞掉。
2. 只识别 `$dshDefault` 的两个固定值。未命中就用第二个返回值通知调用者保留对象。不能把未知字符串送到执行器。
3. 只变更工作目录，再只变更配置根目录。每次都应该恰好影响对应的那一种默认值。

## 用反例检查实现

把两个路径都拼在工作目录下面，第一种断言仍然会过，第二种才暴露错误。修复后，用同一进程先后处理两个根目录。不能把上一次展开过的对象当成本次的原始声明，否则第二次仍会拿到第一次的路径。

## 原版 DSH 怎样处理这一步

- [`process.cwd`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/index.ts#L96-L105)　从本地文件系统的配置声明定位进程工作目录，换一个启动位置再导出，留意文件默认位置跟着移动。
- [`outputDirectory`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/document/office-kit/src/index.ts#L126-L133)　检查文档工具声明里的 dshHomePath，固定工作目录单独更换 DSH_HOME，观察默认输出目录随之变化。
- [`annotations.default`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/projector.ts#L383-L398)　在投影器中追踪默认值成为注解的条件。导出阶段记录它的含义，运行时是否填充还要回到插件读取逻辑。

原版导入插件时直接建立原生配置，再投影为标准声明。课程的[提取脚本](../tests/launcher-data.mjs)从固定版本导出中拆出每个插件的声明及两种动态标记。Go 和 TS 每次从新解析的受信任数据生成定义、条目和补丁规则。`$dshDefault` 是课程内部约定，绝不能把用户写入的同名对象当成宏。

## 进阶实作　让同一份声明跟随本次工作目录

```sh
go run ./cmd/learn -deep 400
go test -overlay=./_deep400/overlay.json -v ./internal/launcher -run '^TestDeep400'
```

编辑 `_deep400/schema.go` 中的 `projectDefault`。用[进阶断言](../go/internal/launcher/deep400_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/schema.go)和 [TypeScript 的 `projectDefault`](../ts/launcher-schema.ts)分别追踪同一个输入。

在进阶题里把 `office` 放进数组，再把一个带额外业务字段的对象放在旁边。只有第一项应该被展开。最后阅读[三端校验](../tests/cli-launcher.mjs)里为什么让三个进程共享相同的临时工作目录和配置根目录。

[399 把来源写进 YAML 又不打乱插件顺序](399-originruns.md) ← [全书目录](README.md) → [401 两个分店能否引用同一份价格表](401-filestack.md)
