# 363 一个子实例究竟归谁停

上章找到需要重读的模块。现在你看见库存插件在启动时又创建了一个行项目实例，却没有为它单独写配置。直接停止它可能再也开不回来。先找出本轮谁会负责重新创建它。

在 `go` 目录运行

```sh
go run ./cmd/learn 363
go test -v ./_work -run '^Test363'
```

在 `_work/363_fiberowner.go` 补全 `ManagedAncestor`。先读[用例](../go/learn/363_fiberowner_test.go)，再对照[参考实现](../go/learn/363_fiberowner.go)。

## 沿着父指针寻找重建入口

把 `item → stock → group` 画到纸上。箭头表示谁创建了当前实例，它和上章的模块引用边有不同含义。一份代码可以运行好几个实例，每个实例又有自己的父链。

1. 库存有托管行，只有行项目受影响。重载行项目时库存不会重启，不能指望库存顺便重建它。
2. 把库存也加入这次变更，行项目便能由库存的启动流程重建。返回 `stock`。
3. 行项目有自己的托管行时，从当前实例开始就满足条件。无需继续向上爬。

最容易漏掉的是第一种。如果判断条件只写 `managed[id]`，父插件是否重建就被忽略了。

## 原版还要看行指向哪一个实例

原版 DSH 的 [`managed`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L829-L836) 保存当前加载器管理的条目。[`affectedFibers`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L838-L847) 保存的是这次涉及的实例。[`owner`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L843-L853) 从自己开始核对两者，并确认行仍然指向当前实例。旧行曾经指过某个实例，不能证明它今天还负责这个实例。

## 进阶实作　追到本轮确实会重建的祖先

```sh
go run ./cmd/learn -deep 363
go test -overlay=./_deep363/overlay.json -v ./internal/hmr -run '^TestDeep363'
```

在 `_deep363/graph.go` 重建 [`HasOwner`](../go/internal/hmr/graph.go)，用[进阶测试](../go/internal/hmr/deep363_test.go)检查。

进阶版用 `map[string]Fiber` 代替对象关系。先让 stock 和 group 互相作为对方的父级，两个都受管，却都没有受影响。第一次查找应安全返回失败。再把 group 加入变更，第二次才能沿相同的父链找到它。

Go 和 [TS 的 owned](../ts/hmr.ts) 都用已见集合防止异常父链走不完。原版使用运行时真实的父子结构，终点是根 fiber。课堂给出的环是故障注入，用来检查处理外部图数据时能否稳定退出。

[362 改了价格模块哪些插件要重载](362-importwalk.md) ← [全书目录](README.md) → [364 同一批更新哪些必须等重启](364-holdmodule.md)
