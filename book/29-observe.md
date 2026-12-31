# 29 两个人都读过旧价，谁可以改

把两位写入者都换成第 28 章那种“写完才公布”的实现，还是能弄丢别人的改动。

模型读到 `q + 7`，准备改乘法。另一位编辑者先给文件开头加了 `// reviewed`。旧表达式仍在，字面匹配照样成功。此时 Agent 能确定编辑者还同意原来的需求吗？如果直接用内存里那份旧全文覆盖，连批注都会消失。

这次先把危险的顺序固定，再做一条受控重试。

## 1　同样返回零值，意思不同

在 `go` 目录运行，先读 [Test29](../go/learn/29_observe_test.go)，再打开 `_work/29_observe.go`。

```sh
go run ./cmd/learn 29
go test -v ./_work -run '^Test29([^0-9]|$)'
```

`ReadSet` 是本章一个会话的读取记录。先给一份空 map 做两次查询。

```go
v1, ok1 := seen["price.go"]
seen["price.go"] = 0
v2, ok2 := seen["price.go"]
```

`v1` 和 `v2` 都是 0。第一次 `ok1` 是 false，代表没读过。第二次 `ok2` 是 true，代表确实查过，当时目标不存在。练习用正整数代替文件版本。真实 Go 实现用 [Observations](../go/internal/project/tools.go) 里的 `os.FileInfo`，已知缺席写成 `nil`。

原版 DSH 的 [`ObservedStateGate`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L21-L49) 先找当前会话，再按解析后的目标键取记录。把路径 `x` 放在两个目录下，它们得是两份记录。把同一个文件名放在两个会话中，读过的人也不能替没读过的人授予写权限。

## 2　把动作放进判断

`create` 表示这次是允许创建的整文件写入。把它设成 false 就在练习编辑必须存在的文件。

| 之前看到了什么 | 当前磁盘 | 本次动作 | 应当发生什么 |
| --- | --- | --- | --- |
| 从未读过 | 不存在 | 写入 | 只允许创建 |
| 从未读过 | 已存在 | 编辑或写入 | `FS_NOT_OBSERVED` |
| 已确认不存在 | 仍不存在 | 编辑 | `FS_NOT_FOUND` |
| 读到版本 10 | 同一个版本 10 | 编辑 | 通过检查 |
| 读到版本 10 | 版本 11 或已删除 | 修改 | `FS_STALE_VERSION` |

实现时先改成 `prior, known := seen[path]`，处理没有正版本的分支，再比较版本。对照 [`writeIntent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L60-L71)，未读和已知不存在都只产生“仅当不存在才创建”的意图。[`requirePresent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L78-L98) 对编辑和删除的要求更严格。最后看[Go 参考实现](../go/learn/29_observe.go)，整个检查函数没有把 `current` 填回 map。检查失败不能冒充模型已经重读。

在 [原版文件工具配置的课程示例](../examples/files.patch.yml) 找到 `fs-observation-policy`。它是可以单独装配的策略。关掉后，文件工具能直接按当前磁盘内容匹配。仅凭“工具建议先读”不能保证写入被阻止。

## 3　为什么还需要一个时间字段

