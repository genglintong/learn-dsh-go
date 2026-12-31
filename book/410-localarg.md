# 410 换了工作目录还能找到原来的安装包吗

你站在 `/shop/work`，压缩包叫 `../quote 1.tgz`。插件命令切换到配置目录之后才启动 pnpm。如果此时才解释相对路径，它会去另一棵目录树找包。没有找到时很容易发现故障，恰好找到一个同名旧包才危险。

这一章在启动子进程前做一件事，让每个显式相对路径仍指向用户输入命令时选中的文件。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 410
go test -v ./_work -run '^Test410'
```

打开 `_work/410_localarg.go`，补全 `AnchorLocal`。先读[测试输入和预期](../go/learn/410_localarg_test.go)，再核对[参考实现](../go/learn/410_localarg.go)。

## 锁定路径的含义，保持参数的边界

`file:` 和 `link:` 告诉包管理器如何处理目标。系统路径函数只认识后面的路径部分，不能把前缀一起送进 `filepath.Join`。

| 输入的一个词 | 输出的一个词 | 原因 |
| --- | --- | --- |
| `file:../quote 1.tgz` | `file:/shop/quote 1.tgz` | 暂存前缀，按调用目录解析 |
| `link:./stock` | `link:/shop/work/stock` | 链接语义保留 |
| `.hidden` | `.hidden` | 第一段不是单独的点 |
| `--output=./bill` | `--output=./bill` | 选项内部的语法留给 pnpm |

1. 用 `strings.CutPrefix` 拆出可选前缀。没有命中就保留原词。
2. 判断第一段是否恰为 `.` 或 `..`。不能把所有包含斜线的名字都识别成目录，带作用域的包名也会包含斜线。
3. 用调用目录构造路径，补回前缀。将转换后的每个词依次放回参数数组，长度不变。进程的工作目录则设为用户选中的配置目录。

Go 的 `exec.Command` 和 Node 的 `spawn` 都能直接接收参数列表。空格和分号是文件名的一部分，不要把词拼成一条命令再交给 shell。

## 用反例检查实现

拿 `./a;b` 和 `file:../quote 1.tgz` 做测试。若先 join 成字符串再按空白分割，第二项就会分裂。另一个错误是先把 cwd 换成 shop 的配置目录再做绝对化。通过打印数组长度和比较最终路径，可以分别定位这两种故障。

## 原版 DSH 怎样处理这一步

- [`process.cwd`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/apps/cli/src/plugin.ts#L78-L87)　分开记录启动命令时的目录和选中的配置目录，下一步会同时用到这两个路径。
- [`anchorPathSpec`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L64-L73)　查看 file 与 link 两个前缀怎样被保留，再举一个以点开头却不应改写的包参数。
- [`execa`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L382-L396)　核对每一个参数在进入新工作目录之前怎样转换，带空格的相对地址仍然只占数组的一项。

原版对每个转交词调用 `anchorPathSpec`，给显式安装目标做预查时也使用同一个调用目录。课程先克隆参数数组，一次转换后让预查和执行共用。路径识别遵循当前操作系统的分隔符规则。本次实际进程验证在 macOS 进行，其他平台的可执行文件查找需要另验。

## 进阶实作　换了工作目录还能找到原来的安装包吗

```sh
go run ./cmd/learn -deep 410
go test -overlay=./_deep410/overlay.json -v ./internal/plugin -run '^TestDeep410'
```

编辑 `_deep410/package_cli.go` 中的 `anchorPathSpec`。检查[进阶断言](../go/internal/plugin/deep410_test.go)，再对照 [Go 运行时](../go/internal/plugin/package_cli.go)和 [TypeScript 的 `anchorPathSpec`](../ts/plugin-cli.ts)。

给 `anchorPathSpec` 输入 `.`、`..`、`file:tar` 和一个绝对路径。进阶测试使用 `t.TempDir`，无需真的安装依赖。再到[三端契约](../tests/cli-plugin.mjs)搜索 `manager receives intact args`。子进程同时报告收到的词和当前目录，由此验证“文件在哪”和“在哪执行”分别正确。

[409 批准一次究竟放行了哪一对版本](409-versionreply.md) ← [全书目录](README.md) → [411 为什么查询依赖时不该先访问包仓库](411-installspecs.md)
