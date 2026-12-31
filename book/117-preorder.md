# 117 重启以后怎样按顺序列出整棵树

## 进程已经退出，清单从哪儿来

根 R 依次登记报价 P 和税费 T。P 稍后登记 M 与 N，T 登记 X。如果按事件到达根的时间顺序平铺，可能得到 `P T M N X`，读者很难看出 M 属于谁。期望的顺序是 `P M N T X`。父级先出现，读完一条分支才转向同级，这叫先序遍历。

在 `go` 目录运行

```sh
go run ./cmd/learn 117
go test -v ./_work -run '^Test117'
```

在 `_work/117_preorder.go` 补全 `CatalogWalk`。先读[用例](../go/learn/117_preorder_test.go)，再对照[参考实现](../go/learn/117_preorder.go)。

## 在纸上演示一次出栈

栈是后放进去的先出来。下表右端是栈顶。

| 弹出 | 处理 | 下一份栈 |
| --- | --- | --- |
| R | 只展开根，先压 T 再压 P | T P |
| P | 输出 P，倒序压它的孩子 | T N M |
| M | 输出 M | T N |
| N | 输出 N | T |
| T | 输出 T，再压 X | X |
| X | 输出 X | 空 |

把 M 的孩子故意改成 P。没有 `seen`，读到 M 又会回 P。按编号判重后，这条回边会被丢弃。若两条分支都叫 math，按短名判重就会丢掉合法成员。

## 原版 DSH 如何在坏档案旁边继续工作

[`listChildren`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/list-children.ts#L34-L58) 读取单个父级的目录投影。[`listDescendants`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/list-children.ts#L67-L132) 才负责整棵树的顺序、重复编号和诊断。[`project`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent-control/src/list-agents.ts#L27-L37) 把可继续任务和诊断行投给模型，单次任务有不同的可见性规则。课程的 [Go 读取器](../go/cmd/dsh/sdk_tree.go)与 [TS 读取器](../ts/sdk-tree.ts)根据已提交的 V4 记录重建可寻址目录。当前实验没有使用全文搜索。

故障复现见[损坏分支场景](../tests/sdk-nested.mjs)。测试在临时目录中先保存父级、孩子及旁支的字节，给父级日志中段插入坏行，重启后只看到 `price [corrupt]`。再用无效头或缺失文件重试，看到 `price [unavailable]`。税费助手仍在，报价助手的孩子不能绕过坏掉的父目录被发现。列目录没有拉起任何新成员。

## 进阶实作　从多个父目录还原一张有序清单

```sh
go run ./cmd/learn -deep 117
go test -overlay=./_deep117/overlay.json -v ./internal/agenttree -run '^TestDeep117'
```

在 `_deep117/tree.go` 重建 [`Order`](../go/internal/agenttree/tree.go)，用[进阶测试](../go/internal/agenttree/deep117_test.go)检查。

```sh
# 仓库根目录
node --test --test-name-pattern='SDK nested .* (isolates a broken|follows a compressed|cold-resumes)' tests/contract.mjs
```

先核对 `list_agents` 的先后，再确认冷启动追问指向原来那个编号。普通日志和压缩日志都要查，成功列出名字只验证了这条路径的前半程。

[116 为什么孙任务也会占用最后一个名额](116-treeslot.md) ← [全书目录](README.md) → [118 父任务退出后谁还能叫停孙任务](118-stopbranch.md)
