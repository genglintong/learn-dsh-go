# 446 两位操作员说的明早是同一个时间吗

上一章已经知道何时发过时间说明。这次不用模型回答，只观察下一条说明里的一句话。两个浏览器在同一回合分别报告上海和 UTC，店主说“明早核对库存”。计算机总能打印当前时间，能否据此知道店主指哪一个早晨？

先把**何时刷新**和**按谁的当地时间解释**拆成两个独立决定。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 446
go test -v ./_work -run '^Test446'
```

打开 `_work/446_appzone.go`，补全 `ChooseDeskZone`。先读[测试输入和预期](../go/learn/446_appzone_test.go)，再核对[参考实现](../go/learn/446_appzone.go)。

## 用两个边界值和一次倒退推导条件

上次采样在第 100 秒，间隔 600 秒。第 699 秒仍用旧提示，第 700 秒应生成新提示。写成 `now-last < interval` 可以区分这两种输入，但若时钟校正到第 55 秒，差值为负，也会一直命中这个判断。给它加上 `now >= last`。

确定要刷新以后，再把本轮已提交的时区与即将接纳的消息合起来，用 set 去重。Go 练习用 `map[string]bool` 实现集合。上海出现两次仍然只有一个元素。上海、UTC 各一次则是冲突。

函数返回三个值，分别表示显示区域、是否追加快照、是否需要询问。区别 `UTC, true, false` 和 `UTC, true, true` 很重要，前者可能是用户明确选了 UTC，后者只是宿主用它提供显示基准。

## 用反例检查实现

先用“最后一个浏览器获胜”。把两个浏览器输入顺序对调，结果就变了。原版对多个时区排序后保留冲突信息，提醒模型进一步确认。再把间隔设成 0，连续两个步骤在同一秒发生也应各有快照。

## 原版 DSH 怎样处理这一步

- [`refreshIntervalMs`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/time-context/src/index.ts#L188-L198)　在比较时间差之前找出 now 不早于上次的条件。时钟倒退为何不会造成长时间沉默？
- [`deriveBrowserTimeZoneContext`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/time-context/src/request-zone.ts#L60-L73)　分别找到已经提交的时区和这次决定中的消息。相同地区的重复报告不会造成冲突。
- [`renderBrowserTimeZoneContext`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/time-context/src/request-zone.ts#L80-L91)　冲突时仍可显示宿主时间，但要保留提醒用户澄清的文字。只有一个时区才足以解释未注明地区的日期。

原版在 `agent/pre-step` 等其他输入准备完成后读取时间，再决定是否注入。Go 的 `sample` 先复制已提交的区域列表，TS 借助 Set 处理本次候选。基础题固定 UTC 作为回退，运行时使用相应的配置或宿主时区。计时用同一时间轴，时区只影响解释和显示。

## 进阶实作　两位操作员说的明早是同一个时间吗

```sh
go run ./cmd/learn -deep 446
go test -overlay=./_deep446/overlay.json -v ./cmd/dsh -run '^TestDeep446'
```

编辑 `_deep446/sdk_clock.go` 中的 `sample`。检查[进阶断言](../go/cmd/dsh/deep446_test.go)，再对照 [Go 运行时](../go/cmd/dsh/sdk_clock.go)和 [TypeScript 的 `sample`](../ts/sdk-clock.ts)。

进阶题直接传入 `time.UnixMilli`，所以无需真的等待十分钟。再回仓库根执行 `node --test --test-name-pattern='^DSH sdk .*refreshes the clock' tests/contract.mjs`，让一次真实工具调用产生第二步。查第二次快照里的 `step context`，与第一步的 `model-visible message` 对读，说明为什么上一章需要不止一个时间字段。

[445 恢复以后怎么知道上次提醒的时间](445-apptime.md) ← [全书目录](README.md) → [447 为什么在配置目录看到了停用的插件](447-appschema.md)