在 `go` 目录先看 [guard 和 sameVersion](../go/internal/project/mutation.go)，再打开 [`versionOf`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/fsio.ts#L75-L78) 和 [`requireFile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-local/src/index.ts#L389-L406)。原版用设备、文件身份、大小、修改时间与状态变化时间描述一个版本。`ctime` 在这里指文件元数据状态变更时间。这个小实验能验证只看 `mtime` 的缺陷。

1. 文件内容为 `old`。把 `mtime` 固定为一个已知值，再让 Agent 读取。
2. 另一个进程在相同文件上写 `new`，恢复原有 `mtime`。文件身份、长度和修改时间仍相同，状态变化时间已经推进。
3. Agent 请求 `write("lost")`。正确结果是拒绝，随后从磁盘应读到 `new`。

在**仓库根目录**运行。下面两组命令使用本机脚本模型，不需要接外部服务。

```sh
npm run build
node --test --test-name-pattern='SDK project .*notices an in-place' tests/contract.mjs
node --test --test-name-pattern='SDK project .*(one session publish|re-resolves|restores history)' tests/contract.mjs
```

[共享实验](../tests/contract.mjs) 会先检查本地文件系统确实分辨出两次状态时间。否则该项会跳过。Go 在 [macOS](../go/internal/project/version_darwin.go) 和 [Linux](../go/internal/project/version_linux.go) 读取系统返回的变化时间，其他平台[保留有限比较](../go/internal/project/version_other.go)。课程还检查模式位。[TS 的 sameVersion](../ts/project-disk.ts) 用纳秒字段比较。

另一个实验让两个会话都先读 `old` 再同时改，只有一方能通过。把 `read` 的结果重放给新进程又怎样？原版 [`observe`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-observation-policy/src/index.ts#L99-L121) 的记录属于当前会话对象。历史工具文本仍在，冷启动后仍需重读。SDK 客户端看到了上一轮的差异，也不能拿它代替读版本。

## 进阶实作　先判断版本，后匹配旧文本

回到 `go` 目录。

```sh
go run ./cmd/learn -deep 29
go test -overlay=./_deep29/overlay.json -v ./internal/project -run '^TestDeep29([^0-9]|$)'
```

[进阶测试](../go/internal/project/deep29_test.go) 先模拟“没读过”和“读到不存在”，再移走文件，把同名文件换成另一份。编辑 `_deep29/mutation.go` 的 `Session.guard`，从 `s.Observed` 取状态。策略未启用时仍须检查文件是否存在、是否为普通文件。对照 [TS 的 ProjectFiles.check](../ts/project-files.ts)，找出哪个检查阻止了错误的旧串匹配。

## 4　从真正的 SDK 子进程拿到证据

```sh
go test -count=1 -v ./cmd/dsh -run '^TestProjectRepair$'
```

打开 [TestProjectRepair](../go/cmd/dsh/sdk_project_flow_test.go)，用下面这条时间线核对六个工具回执。脚本扮演模型，SDK、工具、临时项目和最后的 Go 测试都实际运行。测试用固定的输入代替随机碰运气的并发。

| 调用 ID | 触发下一步的证据 |
| --- | --- |
| `look` | 第 3 行有加法。此时测试插入 `// reviewed` |
| `late` | 收到 `FS_STALE_VERSION`，这次编辑没有执行 |
| `refresh` | 重新读取后第一行确实是批注 |
| `fix` | 准确替换 `q + 7`，SDK 收到改前和改后片段 |
| `verify` | 重读新版本，看见 `q * 7` |
| `note` | 创建 `review/result.txt` 供检查 |

为什么这条实验单独配了七轮？六次工具结果之后还需要一次模型请求来结束。把 [这条场景的轮数](../go/cmd/dsh/sdk_scenario_test.go) 暂改回 4，观察 `TOOL_NOT_STARTED`，它反映的是轮数预算。延长 HTTP 等待时间无济于事。

最后的验收独立于模型。测试先确认源码、测试文件与模块文件都符合固定夹具，再执行 `go test`。错误版本确实失败，正确版本必须保留批注，并让 `Total(3)` 等于 21。换成你自己的业务时，先想清楚什么证据可以独立推翻一句“已经修好”。

## 5　换成真实模型，会自己重读吗

上一节验证的是整个 SDK 子进程。现在打开 [cmd/clinic](../go/cmd/clinic/main.go)，把同一套 `project.Session.Tools` 放入一个只有两个工具的 Go 循环，便于单步调试。先用脚本模型跑两次。

```sh
go run ./cmd/clinic
go run ./cmd/clinic -patch
```

第一条只给 `read` 和 `edit`。第二条把 `edit` 换成下一章的 `apply_patch`。第一次读到错误表达式后，观察函数才会插入批注。找到 `phase` 变量，给它的五个推进条件各下一个断点。看完最后的 `read`，再问“如果模型只说修好了，跳过验证，谁能发现”。运行 `go test -v ./cmd/clinic -run '^TestClinicCannotTrustAClaim$'` 验证。

已有授权的 Chat Completions 服务可在环境中设置 `DSH_BASE_URL`、`DSH_MODEL` 和 `DEEPSEEK_API_KEY`，再显式加 `-live`。这会发出真实请求，可能产生费用。两种模式都只操作临时目录里固定的 `price.go`。模型看不到任意命令工具，补丁也要经相同解析器确认全部是这一个文件的更新。宿主检查完整结果和批注，再把已知的程序交给 `CheckPrice`。不要把这个为教学写的准入条件直接当成任意项目的代码执行环境。

与六个工具结果的 SDK 场景略有不同，这里省去了 `note`，要求看到五个关键工具结果。两条脚本路径都在第六次模型请求结束。换真实模型后它可能需要更多轮，也可能不按指定方式操作。程序最多发九轮，不会因为模型说“已完成”就跳过检查。

[28 文件只写了一半，谁能看见](28-publish.md) ← [全书目录](README.md) → [30 同一段出现两次，补丁该改哪一处](30-match.md)
