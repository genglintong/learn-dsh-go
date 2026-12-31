# 259 同一个名字出现三次能改哪一个

上一章留下一个容易踩坑的地方。加载配置时，按 `id` 可以找到最后一项。现在界面出现一个“修改价格”按钮，仓库里两个分组都注册了 `price`。按下按钮应该改哪一个？把这个问题先还原成一串名字。

在 `go` 目录运行

```sh
go run ./cmd/learn 259
go test -v ./_work -run '^Test259'
```

在 `_work/259_editaddress.go` 补全 `EditAddresses`。先读[用例](../go/learn/259_editaddress_test.go)，再对照[参考实现](../go/learn/259_editaddress.go)。

## 一次遍历为什么会误判

第一遍遇见 `price` 时，你还不知道后面会不会再出现。若马上把它加入结果，第二次遇见要回去删除它。更隐蔽的写法是遇一次加入、再遇一次删除。输入三个 `price`，它居然又回到了名单。

1. 第一遍只计数，包含停用的条目。停用和重名是两个不同问题。
2. 第二遍沿原列表访问。仅输出名字非空且次数恰好为一的条目。直接遍历 Go 的映射会丢失原顺序。
3. 把返回切片第一个元素改掉，确认原列表没变。编辑器的候选名单应当独立于加载器持有的列表。

## 进阶实作　标记冲突而不丢失地址

```sh
go run ./cmd/learn -deep 259
go test -overlay=./_deep259/overlay.json -v ./internal/profile -run '^TestDeep259'
```

在 `_deep259/compose.go` 重建 [`unique`](../go/internal/profile/compose.go)，用[进阶测试](../go/internal/profile/deep259_test.go)检查。

## 进阶练习多保留一位信息

[配置树的遍历](../go/internal/profile/compose.go) 遇到分组会继续检查其子项。进阶实现返回映射，调用处需要区分三种状态。

| 两值取出的结果 | 含义 | 能否再插入同名项 |
| --- | --- | --- |
| `ok == false` | 名字尚未出现 | 可继续检查 |
| `ok && row != nil` | 找到唯一候选 | 否 |
| `ok && row == nil` | 名字有歧义 | 否 |

故意把冲突项从映射里删掉，再看测试对“仍占用这个地址”的检查。读候选时看值，查重时看键是否存在。若一直用单返回值，两种错误会互相抵消。

## 原版 DSH 怎样限制编辑入口

先看 [`flatten`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L20-L22)，它把配置里的组也展开。原版取得可编辑集合走的是加载器的 [`entries`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L50-L54)，会先筛出由 include 管理的条目，再用 [`counts`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L51-L54) 排除重复标识。课程没有复制整棵插件运行树，以显式输入的配置树作为候选来源。

对照 [TS 的 unique](../ts/profile-document.ts) 和 [编辑器中的 active](../ts/profile.ts)。前者保留冲突事实，后者只保留明确的条目对象。再回看共享输入 `duplicate`，想一想为什么读取结果可以确定，编辑操作仍然不能擅自选择其中一个。

[258 新价格为何抹掉旧标签](258-patchorder.md) ← [全书目录](README.md) → [260 去掉我的改动之后原价是多少](260-inherited.md)
