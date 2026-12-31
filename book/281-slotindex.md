# 281 为什么数组末尾有时可以写

托盘现在只有一只纸盒。界面想放第二件商品，发出路径 `["tray","1"]`。它还想给第二只盒子改名，发出 `["tray","1","name"]`。两个请求都有下标 1，为什么只能先接受第一种？

在 `go` 目录运行

```sh
go run ./cmd/learn 281
go test -v ./_work -run '^Test281'
```

在 `_work/281_slotindex.go` 补全 `SlotIndex`。先读[用例](../go/learn/281_slotindex_test.go)，再对照[参考实现](../go/learn/281_slotindex.go)。

## 让字符串真正成为下标

路径分量统一用字符串表示。遇到对象，`"01"` 可以是一个正常的键。走到数组才需要解析成整数。

1. 调用 `strconv.Atoi`。这一步会接受前导零和加号，解析成功仍然不够。
2. 把解析后的整数按十进制写回来，要求拼写完全一致。再单独拒绝负数和溢出。
3. 小于长度就定位已有成员。等于长度时只能写一个完整的新成员。更大的位置会留下空洞，一律拒绝。

| 数组长度为 1 | 结果 | 理由 |
| --- | --- | --- |
| 设置 0 的名称 | 接受 | 已有对象可以继续往下走 |
| 设置 1 为完整对象 | 接受 | 追加一项 |
| 设置 1 的名称 | 拒绝 | 还没有第二个对象 |
| 取消 1 | 拒绝 | 没有第二个对象可删除 |

## 进阶实作　区分已有下标与追加位置

```sh
go run ./cmd/learn -deep 281
go test -overlay=./_deep281/overlay.json -v ./internal/settings -run '^TestDeep281'
```

在 `_deep281/path.go` 重建 [`arrayIndex`](../go/internal/settings/path.go)，用[进阶测试](../go/internal/settings/deep281_test.go)检查。

## 看原版 DSH 在哪里判断剩余路径

[`applyPathOp`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L86-L91) 从头部取出一段。若当前容器缺席，先查询模式里的默认容器。[`Number`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L91-L95) 所在条件同时检查拼写、范围、动作和还剩几段。顺着 [`splice`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L95-L100) 再读一次就能分清追加、替换和删除。

Go 版先用一个小函数返回下标与是否接受，调用者 `editPath` 决定本次能否追加。[TypeScript 对照](../ts/settings-path.ts) 直接把规则放在数组分支。试着把判断放宽成 `i <= size`，进阶测试里删除不存在的末尾、向空对象下钻都会失去保护。

[280 为什么替换会让主题色变回蓝色](280-formmerge.md) ← [全书目录](README.md) → [282 撤销一个字段和移走一个元素](282-resetfield.md)
