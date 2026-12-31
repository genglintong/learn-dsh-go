# 436 插入新会话以后翻页会不会重复

现在把游标接到真实的列表上。店铺今天有三个同一毫秒创建的会话 `c、a、b`，昨天有 `d`。收银台还打开着一个会话，后台有一个子代理。编辑器想找的是可恢复的记录。

先在纸上写下第一页，然后把一条较新的记录插到列表头部。要求第二页从上次看到的位置继续。

在仓库的 `go` 目录先生成练习。预测第一次会在哪一条断言失败，然后执行测试。

```sh
go run ./cmd/learn 436
go test -v ./_work -run '^Test436'
```

打开 `_work/436_acppage.go`，补全 `DeskPage`。先读[测试输入和预期](../go/learn/436_acppage_test.go)，再核对[参考实现](../go/learn/436_acppage.go)。

## 第四步　分开选择可见项与切页

1. 把 `Created` 从大到小排。时间相同时按 `ID` 字节从小到大排。`slices.SortFunc` 会原地操作，先复制输入，避免无意中改变上层存储返回的数组。
2. 略过活动项和子代理。第二次请求带着上一章的 `(20,b)`。把它当作一个虚拟行，用刚才同一把比较器跳过排序结果小于或等于它的行。
3. 遇到 `a` 记下最后显示行，再遇到 `b` 覆盖它。此时刚好两行，还不知道后面有没有下一页。
4. 继续看见合格的 `c` 才能回答还有下一页。返回 `b` 的键，保留 `c` 供下次读取。第二次新插入的 `new` 排在游标之前，跳过。`c、d` 都进了第二页，刚好填满也没有续读键。

只靠 Go 即可验证这个算法。若熟悉 SQL，可以把条件翻译为“时间更早，或者同一时间且编号更大”。

## 用反例检查实现

将续读条件改成只比较时间。第二页的 `c` 消失了。再把游标换成多读的那一条，`c` 还是会消失。前一个问题出在排序键，后一个出在记录边界。保留这两条独立的回归断言，比单测页数更容易找出错因。

## 原版 DSH 怎样处理这一步

- [`filtered`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L304-L318)　查出已打开、正在打开、插件内部持有的会话以及子代理各如何被排除，别让这些记录耗费页长。
- [`isAfterSessionListCursor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L498-L506)　对比原版时间比较和编号比较的方向，为什么相同时间不能全跳过？这里按 UTF-8 字节比较。
- [`nextCursor`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/acp/acp/src/index.ts#L319-L333)　在真正输出页尾编号之前确认后面还有合格记录，区分翻页的依据与下一页第一行。

原版还会检查工作目录是否为绝对路径和当前筛选目录是否一致。Go 和 TS 的真实列表也做了目录筛选，基础题只留下活动与子代理两个维度。原版能同时查询激活中、活动表和共享会话服务，课程的每条连接用自己的活动表。跨进程写入还有独立的存储占用检查。

## 进阶实作　插入新会话以后翻页会不会重复

```sh
go run ./cmd/learn -deep 436
go test -overlay=./_deep436/overlay.json -v ./internal/acp -run '^TestDeep436'
```

编辑 `_deep436/session.go` 中的 `list`。检查[进阶断言](../go/internal/acp/deep436_test.go)，再对照 [Go 运行时](../go/internal/acp/session.go)和 [TypeScript 的 `list`](../ts/acp.ts)。

运行进阶测试，辨认 `foreign`、`child` 和 `open` 三条较新的记录分别在哪个条件被过滤。把 `open` 从活动表删掉再试，首页会提前一位。这个实验也说明游标只保存排序位置，不能提供数据库快照隔离。想看到插在首页的新会话，需要重新从第一页开始。

[435 下一页凭什么从这里继续](435-acpkey.md) ← [全书目录](README.md) → [437 文字、链接和图片怎么排回原位](437-acpblocks.md)
