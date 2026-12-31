# 149 一份归档应该带走哪些子任务

## 从根会话出发画四条边

用户要求“连子任务一起保存”。上章只处理单个会话，直接遍历磁盘目录会收进无关会话，直接拿所有带父编号的节点又会把用户自己开的侧分支一起带走。先画一棵小树。

```text
root
  a        委派
    g      委派
  side     独立分支
    other  委派
  b        委派
```

如果只看当前节点，`other` 好像也符合要求。现在沿父链从它回到根，途中经过了一条独立分支边。这时便能说清楚条件，沿途每一条边都必须表示委派。

在 `go` 目录运行

```sh
go run ./cmd/learn 149
go test -v ./_work -run '^Test149'
```

在 `_work/149_exporttree.go` 补全 `ExportChildren`。先读[用例](../go/learn/149_exporttree_test.go)，再对照[参考实现](../go/learn/149_exporttree.go)。

## 用最小树做两次破坏

练习只放 `root,a,g,b`。先关闭 `include`，结果应该只有根。再打开它，用“先记当前编号，再钻进孩子”的顺序得到 `root,a,g,b`。把 `a` 改成独立分支，输出立即缩成 `root,b`。如果还看到 `g`，说明你把递归调用放在了筛选条件外面。

再让最后一位成员重复使用根的编号。若只在访问结束时标记，重入过程中还看不到这层标记。进入分支前先写入 `seen`，能让同一编号最多写一次。

## 原版 DSH 怎么决定输出顺序

[`sessionLogZipEntries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L347-L364) 在是否包括后代的判断之前先产生根条目。[`collect`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L365-L385) 依据踪迹中的顺序读取后代，每次先检查来源、编号与重复，再读该日志并进入下一层。[`safeSessionIdSegment`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export/src/archive.ts#L318-L329) 将编号变为可用的路径片段。转换后若发生同名碰撞，课程拒绝含糊的压缩包。

## 进阶实作　按委派树顺序装入后代日志

```sh
go run ./cmd/learn -deep 149
go test -overlay=./_deep149/overlay.json -v ./internal/sessionexport -run '^TestDeep149'
```

在 `_deep149/archive.go` 重建 [`walkSubagents`](../go/internal/sessionexport/archive.go)，用[进阶测试](../go/internal/sessionexport/deep149_test.go)检查。

进阶实现维护一摞“还没读完的同级列表”。读到 `a` 时根层留下 `b`，顶层变成 `g`，弹出空层后再回到 `b`。[TS 的 logs](../ts/export-archive.ts) 把孩子倒序压栈，先取出的仍然是第一个。两端均在访问后代时单独打开对应日志。让读取第二个节点的回调返回错误，后面的访问必须停止，成品也不能留下。

[148 查询补出的结尾能不能装进归档](148-rawprefix.md) ← [全书目录](README.md) → [150 两份同内容的附件要留几份](150-assetkey.md)
