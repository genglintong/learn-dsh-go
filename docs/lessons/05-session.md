# 用进程重启理解 Session

先体验进程退出后丢失上下文，再实现一个可以被两种语言读写的 session。

从 lesson-04-start 开始，对照 lesson-04。本单元阶段门禁用 `npm run lesson -- 04`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/app.go](../../go/harness/app.go)、[TS app.ts](../../ts/app.ts)。再沿调用查看 [Go harness/runtime.go](../../go/harness/runtime.go)、[TS runtime.ts](../../ts/runtime.ts)。上游从 [源码索引](../sources.md) 找 SessionEvent 与 JSONL persistence。

## 041 退出后上下文丢失

脚本模型的记忆来自输入消息。无持久化时每个 CLI 进程只看到当前 prompt。

**动手**　连续运行 `go_dsh run 'remember 合成订单'` 和 `ts_dsh run recall`，不设 DSH_STORE。

**验收**　第一次 echo，第二次 `recall: (empty)`。

## 042 固定 session 命名规则

session ID 会被放进目录路径，因此先验证边界。

**动手**　传 `DSH_SESSION=../escape`，再换成 `demo-1`。

**验收**　第一组返回 `invalid_session`，第二组可成功运行。

## 043 让 App 管理 Session IO

运行时只处理消息。App 负责选择 session、加载记录、提交并返回结果。

**动手**　在两端找 App.run 拿到的 history，再找到它交给 runtime 的一行。

**验收**　Model 只通过消息看到历史，provider 不接触磁盘路径。

## 044 只写新回合的消息

存过的历史在下一次读取时会参加重建。重复存整个 transcript 会让历史倍增。

**动手**　开临时 store，运行两次 `hello`。回放比较两份 record 的 messages 长度。

**验收**　每份 record 只有本次 user 和 assistant，两轮合起来是四条消息。

## 045 重启后恢复一条历史

用新的进程启动证明恢复路径来自磁盘。

**动手**　执行 `export DSH_STORE="$(mktemp -d)"`，先运行 `go_dsh run 'remember 合成订单'`，再用独立的 `go_dsh run recall`。

**验收**　新的进程返回 `recall: 合成订单`。

## 046 让 TS 读取 Go 的记录

跨语言读写是 wire contract 最直接的回归。

**动手**　沿用上一课目录，运行 `ts_dsh run recall` 和 `go_dsh replay demo`。

**验收**　TS 能读到相同记忆，Go 回放能看到 TS 新增的 revision。

## 047 把不同会话分开

同一个 store 能容纳不同的逻辑对话。

**动手**　在 `DSH_SESSION=alice-demo` 写入记忆，再在 `DSH_SESSION=bob-demo` 调用 recall。

**验收**　bob-demo 返回 `(empty)`，alice-demo 仍可回忆。

## 048 只投影用户在前文说过的记忆

脚本模型从 user 消息寻找入口，避免把助手 echo 当成再次输入。

**动手**　先后写入两条不同 `remember`，检查 recall 倒序查找的条件。

**验收**　结果取最近的 user 消息对应的内容。

## 049 让重放保持只读

工具不该在查看历史时再次执行。

**动手**　写入一次 `status` 后连续两次 `replay demo`，比较数组长度与记录内容。

**验收**　两次相同，只含已完成回合，revision 不增长。

## 050 给 SessionEvent 与 transcript 找各自的角色

同一轮数据可投影成调试时间线和模型消息。

**动手**　对照一个持久化结果的 events 和 messages，再到上游 session types 找两类信息。

**验收**　能从 events 重建发生顺序，从 messages 重建下一轮输入，并指出两者不共用同一种数据结构。

[返回课程索引](README.md)
