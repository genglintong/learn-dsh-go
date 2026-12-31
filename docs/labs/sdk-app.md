# 换一套应用，走到文件交付

店铺有两名操作员。收银员要导出价签，复核员只看数字。两人用同一个模型，是否一定应该看到同一组工具？跟着[第 443 章](../../book/443-appsection.md)把这个问题拆成应用装配、上下文、宿主查询、实际交付四次观察。

## 1　先用 Go 跑一遍

从仓库根目录执行。所有输入来自固定样例，文件写在测试临时目录。

```sh
(cd go && go test -v -count=1 ./learn ./internal/appspec ./cmd/dsh -run '^Test(Deep)?(44[3-9]|450)')
```

先只看两条线。模型看见什么，由本步的请求头和消息决定。哪些效果真正发生，要在执行结果、持久化事件和文件系统中核对。模型口头说“已经交付”不能替代后面三项证据。

| 观察点 | Go 从哪里读 | 需要回答的问题 |
| --- | --- | --- |
| 启动 | [应用配置](../../go/profiles/catalog/sdk-app.yml)、[开关与参数](../../go/cmd/dsh/sdk_app_settings.go) | 替换配置是否会自行启用停用的组件？ |
| 工具与说明 | [工具表](../../go/cmd/dsh/sdk_session.go)、[系统提示](../../go/cmd/dsh/sdk_system_prompt.go) | 工具被移除，依赖它的指导是否仍在？ |
| 采样前 | [时间投影](../../go/cmd/dsh/sdk_clock.go) | 本步为何追加或省略时间？ |
| 诊断 | [服务与类型](../../go/internal/appspec/inspect.go)、[声明](../../go/internal/appspec/configs.go) | 分页总数、默认值和本机生效值各指什么？ |
| 交付 | [准备文件](../../go/cmd/dsh/sdk_present.go)、[提交](../../go/cmd/dsh/sdk_tools.go) | 失败项出现之前，第一张收据有没有已经对用户发布？ |

## 2　用同一个回环模型比较两个应用

先完成 [编辑器实验](acp.md)中的依赖安装和构建。下面的命令让两套独立实现接收相同的业务输入。如果同时提供 `DSH_TEST_PROJECT_NODE` 和 `DSH_TEST_PROJECT_BIN`，还会用原版 CLI 跑完全相同的断言。

```sh
node --test --test-name-pattern='^DSH (acp .*forwards a real file|sdk .*boots the full)' tests/contract.mjs
node --test --test-name-pattern='^DSH sdk .*(removes configured|omits only disabled|applies the configured presentation)' tests/contract.mjs
```

打开 [测试的工具列表](../../tests/applications.mjs)。在 POSIX、默认配置和空白用户目录中，`acp` 首次采样有 24 个工具，`sdk` 比它多 8 个。四个是计划任务的创建、查看、列表、修改。另四个是用户提问、宿主查询、插件管理、文件交付。Office 工具目前还没出现在表里。

再读关闭组件的测试。它同时做三件事，检查新的模型请求，故意让模型使用已撤下的 `present`，确认没有交付事件。不要用工具名称计数代替最后两步。比较 [TS 应用装配](../../ts/app-rows.ts)和 [TS 客户端工具](../../ts/app-tools.ts)时也沿相同顺序阅读。

## 3　追踪一次有工具的回合

```sh
node --test --test-name-pattern='^DSH sdk .*(assembles the three|refreshes the clock|inspects effective|distinguishes method)' tests/contract.mjs
```

第一轮模型输入依次出现用户输入、运行上下文、技能目录和时间提示。时间提示是一条带来源的持久化消息。把刷新间隔调成 0 后检查第二步，刚才已经提交过的用户时区仍然有用。若跨进程恢复，仍需从事件历史找回上一次采样时间。

`cordis_inspect` 不传查询时返回提供方清单。依次检查下列三个查询，区分当前模型上下文、插件声明和接口文档。

| 提供方与方法 | 输入 | 期待的证据 |
| --- | --- | --- |
| Tool.listTools | `{}` | 与当前工具快照中的名字核对 |
| Config.listConfigs | `{"entry":"include:present"}` | 上限声明的默认值为 8，即使配置实际改成了 2 |
| Service.listService | `{"service":"agents"}` | 只返回精确接口及引用到的类型声明 |

目录查询本身不授予插件管理权限。测试还要求模型调用具有权限要求的管理操作，在缺少审批通道时应被拒绝。固定声明来自上游源码中的公开结构，读取时不给出本机包路径和生效配置。

## 4　查一张没交出去的收据

```sh
node --test --test-name-pattern='^DSH sdk .*(validates delivery|records only complete|applies the configured presentation)' tests/contract.mjs
```

第一次传 `files=[{path:"missing", description:5}]`，把预期错误写下来。正确结果先指出描述类型。第二次把描述改成文字，才有资格访问文件系统。第三次提交一份有效文件和一份无效文件，整个调用只得到失败的工具结果。第四次只提交有效文件，按调用编号串起三个事实。

1. `tool/call` 记录模型提出的交付。
2. `deliverables/presented` 记录当前回合、这次调用和经过解析的路径。
3. `tool/result` 把工具结果交给下一步。

把文件改名后再恢复旧会话，新一轮交付应该记录新名字。旧交付记录可用于了解当时发生了什么，不会替你备份文件。这里没有验证某一款桌面 UI 展示卡片的样式。

