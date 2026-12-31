# 283 改了主题色为什么地址还在

试着用 `replace` 提交一张只有颜色的表单。若把整张表单直接交给配置编辑器，启动连接时用过的地址就从磁盘上消失了。如果把旧配置整个留着，又会让用户刚刚清空的颜色重新出现。

在 `go` 目录运行

```sh
go run ./cmd/learn 283
go test -v ./_work -run '^Test283'
```

在 `_work/283_coldfields.go` 补全 `KeepOrdinary`。先读[用例](../go/learn/283_coldfields_test.go)，再对照[参考实现](../go/learn/283_coldfields.go)。

## 把地址和颜色分开

| 中间状态 | 地址 | 颜色 |
| --- | --- | --- |
| 原始配置 | 本地 | 绿 |
| 移走在线字段后 | 本地 | 缺席 |
| 把新的蓝色写入 | 本地 | 蓝 |

动手时先复制那些没有交给界面的键，再接收允许编辑的键。把第三行换成空提交，旧的绿色就不应该出现。程序之后可能从默认值算出新颜色，这是读取时的决定，不能回头把旧覆盖再存一次。

小练习只演示合成，因此会跳过无权写入的字段。真正的服务还要拒绝整个非法请求，让界面知道改地址没有成功。可以把地址混在颜色旁边一并提交，确认两者都没有落盘。

## 进阶实作　保留受保护的兄弟字段

```sh
go run ./cmd/learn -deep 283
go test -overlay=./_deep283/overlay.json -v ./internal/settings -run '^TestDeep283'
```

在 `_deep283/path.go` 重建 [`Strip`](../go/internal/settings/path.go)，用[进阶测试](../go/internal/settings/deep283_test.go)检查。

## 祖先能不能被整块替换

原版 DSH 的 [`isVolatilePath`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/schema.ts#L74-L79) 判定从根往下是否已经经过允许在线修改的节点。允许写 `page.accent`，不等于允许把 `page` 整块删掉。直接提交一个对象时，[`validatePaths`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L400-L410) 会继续沿已声明的子字段核对。最后 [`strip`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L411-L422) 从旧配置中剥离可编辑部分。

读 Go 的 `permitted` 和 [TypeScript 的 strip](../ts/settings-path.ts)。一个负责拒绝越权输入，一个负责保存其余字段。进阶用例另外放入一个未知的普通配置键。即使界面完全不认识这个键，只要用户没有改它，重新保存后它就应该仍然存在。

[282 撤销一个字段和移走一个元素](282-resetfield.md) ← [全书目录](README.md) → [284 一批修改应该在哪一步校验](284-formcheck.md)
