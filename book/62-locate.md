# 62 已经搜到那行代码，为什么还不能改

回到第 57 章的用户请求。你没有预先得到总价函数的路径。先在 `go` 目录运行完整实验。它会在临时项目中创建两个文件，只连接进程内的回环服务。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestDeep62'
```

需要一个可执行的 `rg`。在仓库根目录运行 `npm ci` 可安装本仓库锁定的平台包。只使用 Go 时，也可设置 `DSH_RG_PATH` 为手头可信的 ripgrep 绝对路径，或让 `rg` 在系统 PATH 中可用。基础题不依赖这个程序。

## 第一步　跟着六份请求走，不要跳过失败那一步

每行表示模型本次收到什么，以及接下来由模型发出的动作。打开 [完整测试](../go/cmd/dsh/deep62_test.go)，按 `case 1` 到 `case 6` 对照。

| 请求 | 模型拿到的证据 | 模型接下来做什么 | 文件是否变化 |
| --- | --- | --- | --- |
| 1 | 用户要修正总价 | `glob` 列 `*.go` | 否 |
| 2 | `other.go` 和 `lib/price.go` | `grep` 查 `func Total`，只看 `*.go` | 否 |
| 3 | `lib/price.go` 第 2 行有函数定义 | 尝试把 `q + 7` 改成 `q * 7` | 否 |
| 4 | 编辑失败，提示需要先读 | `read` 取 `lib/price.go` | 否 |
| 5 | 完整函数和实际返回式 | 发出与第 3 次完全相同的编辑 | 是 |
| 6 | 写入成功 | 结束，由测试读取磁盘验收 | 保留修改 |

第 3 次调用里的旧串是测试故意猜对的。如果只检索返回语句，连猜都不用猜，仍然会失败。运行 [三端用例](../tests/sdk-search.mjs) 中含 `FS_NOT_OBSERVED` 的例子，观察 `grep` 直接命中 `return` 后的那次编辑。

## 第二步　把“知道路径”和“持有版本”分开

在 `go` 目录运行，先读 [Test62](../go/learn/62_locate_test.go)，再打开 `_work/62_locate.go`。

```sh
go run ./cmd/learn 62
go test -v ./_work -run '^Test62'
```

在 [Go 参考实现](../go/learn/62_locate.go) 的 `RepairAction` 里画两个格子。`located` 表示已有目标线索，`observed` 记录同一路径最后一次成功读取的版本。命中过滤器只更新第一个格子。

1. 若只知道候选路径，例题建议先搜定义。目录里还有别的文件。
2. 若已搜到定义却没有观察，应读取。另一份文件的 `read` 和失败的 `read` 都不能借用。
3. 若读过 `v1`，搜索时文件已是 `v2`，新命中无法让旧观察变新。例题建议重读。
4. 若已经持有当前文件的有效观察，可以直接尝试编辑。没有必须依次执行三个搜索步骤的通用规定。

基础题让调用者提前看见 `current`，用来练习决策。真实模型拿不到这一格内部状态，只有实际提交时才由宿主核实版本。回到 [第 29 章](29-observe.md)，那里专门模拟读完又有人保存的情形。

## 第三步　对照原版 DSH 的事件归属

沿 [`applyGlobTool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/glob.ts#L311-L333) 和 [`applyGrepTool`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/grep.ts#L276-L299) 看工具自身的输入、提示和并发声明。[`toWorkdirRelative`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src/search-core.ts#L273-L279) 负责把工作目录内的绝对路径缩短，方便下一步传给文件工具。路径显示变短不会给会话增加任何编辑资格。

再沿 `read` 成功的末尾找 [`fs/observed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs/src/read.ts#L155-L162)。原版在这里把实际观察到的版本交给当前执行者。`edit` 进入 [`editIntent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L78-L96) 后，按所有者和文件标识取旧记录。查不到就返回 `FS_NOT_OBSERVED`。这个检查发生在写入之前。它也解释了为何 A 会话读过的结果不能自动替 B 会话作证。

Go 的 [searchTools](../go/cmd/dsh/sdk_session.go) 只向搜索层提供目录读取函数。对照 [文件工具](../go/cmd/dsh/sdk_files.go)，观察表属于另一条路径。[TS 的注册入口](../ts/sdk-search.ts) 也只取当前目录。每次开始执行时取一次快照，随即释放锁。不要在持有会话锁时等外部程序结束。

## 进阶实作　完成六次模型请求

```sh
go run ./cmd/learn -deep 62
go test -overlay=./_deep62/overlay.json -v ./cmd/dsh -run '^TestDeep62'
```

[进阶测试](../go/cmd/dsh/deep62_test.go) 的第一步就会因为缺少搜索工具而失败。在 `_deep62/sdk_session.go` 中恢复三个判断和动作。

1. 插件未装配或 `DSH_PROFILE=status-only` 时返回空。工具目录和系统提示分别构造，再检查 [提示生成](../go/cmd/dsh/sdk_system_prompt.go) 的条件有没有一致。
2. 让配置创建 `glob` 和 `grep`，传一个按需获取 `s.directory.current` 的闭包。锁只包住取值。把目录固定为服务启动目录会在切换项目后搜错地方。
3. 把得到的工具交回已有注册流程，再看第 4 份请求前的磁盘断言和最终文件的逐字比较。进程只搜索本机临时项目。课程额外拒绝显式越界路径，这一层检查无法代替操作系统沙箱。

## 再换一次真实模型

[可选的 Kimi 实验](../tests/search-live.mjs) 用固定版本官方 SDK 客户端分别启动原版、Go 和 TS。它新建同样结构的项目，只放行指定的三次只读调用，然后核对 `TOTAL=10`。算出 10 恰好说明读到了有错误的加法。上面的六请求实验才实际修文件。两种实验的模型、工具权限和验收目标都不同。[三方复跑方法](../docs/original-dsh.md#找出总价函数) 记录了准备步骤。

**自己加一关**　先让 `grep` 的总命中数高于单页预算。模型看不到第二页时，除了把 `path` 缩小到 `lib`，有没有办法保留完整结果供后续读取？下一组实验从这里继续。

[61 模型看见六行，界面为什么只剩一个文件](61-card.md) ← [全书目录](README.md) → [63 同一个工具连跑两次，完整结果保存在哪里](63-locator.md)
