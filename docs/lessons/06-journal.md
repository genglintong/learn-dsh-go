# 持久化边界与并发

[本单元与原版 DSH 的逐步对照](../original-dsh.md#06-中断时磁盘上哪些证据可信)

上一单元消费已完成的回合，默认传给它的文件都是完整且连续的。这里从 revision 1 和 2 开始，分别制造版本不兼容、历史空洞、残留的临时文件和两个同时提交的进程。始终用独立临时目录放合成数据。

## 实验与起点

顺着写可以直接继续 [Session 练习](05-session.md)，把临时 store 换成下面的目录。单独练习可新建工作树，从红灯开始。对照 [Go Journal](../../go/harness/store.go)、[TS Journal](../../ts/store.ts) 与 [共享契约](../../tests/course-contract.mjs)。

```sh
git worktree add --detach ../dsh-practice-journal lesson-04-start
cd ../dsh-practice-journal
npm ci
npm run lesson -- 04
```

红灯是 `recall` 返回 `echo: recall`，接力历史尚未落盘。实现 051–056、058–059，重跑同一命令。对照 main 时运行 `npm run lesson -- 04`。第 057 课还需要后续阶段的回环 HTTP 模型。

在已完成的练习或参考目录中运行以下初始化。

```sh
unset DSH_SESSION DSH_PROFILE DSH_PROVIDER DSH_EXTENSIONS DSH_MAX_ROUNDS
go_dsh() { ./dist/dsh-go "$@"; }
ts_dsh() { node ./dist/ts/cli.js "$@"; }
export DSH_STORE="$(mktemp -d)"
go_dsh run 'remember 合成批次'
ts_dsh run recall
```

后续先检查这两份正式记录。需要改盘的实验另建 session 子目录，每次只制造一种故障。流程中有三个时刻值得区分。

| 时刻 | 写入方进度 | 另一个进程的 `replay` |
| --- | --- | --- |
| runtime 完成本轮，返回 Draft | 消息、`turn.completed` 还在内存 | 读取旧 revision |
| 临时文件写入、同步、关闭 | 临时名下已有完整文件 | 读取旧 revision |
| 硬链接发布成功 | 当前 revision 有正式名字 | 新打开的读者可以读到完整的新记录 |

## 051 从文件名取出 revision

只接受八位十进制文件名。相同宽度保证字典序符合数值顺序。candidate revision 由本次读到的记录数加一生成，记录头部再重复写入 revision，读者就可以检查文件名和内容是否一致。

**动手**　两端实现 `recordName`。Go 用 `fmt.Sprintf("%08d.json", revision)`，TS 用 `String(revision).padStart(8, '0') + '.json'`。初始化后执行 `ls "$DSH_STORE/demo"`，再用 `node -p 'require(process.argv[1]).revision' "$DSH_STORE/demo/00000002.json"`。

**验收**　正式路径依次为 `00000001.json`、`00000002.json`。后者内部 revision 为 2，第一条消息为本轮的 `recall`。提交端拒绝超出八位表示范围的 revision。

**对照原版 DSH**　[`SessionLogOffset`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/types.ts#L40-L48) 区分最后一个事件序号和下一次读取的偏移。本课文件版本从 1 开始，一版容纳整轮消息。 [Go 主线 09](../../book/09-store.md)

**排查**　把文件名中的八位数字与文件内 revision 同时记下。只有排序正确还不够，内容也得属于这个位置。

## 052 固定磁盘版本字段

两端共有 `version=1` 的读写契约。把格式版本当历史序号会产生误判，第一条记录也可能来自未来版本。读者还检查首尾角色、文本与事件边界，避免把中途结果作为完成回合交给模型。

**动手**　在隔离的 `version-check` 会话中，只改第一条记录的格式版本。

```sh
mkdir "$DSH_STORE/version-check"
node -e 'const fs=require("node:fs"); const r=require(process.argv[1]); r.version=2; fs.writeFileSync(process.argv[2], JSON.stringify(r))' \
  "$DSH_STORE/demo/00000001.json" "$DSH_STORE/version-check/00000001.json"
go_dsh replay version-check
ts_dsh replay version-check
```

**验收**　两端均退出 1，stdout 为空，stderr 为 `session_corrupt`。改回版本 1 后可回放这条记录，原来的 `demo` 从头到尾仍可读。

**对照原版 DSH**　[`SCHEMA_VERSION`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/schema.ts#L8-L12) 是数据库结构版本，[`SQLITE_SESSION_FORMAT_VERSION`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/codec.ts#L9-L15) 属于会话格式。都要与不断增长的 revision 分开。 [Go 主线 09](../../book/09-store.md)

**排查**　改版本后仍能读取时，先确认目标是 version-check。若改的恰好是第二条记录，别把 revision 的 2 当作格式版本。

## 053 拒绝带空洞的消息历史

给读者 revision 2 而省略 revision 1，会让 `recall` 在语法正确的历史里凭空失忆。加载时用累计条数计算下一个预期名字，再核对文件类型、JSON 和记录内容。TS 读目录后显式排序。Go 的 `os.ReadDir` 已按名字排序。

**动手**　执行 `mkdir "$DSH_STORE/gap-check"`，把 `demo/00000002.json` 复制为 `gap-check/00000002.json`。在 `Journal.Load/load` 中让正式文件依序经过下面的检查，再加载内容。Go 片段在过滤掉非正式文件名之后。

```go
next := len(turns) + 1
if entry.Name() != recordName(next) || !entry.Type().IsRegular() {
    return nil, Code("session_corrupt")
}
```

TS 片段在遍历已筛选并排序的 `revisions` 时使用。

```ts
const next = records.length + 1;
if (entry.name !== recordName(next) || !entry.isFile()) {
  throw new Failure('session_corrupt');
}
```

**验收**　两端 `replay gap-check` 都报 `session_corrupt`。再把 revision 1 复制到相应正式路径，回放恢复两条，证明缺失位置导致了错误。

**对照原版 DSH**　[`assertContiguous`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/sqlite.ts#L1245-L1257) 在插入前核对新批次与既有计数。课程在 Load 时发现文件版本空洞，注意检查发生的时机不同。 [Go 主线 09](../../book/09-store.md)

**排查**　按读者期望从 1 开始列出文件名。若只有 2 也能回放，检查加载器有没有拿目录里的第一项当成基数。

## 054 用临时文件隔离半次写入

写入者若在序列化后、发布前退出，可能留下 `.pending-*`。正式 reader 的匹配集合先排除这些路径，所以残留的临时文件无需在读取路径上清理。清理器可在发布结束后移除临时名，不影响已有正式链接。

**动手**　用 `printf '{' > "$DSH_STORE/demo/.pending-demo"` 模拟一份残片。对比 `ls -a "$DSH_STORE/demo"` 和 `go_dsh replay demo` 的结果，TS 也走一次 replay。

**验收**　目录里能看到残片，两个 replay 仍各返回两条记录。用 `mkdir "$DSH_STORE/torn-check"` 后执行 `printf '{' > "$DSH_STORE/torn-check/00000001.json"`，两端对 `torn-check` 的回放都会返回 `session_corrupt`。

**对照原版 DSH**　原版 [`temporary`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/persistence.ts#L168-L184) 先独占建立临时路由标记。比较两边发布前读者可见的文件，原版这里写的是标记，事件主体另存 SQLite。 [Go 主线 09](../../book/09-store.md)

**排查**　对相同的半截 JSON 只换文件名。临时名应被过滤，正式名应报告损坏，这能把枚举错误和解析错误分开。

## 055 把文件同步放在发布之前

写入顺序为创建独占临时文件、写完整记录、同步、关闭、发布。中间任何一步报错，App 就收不到提交成功。数据同步和目录项的断电持久性是两件事。本课程调用文件同步，目录项的断电行为取决于部署的文件系统。

**动手**　在 `Journal.Commit/commit` 中实现这段，再进行一次 054 遗留临时文件的 replay。Go 片段在 `os.CreateTemp(dir, ".pending-*")` 成功后使用，先为清理注册 `defer os.Remove(file.Name())`。

```go
writeErr := json.NewEncoder(file).Encode(record)
syncErr := file.Sync()
closeErr := file.Close()
if writeErr != nil || syncErr != nil || closeErr != nil {
    return Code("session_io")
}
```

TS 在 `open(temporary, 'wx', 0o600)` 成功后记录该临时文件归本次调用所有，外层 `finally` 清理它。

```ts
try {
  await file.writeFile(JSON.stringify(record) + '\n');
  await file.sync();
} finally {
  await file.close();
}
```

接好 056 的发布后，用 `DSH_SESSION=publish-check go_dsh run hello` 写一条，再用 `ts_dsh replay publish-check` 读取。`demo` 留着继续 058。

**验收**　新会话返回一个记录，`text` 为 `echo: hello`。临时名写入但未发布时，reader 仍只读正式前缀。这个实验验证读者的可见性，机器断电行为需要在目标部署环境另行验证。

**对照原版 DSH**　在 [`syncDirectory`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/persistence.ts#L168-L190) 区分同步文件和同步目录。课程同步完内容再发布，没有照搬原版标记文件的目录同步。 [Go 主线 09](../../book/09-store.md)

**排查**　在发布前暂停写入方，另开进程读一次。若旧记录也消失了，检查写入方是否提前打开了正式文件并截断。

## 056 用目标文件存在来裁决竞争

两个进程都从 revision 2 计算下一项为 3，即使它们各自把内容顺利写进临时文件，正式路径也只能被取得一次。用同目录硬链接发布，目标已存在就转成 `session_conflict`。覆盖式发布会让先前已经返回成功的响应失去对应记录。

**动手**　在两端同步并关闭临时文件后接上发布。Go 片段使用已有 `errors`、`io/fs`、`os`、`path/filepath`。

```go
err = os.Link(file.Name(), filepath.Join(dir, recordName(record.Revision)))
if errors.Is(err, fs.ErrExist) {
    return Code("session_conflict")
}
if err != nil {
    return Code("session_io")
}
```

TS 用已有 `node:fs/promises` 的 `link`。外层 `catch (error)` 用 `throw new Failure(isIOCode(error, 'EEXIST') ? 'session_conflict' : 'session_io')` 映射异常，外层 `finally` 清理已创建的临时文件。

```ts
await link(temporary, join(dir, recordName(record.revision)));
```

**验收**　新回合可以发布到下一 revision。对于已存在的目标路径，失败方保留胜者的完整文件并返回 `session_conflict`。用下一课的共享屏障同时观察两个真实 CLI 的退出码。

**对照原版 DSH**　[`EEXIST`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/persistence.ts#L173-L184) 遇到同名标记会读回核对。普通课程提交遇到同名正式版本就返回冲突，不能把两种重名等同。 [Go 主线 09](../../book/09-store.md)

**排查**　两个写入者都成功时，检查是否先查存在、再用可覆盖的 rename。两次查找都可能发生在第一次发布以前。

## 057 用第二个 HTTP 请求释放第一个

睡眠只能推迟任务，无法证明第二个进程已经读完磁盘。并发契约把第一个模型响应扣在服务端；第二个模型请求到达后，说明两端都已从空 journal 越过加载，才释放两份响应。任一端先 link 都能满足契约。

**动手**　在 main 根目录运行下面的命令。打开 [并发用例](../../tests/course-contract.mjs)，按 `withModel → 两次 run → link` 标出屏障位置。

```sh
npm run lesson -- 057
```

**验收**　测试中的两个进程各返回一个退出状态，排序为 `[0, 1]`，失败方 stderr 为 `session_conflict`。临时 session 只余 `00000001.json`。服务给出的两种文本是 `a` 和 `b`，测试允许任一方成功。

**对照原版 DSH**　[`SessionWriteLease`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/lease.ts#L60-L76) 把互斥前移到获取写租约。本课故意让两个请求都越过网络边界，再竞争发布同一版本。 [Go 主线 09](../../book/09-store.md)

**排查**　如果测试一直等不到第二个请求，确认两个 CLI 已经同时启动。按顺序 await 第一个会让它永远等不到放行者。

## 058 在回合失败处终止提交

`loop` 在第一轮执行 `catalog_status`，第二轮仍请求工具。设上限为 2 时，第二批不执行，runtime 返回 `round_limit`。已在内存里生成的 `tool.result` 也不会进入正式 journal，因为 App 只能从成功的 Draft 构造 Record。工具 IO 若已经发生，提交失败无法撤销它。

**动手**　在之前的 `demo` 中执行 `DSH_MAX_ROUNDS=2 ts_dsh run loop`，再执行 `go_dsh replay demo` 和 `go_dsh run recall`。

**验收**　失败进程退出 1，stdout 为空，stderr 只有 `round_limit`。回放仍返回原来的两个完成回合。随后 recall 得到 `recall: 合成批次`，且取得 revision 3。固定目录工具没有外部写入，实验可以安全重跑。

**对照原版 DSH**　[`turn/end`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L384-L411) 让失败也有结构化终点。本课成功版本里没有失败回合，需检查单独的审计记录。 [Go 主线 10](../../book/10-audit.md)

**排查**　先数失败前后的正式文件，再发 recall。后一次成功本身会增加一条记录，过早执行会掩盖失败时的文件数。

## 059 让调用者分辨空历史与 IO 故障

一个从未写过的 session 是空历史。文件系统路径不可读时，本轮不应启动模型。否则 CLI 会给出看似正常的答复，稍后才发现无法提交。读记录的语法或版本错误另用 `session_corrupt`。

**动手**　执行 `go_dsh replay never-written` 观察空数组。在独立普通文件上制造 `ENOTDIR`，再从另一端读。

```sh
dsh_file_root="$(mktemp)"
DSH_STORE="$dsh_file_root" ts_dsh replay demo
```

**验收**　空 session 返回 `[]` 且退出 0。普通文件充当根路径时退出 1，stderr 为 `session_io`。刚生成 revision 3 的 `demo` 仍可用。

**对照原版 DSH**　[`isAbsent`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/sqlite.ts#L122-L126) 与 [`isUnreadable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-sqlite/src/sqlite.ts#L73-L81) 分别识别缺失和不可读。若所有 IO 失败都回空数组，下一次写入依据的历史就错了。 [Go 主线 09](../../book/09-store.md)

**排查**　把缺失的目录换成同名普通文件再读。若仍得到空数组，检查 catch 是否把所有系统错误都解释成首次访问。

在第 37 阶段运行 `npm run lesson -- 37`，比较未知会话的 `{}`、只有窗口信息的结果，以及压缩后的预测读数。把相邻压缩声明的范围改错时，两个课程读者都返回 `session_corrupt`。 [上下文压力实验](../labs/sdk-parity.md#32-上下文压力与压缩后的预测)

## 060 从失败时间线解释事件追加

只看 `replay` 可以知道有哪些回合完成。要解释一次 `round_limit` 是否已执行工具，得查看运行中的诊断证据。课程提交单元是完成回合。上游还记录 stream 尝试和终局原因，且其中一部分事件参与模型消息投影。

**动手**　打开下面的 `Agent.step` 与 `Agent.turn`，在纸上画出 provider 抛错时的失败路径。再为 058 画一条课程路径，把 `tool.result`、`round_limit` 和 App 跳过 Commit 放在准确的位置。

**验收**　能明确指出课程 `replay` 只能返回成功 turn。上游的错误路径可以记录 `assistant/attempt`，并以错误或中止原因追加 `turn/end`。上游 append 句柄的持久化粒度是事件批次，课程 reader 期待按文件编号存储的完整记录，二者文件无法互读。下一阶段在本单元的提交边界上加入可选尝试日志，用独立文件保留失败经过。 [尝试日志实验](../labs/attempts.md)

**对照原版 DSH**　[`invokeContainedSessionObservers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/index.ts#L671-L684) 在事件加入内存日志后通知监听器。课程观察者抛错仍可能阻止成功回合的发布，不能只按事件名推断落盘。 [Go 主线 10](../../book/10-audit.md)

**排查**　画出两个读者各自能看到的最后一步。只查已提交回合无法判断模型有没有被调用，失败尝试需另找事件证据。

在第 38 阶段，用 `npm run lesson -- 38` 查看同一条日志的 15 个检查点。先找系统首节点的改写，再检查压缩声明的 `shadowedSeqs`。第 4 条事件虽然编号落在 `3–7` 中间，却改写了区间之前的系统首节点，因此替换后保留 9 个系统 token。 [上下文分类实验](../labs/sdk-parity.md#33-把上下文拆成三个计数)

## 上游源码对照

1. `JsonlSessionPersistence.materializePosix` 同样用同步后的临时文件与硬链接发布初始日志，并额外同步目录元数据。已存在日志由 `persistBatch` 选择追加。课程在每一个完成回合重新走临时文件和硬链接流程。 [materializePosix](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L1400-L1436) · [persistBatch](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/index.ts#L994-L1008)
2. `JsonlSessionHandle.persistContiguous` 先获得写 lease 并检查事件连续性，处理检测到的残尾，写批次成功才推进 cursor。课程允许两个进程并行完成模型调用，由目标 revision 文件裁决提交，读者会忽略未发布的临时文件。 [persistContiguous](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session/session-persistence-jsonl/src/storage.ts#L322-L354)
3. `Agent.step` 在 stream 已开始又失败时可追加 `assistant/attempt`，中止且还有可用内容时也可能追加带 `interrupted` 的助手消息。外层 `Agent.turn` 在 finally 追加带原因的 `turn/end`。课程使用不含失败回合的正式 history，使下一轮从最近一次成功提交继续。 [Agent.step 的失败分支](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L479-L528) · [Agent.turn 的结束分支](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-loop/src/agent.ts#L384-L410)

[上一单元 · 用进程重启理解 Session](05-session.md) · [课程目录](README.md) · [源码索引](../sources.md) · [下一单元 · 把 Prompt 送进 HTTP provider](07-provider.md)