## 5　先在模型里找工具，再在磁盘上找结果

同样一份报价，先在未加载技能的模型请求里搜索 `document_convert`。然后让模型调用 `skill` 读取 `office`，再看下一次请求。原版在 [tool-document 的 apply](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/document/tool-document/src/index.ts#L154-L187)观察技能调用结果、显式技能输入和恢复时的工具声明。加载失败不能让当前会话获得这组工具。

在 [Go 会话](../../go/cmd/dsh/sdk_app_tools.go) 找 `restoreOffice`，再到[文档工具](../../go/internal/office/service.go)找 `Tools`。TS 从[会话](../../ts/sdk.ts)的 `officeActive` 走到[独立实现](../../ts/office.ts)。两边都通过外部文档引擎处理文件。下面的实验需要系统支持可选的 LibreOffice Kit 包。

```sh
node --test --test-name-pattern='^DSH sdk .*(Office|renders through attachments)' tests/contract.mjs
```

1. [夹具](../../tests/office-fixture.mjs)写入单价、数量和一份含旧计算结果的表格。打开[验收程序](../../tests/applications.mjs)搜索 `recalculate`，先找出哪个断言能区分重新计算与复制缓存。
2. 检查文档渲染产生的图片附件、PDF 文件头、表格的计算结果 36 和输出目录。原始文档及表格应保持不变。
3. 正常关闭进程，再查输出文件的生命周期。若测试报告跳过，说明本机没有执行这条引擎路径。渲染成功也只覆盖这些格式与样例。

**为什么要检查文档引擎自己的依赖？** `npm ls fflate --all` 会列出两条使用路径。主项目导出 ZIP，Office 组件还会解包。只升级顶层依赖会留下分开的旧版本。这里通过 npm 的依赖覆盖让两条路径共用 `0.8.4`，避免 [GHSA-px8p-9vwx-vf98](https://github.com/advisories/GHSA-px8p-9vwx-vf98) 涉及的旧版。看到 `deduped` 说明安装复用了同一份包。仍要跑上面的转换实验，确认 PDF 和公式结果都正确。没有安装可选引擎时，依赖树只显示主项目路径。

## 6　到期提醒怎样进入会话

交出收据后，店主要求每天核价。等到提醒到期，模型一直在忙。任务表应该等模型答完再更新吗？先在仓库根目录跑三项 Go 测试。它们用临时目录、可控时钟和测试收件箱，不需要等待真实时间流逝。

```sh
(cd go && go test -count=1 -v ./internal/schedule -run '^Test(MixedCalendarAdmission|DeliveryWaitsForInboxNotModel|FailedDeliveryCanBeRetriedByOneWriter)$')
```

先读 [TestMixedCalendarAdmission](../../go/internal/schedule/host_test.go)，在收件箱回调处停下。七个任务都发往同一个会话。`at` 和 `after` 各自投递，其余五项周期提醒合批。你应该看到 **3 次投递、7 份任务回执**。数消息和数任务会得到不同的答案。

再看 [TestDeliveryWaitsForInboxNotModel 和拒收用例](../../go/internal/schedule/dispatch_test.go)。这次只跟一项每分钟到期的任务。先把时间列抄下来，盖住后两列，再顺着 [Go dispatch](../../go/internal/schedule/dispatch.go) 的 `inboxes[key.owner]`、`advance`、`put` 和 `held` 挨个推。

| 时点 | 收件箱和任务表 | 哪个条件决定下一步 |
| --- | --- | --- |
| 首次扫描，最近到期点是 09:02 UTC | 收件箱接收第 1 批，任务已经推进到 09:03 | 有消息编号，模型还没空闲 |
| 时钟再走 5 分钟 | 投递次数仍是 1 | `held` 里还有这项任务，不能重入 |
| 关闭 `idle` 通道，再扫描两次 | 只再投递 1 批，补到最后的 09:04，任务结束 | 规则已经耗尽 |
| 单独重做，第一次接收就失败 | 没有交付回执。两个写者竞争重试，合计只接收 1 次 | 重读已提交的任务表，检查谁已经推进了它 |

对照原版 [deliverDue](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/schedule/schedule/src/runtime.ts#L263-L329) 和 [TS dispatch](../../ts/schedule.ts)，标出选目标、确认入队与更新任务的位置。回到 [SDK 接收端](../../go/cmd/dsh/sdk_app_tools.go) 找 `receiveSchedule`，再看[三端进程测试](../../tests/applications.mjs)中 `delivers a due reminder` 的重开断言。这条测试经过真实会话收件箱，模型用回环服务。

**重启时 `held` 已经丢了。** 沿[收据与待处理消息实验](calendar.md#6提醒已送到下一分钟能再送吗)做四次重开。旧消息有收据时，先看收件箱再决定是否唤醒它。若入队后、任务表提交前停机，三端都能重复投递同一个到期点。当前课程 SDK 只向已加载的已有会话投递。

想复算停机两年的补发日期，继续做[收银台重启补发实验](calendar.md)。在阅读器里也能打开实验与输入表。可从 [Go 时间断言](../../go/internal/schedule/contract_test.go)、[Go 调度窗口](../../go/internal/schedule/window.go) 和[原版向量核对程序](../../tests/compare-calendar.mjs)直接追到取值过程。
