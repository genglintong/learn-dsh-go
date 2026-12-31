# 持久化边界与并发

回合能恢复以后，再处理写入过程、乱序和两个写入者同时提交时会发生什么。

从 lesson-04-start 开始，对照 lesson-04。本单元阶段门禁用 `npm run lesson -- 04`。命令中的 `go_dsh` 和 `ts_dsh` 见 [根目录用法](../../README.md#本地运行)。

入口为 [Go harness/store.go](../../go/harness/store.go)、[TS store.ts](../../ts/store.ts)。再沿调用查看 [Go harness/app.go](../../go/harness/app.go)、[TS app.ts](../../ts/app.ts)。上游从 [源码索引](../sources.md) 找 JSONL persistence 的持久化实现。

## 051 把 revision 放进文件名

八位十进制名字让字典序等于版本顺序，第三方也能肉眼检查。

**动手**　开临时 store 完成两轮，执行 `ls "$DSH_STORE/demo"`。

**验收**　只有 `00000001.json` 和 `00000002.json`，内容各自声明同一 revision。

## 052 固定磁盘版本字段

两种语言独立发版时，需要识别自己理解的格式。

**动手**　在独立实验目录生成一条记录，把 `version` 改成 2 后回放。

**验收**　两端用 `session_corrupt` 拒绝读取这个目录。

## 053 读历史检查连续性

跳过一个正式 revision 可能无声丢失上下文。

**动手**　用临时目录写两轮，只把第二条复制到全新的 session 目录作为第一份文件。

**验收**　两个 replay 都拒绝空缺而报 `session_corrupt`。

## 054 临时写入和可见记录分开

读者只应看到完整文件。未发布的记录可以保留临时名。

**动手**　创建一份刻意损坏的 `.pending-demo`，放入正常 session 后执行 replay。

**验收**　正式 revision 内容照常返回，临时文件不计数。

## 055 找两个原子性动作

文件同步处理写入完成的持久性，链接操作处理其他进程看到结果的时机。

**动手**　从 Commit 找到 write、sync、close、link 四步，各自写下一条失败结果。

**验收**　link 前失败时读者看不到新 revision。link 成功后能读到完整文件。

## 056 用 link 防止覆盖

同一 revision 只能有一个胜者。把完整临时文件链接到新路径可原子检查目标是否存在。

**动手**　读 Go 的 `os.Link` 和 TS 的 `link`。描述两个进程同时从 revision 4 启动时争夺的路径。

**验收**　两者尝试发布 revision 5，只有一个成功，另一个收到 `session_conflict`。

## 057 用回环模型做并发屏障

并发测试若靠 sleep 猜调度，会间歇失败。两次 HTTP 请求可以成为确定的屏障。

**动手**　运行 `node --test --test-name-pattern 'concurrent Go and TS' tests/contract.mjs`。画出响应被扣住的时段。

**验收**　服务在收到第二次请求后才响应两端，最终只有一个正式文件。

## 058 失败回合隔离

课程的原子单元是完整 turn。生成结果和提交之间的失败不能得到假成功。

**动手**　写入正常回合，再执行 `DSH_MAX_ROUNDS=2 go_dsh run loop` 并回放。

**验收**　退出 1，旧 record 完整，数组长度没有增长。

## 059 按错误区分读写故障

应用可根据稳定错误码判断用户输入、数据内容或文件系统问题。

**动手**　对一个全新的路径 replay，然后把另一个临时普通文件的路径设为 DSH_STORE 再 replay。

**验收**　前者是空数组，后者报 `session_io`，调用方可以明确区分。

## 060 对比上游的事件追加

上游 JSONL 追加的是具体 SessionEvent，也会记录中止和失败尝试。课程持久化完成的回合。

**动手**　在上游 agent 找 `assistant/attempt`，在课程 App 找提交位置。

**验收**　能说明失败回合能在什么地方观察，各自的磁盘布局为何不能直接互读。

[返回课程索引](README.md)
