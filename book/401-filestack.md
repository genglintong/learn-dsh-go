# 401 两个分店能否引用同一份价格表

东店和西店都引用同一份价格表。为了防止无限递归，你给遍历函数加了一个全局“已经读过”集合。程序终于不会卡住，可西店没有价格了。如何既允许两条路径共享一个文件，又能拦下东店引用总店的回环？

在仓库的 `go` 目录运行下面两条命令。第一次先看哪条断言失败。

```sh
go run ./cmd/learn 401
go test -v ./_work -run '^Test401'
```

打开 `_work/401_filestack.go`，补全 `WalkFiles`。先读[测试输入和预期](../go/learn/401_filestack_test.go)，再核对[参考实现](../go/learn/401_filestack.go)。

## 画出三层调用栈

图可以用 `map[string][]string` 表示，键是当前文件，值是它引用的文件。叶子节点的值可以是 `nil`，仍然是一个存在的文件。

```text
店 → 东 → 价
   → 西 → 价
```

1. 进入东店之前，当前祖先只有店。访问第一份价格时集合为 `{店, 东, 价}`。进入节点时登记，紧接着用 `defer delete` 安排离开时删除。
2. 东店返回后集合只剩店。现在西店也可以访问价。读完的访问序列是 `店 东 价 西 价`，价格出现两次。
3. 把东店的引用改成店。检查到目标已在当前链上，记录不完整并返回这一层。不要把西店也提前结束。结果应是 `店 东 西 价`。

## 用反例检查实现

用 `children == nil` 判断文件缺失也会误报，因为无子项的价正好是 nil。改成 `children, present := files[file]`。阅读器的第三种输入会删去东店文件，检查西店仍然保留自己的价格。

## 原版 DSH 怎样处理这一步

- [`ancestors`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/collect.ts#L129-L148)　跟到对规范路径的祖先集合检查。文件没有落盘时还要单独看 initial 分支，不能把找不到文件一概视为空数组。
- [`ancestors.delete`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/collect.ts#L162-L179)　注意 finally 同时覆盖成功和抛错，第二个分店访问相同文件时不应该看到前一个分支残留的状态。
- [`walk`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema/collect.ts#L181-L197)　先为当前路径建立结果再验证元数据，局部失败后继续下一个位置，读回可用项和对应的诊断。

原版在每份 include 内重新应用局部补丁，用祖先集合识别循环。Go 的 `visitInclude` 与 TS 的同名函数还将路径限制在当前配置目录，拒绝链接，并给嵌套层数和收集条数设上限。文件缺席可以使用显式给出的 `initial`，只在内存使用，坏文件不能借它掩盖。根补丁不会因为看见子文件里的同名 ID 就改掉它。

## 进阶实作　两个分店能否引用同一份价格表

```sh
go run ./cmd/learn -deep 401
go test -overlay=./_deep401/overlay.json -v ./internal/launcher -run '^TestDeep401'
```

编辑 `_deep401/include.go` 中的 `visitInclude`。用[进阶断言](../go/internal/launcher/deep401_test.go)检查，再沿 [Go 运行时](../go/internal/launcher/include.go)和 [TypeScript 的 `visitInclude`](../ts/launcher-include.ts)分别追踪同一个输入。

对照进阶测试的 `/0/include/0` 与 `/1/include/0`。两次加载同一文件，位置为什么不同？然后真的创建 `price.yml`，让它引用自己。预期诊断落在当前分支，栈最终为空，旁边的兄弟项仍可读。

[400 让同一份声明跟随本次工作目录](400-pathdefault.md) ← [全书目录](README.md) → [402 同一插件出现两次需要几份定义](402-configref.md)
