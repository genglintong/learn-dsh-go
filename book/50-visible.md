# 50 重启、切目录、压缩后，还要再发一次吗

同事问，“会话记录里还能搜到 `AGENTS.md`，怎么模型又收到了一份？”要回答他，得分清两个问题。磁盘保留了哪些事件？下一次模型请求还会携带其中哪些事件？

先在 `go` 目录做一次完整实验。测试只在临时目录读写，模型是本地回环服务。

```sh
go test -v -count=1 ./cmd/dsh -run '^TestDeep50InstructionLifecycle$'
```

| 请求 | 进程 | 本次新增的内容 | 为什么 |
| --- | --- | --- | --- |
| 1 | 甲 | 项目规则 | 第一次提问，还没读过 lib |
| 2 | 甲 | 文件结果、lib 规则 | 成功读到 lib/price.go |
| 3 | 乙 | 只更新 lib | 甲已退出，磁盘规则从 first-rule 变成 second-rule |
| 4 | 乙 | 撤销 lib | 文件已删除 |
| 5 | 乙 | 无项目提示 | 上次撤销仍然生效 |

这五份请求对应四个用户回合。第一个回合为了拿文件结果调用了两次模型。表里只列本次新增的内容，历史里仍可能带着第 1、2 次的旧文字。

## 第一步　把可见历史折成一次决策

在 `go` 目录运行，先读 [Test50](../go/learn/50_visible_test.go)，再打开 `_work/50_visible.go`。

```sh
go run ./cmd/learn 50
go test -v ./_work -run '^Test50'
```

拿 `history = [基线 root 版本 old, 更新版本 new]` 试三次。按时间顺序处理没被遮住的事件，用两个变量分别记住最近的基线身份和这个位置最后的版本。新动作可以更新版本，但它不一定带基线身份。

1. 两条都可见，当前仍是 `root/new`。直接得到 `none`。重启会清掉进程里的 map，仍可从历史还原。原版 DSH 的 [`visibleBaselineSource`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L47-L65) 先看已领取的输入，再从模型可见节点往回找。
2. 只盖住第一条，第二条仍然显示 `new`。再提问时需要一份 `baseline`。找不到完整基线时，孤立的一次更新无法说明其他位置是否都在。
3. 两条都可见，身份换成 `sub`，新目录没有任何说明。应当得到 `reset`。原版 [`replacementRemovals`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L181-L205) 列出新基线不再包含的位置，同时明确告诉模型旧规则不再生效。沉默会让历史里的旧规则继续起作用。

[Go 参考实现](../go/learn/50_visible.go) 用 `Hidden` 演示“被遮住”。真实运行时的 [Go 投影](../go/cmd/dsh/sdk_compact.go) 和 [TS 投影](../ts/sdk-compact.ts) 根据 `surfaceOp` 保留或替换节点。可以把投影理解为每次从日志挑出当前请求要读的那几页。

## 第二步　切目录一定重发吗

原版 [`workspaceBaselineIdentity`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/config.ts#L71-L87) 把项目根相对当前目录的路径、标记数组、两种上限和候选文件名编码为一段稳定 JSON。从项目根进入一级子目录，`projectRoot` 由空字符串变成 `..`。从同级的 `a` 移到 `b`，两边可能都是 `..`。因此不能见到 `cd` 就无条件重发。正文变化要交给上一章的差量比较。

[`keepVisibleBaseline`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L127-L152) 还区分“已展示”和“本进程完成过准备”。重启后第一次可能需要重读文件，生成预算排除表，仍然可以不发基线。去 [Go 的 instructionMessageLocked](../go/cmd/dsh/sdk_instructions.go) 看 `visible == nil` 这条分支，再去 [TS 的 instructionMessage](../ts/sdk.ts) 找 `visibleRules`。两端先从当前投影恢复，之后才用会话内存加速。

## 进阶实作　跟着两次进程启动走五份请求

```sh
go run ./cmd/learn -deep 50
go test -overlay=./_deep50/overlay.json -v ./cmd/dsh -run '^TestDeep50'
```

[进阶测试](../go/cmd/dsh/deep50_test.go) 把 `rememberInstructionLocked` 故意换成空函数。找 [startSDKStep 中的写入顺序](../go/cmd/dsh/sdk_directory.go)。本步生成的说明、从收件箱领到的说明，都必须在整行事件提交成功后才被记为可见。原版 [`agent/pre-step`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/index.ts#L330-L356) 在已领取消息之后安排新提示，课程把相同顺序落实在 `BeforePrompt`、`AfterPrompt` 和用户事件中。

修好后回到本章最上面的实验。再到仓库根执行下面两条命令，观察重启和压缩分别在哪一步重新加载。

```sh
npm run build
node --test --test-name-pattern='SDK instructions .* (rebuilds|restores)' tests/contract.mjs
```

压缩用例先检查 `compaction/summary.shadowedSeqs` 真的包含原先基线的序号，再修改磁盘说明。压缩后的首个请求必须带完整新基线，旧正文不能漏回请求，第二次也不能继续重发。跨进程用例则保留那份基线，只允许出现一次 `replace`。添加[固定原版程序](../docs/original-dsh.md#项目说明怎样进入下一步)还能验证三个实现互相接手。

**回看这六章。** 想再加一个说明文件名，先去配置候选列表；想改变“什么时候上屏”，去看工具结束和收件箱交接；想查“为什么重启后又出现一份”，先查当前投影里的基线身份。三条路径可以独立下断点。

[49 文件变了、删了、暂时读不了，分别说什么](49-refresh.md) ← [全书目录](README.md) → [51 一份 Markdown 怎么变成一个技能](51-front.md)
