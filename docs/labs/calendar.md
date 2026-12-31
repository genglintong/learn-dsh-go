# 收银台关了两年，重启以后补发哪天的提醒

先用[三项 Go 测试](sdk-app.md#6到期提醒怎样进入会话)区分收件箱接收和模型完成。下面再追问，收件箱应该拿到哪一次提醒？

接着[第 450 章](../../book/450-apppresent.md)的收银台。交出收据后，用户要求“每天早晨八点提醒我核价，直到 3 月 4 日”。店铺在 1 月 1 日前停机，到了 2026 年才重新打开。先在纸上画三格，分别写出上次保存的到期点、这次通知要写的日期、下次唤醒时间。

## 1　先用 Go 看一次失败是怎么产生的

```text
DTSTART:20240101T080000Z
RRULE:FREQ=DAILY;UNTIL=20240304T080000Z
```

这里的 `Z` 表示 UTC。`DTSTART` 决定循环从哪里数起，`UNTIL` 包含截止时刻。打开[原版输入表](../../go/internal/schedule/testdata/original.json)，搜索 `20240304T080000Z`。在仓库根目录运行下面的命令，不需要 API Key。

```sh
(cd go && go test -count=1 -v ./internal/schedule -run 'Test(OriginalCalendar|CronCalendar|TimingCalendar|StoredCalendar|MixedCalendarAdmission)$')
```

在 [TestOriginalCalendar](../../go/internal/schedule/contract_test.go) 给 `rule.Window` 下断点，停在这条规则。`floor` 是任务表已经承诺的 2024 年 1 月 1 日 08:00，`decision` 是现在。之前我们的快进算法只在 2026 年附近找，找不到就保留 1 月 1 日，漏掉了两个月的候选。

1. 先取现在与截止日的较早者。于是查找窗口落到 2024 年 3 月 4 日。
2. 沿[原版 dispatchWindow](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/time/src/rrule.ts#L597-L607)读第一次向前找两天的过程。没有命中就加倍，最远到已保存的时刻。换成闰日规则，试着预测 2031 年年底的上一次和下一次。
3. 回到 [Go Window](../../go/internal/schedule/window.go) 和 [TS window](../../ts/schedule-rule.ts)。本例应得到 3 月 4 日 08:00，下一次为空。闰日例为 2028 和 2032 年。单独调用 `Next` 只能知道未来，回答不了补发哪一条。

## 2　让当地的钟跳过一小时

打开[基础用例](../../go/internal/schedule/testdata/rules.json)，找到纽约 2026 年 3 月 7 日 02:30 的 `COUNT=2`。第二天钟表直接跳过了 02:30。若先数满两个日期再转 UTC，就只会发出一次。

- [原版 countWindow](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/time/src/rrule.ts#L608-L627)先把日期映射到真实时刻，缺失的时刻不消耗次数。秋天同一个钟点重复时只取较早的那个。
- [Go instant](../../go/internal/schedule/rule.go)把偏移量代回当地时间，检查能不能得到原来的时分秒。[TS instant](../../ts/schedule-rule.ts)用 Temporal 做同样的往返。第二次是 3 月 9 日 06:30 UTC。把 `COUNT` 换成 1，预期已耗尽。
- 旧任务还会用 [Cron](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/time/src/cron.ts#L295-L335)。比较 `0 9 1-31 * */7` 与 `0 9 1-31 * 0`。最后一格都能列出周日，但第一条以星号开头，两个日期条件要同时满足。第二条的两个日期条件满足一个即可。分别在 [Go](../../go/internal/schedule/cron.go) 和 [TS](../../ts/schedule-cron.ts) 查找 `either`，看为什么序列化时必须保留这个区别。

## 3　把旧任务放回磁盘

[原版存储契约](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/schedule/schedule/src/storage.ts#L60-L132)允许 V2 表内保留未改动的 V1 行。先读[旧任务样本](../../go/internal/schedule/testdata/tasks.json)。只有 `sessionId` 时，读出的任务临时得到 `target.kind=session`。目标已经明确时以新目标为准。缺少历史收据不能凭空推断曾经送往哪里。

[Go decodeTask](../../go/internal/schedule/decode.go) 和 [TS readTask](../../ts/schedule-decode.ts) 都先校验再得到运行时对象。查表之后比较文件原始字节。只修改 Cron 标题后，文件版本升到 2，周任务仍需保留旧字段。试删一条最新历史，但留下 `lastDelivery`，确认读取拒绝矛盾的回执。

## 4　区分写进收件箱和模型做完

[原版 deliverDue](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/schedule/schedule/src/runtime.ts#L263-L329)按目标会话组织提醒。跟读 [Go dispatch](../../go/internal/schedule/dispatch.go) 和 [TS dispatch](../../ts/schedule.ts)，再用[混合投递测试](../../go/internal/schedule/host_test.go)数消息。

| 边界 | 你能看到的证据 |
| --- | --- |
| 收件箱拒收 | 原目标仍在，下一次明确触发扫描可以重试 |
| 同一会话有七种任务 | 到时和倒计时各有一条消息，另外五种周期任务合成一批 |
| 收件箱持久化确认 | 消息 ID 写入各条回执，耗尽的任务结束，其余任务推进 |
| 模型还在运行 | 已经占用的任务等会话空闲才有资格再投递 |
| 另一会话修改或删除任务 | 已加载的相关会话在下一步读到变更说明。单独的说明不会启动一个回合 |

收件箱和任务表是两次写入。若第一次成功、第二次之前进程退出，重启可能重复投递。普通重启成功不能证明这条崩溃路径恰好一次。变更说明的三端对照限同一进程，跨重启是否会展示另验。

## 5　亲自运行三端对照

先按[编辑器实验](acp.md)构建两端，在本地指定固定提交的原版仓库。`compare:calendar` 从提交读取原版时间工具、测试和任务解码器。它逐条执行原版断言并核对预期表。普通测试使用已入库的合成表，运行时不需要原版代码。

```sh
npm run compare:calendar -- "$DSH_UPSTREAM"
node --test --test-name-pattern='^DSH (calendar|sdk .*(calendar|due reminder|persists schedules))' tests/contract.mjs
```

第二条在提供 `DSH_TEST_PROJECT_NODE` 和 `DSH_TEST_PROJECT_BIN` 后也会启动原版 CLI。核对[三端调用](../../tests/applications.mjs)里的下一次模型请求和实际写回的 `storages/schedule.json`。模型的 `schedule_create` 使用 RRULE。七种时间类型是宿主记录层的能力。当前 SDK 只投递到已加载的现有会话，未实现由桌面宿主创建新会话的路径。
