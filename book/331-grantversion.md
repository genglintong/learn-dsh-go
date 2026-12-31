# 331 为什么能撤销旧授权却不能新增

库存插件曾在旧宿主上通过人工确认。升级以后，管理员想撤销这项旧许可，同时给新宿主申请一次试用。若把“目标版本必须等于当前运行时”写在函数最开头，第一件事就永远做不成。

在 `go` 目录运行

```sh
go run ./cmd/learn 331
go test -v ./_work -run '^Test331'
```

在 `_work/331_grantversion.go` 补全 `AdjustGrant`。先读[用例](../go/learn/331_grantversion_test.go)，再对照[参考实现](../go/learn/331_grantversion.go)。

## 先按动作区分风险

| 动作 | 目标 | 是否确认风险 | 预期 |
| --- | --- | --- | --- |
| 新增 | 当前版本 | 否 | 拒绝 |
| 新增 | 其他版本 | 是 | 拒绝 |
| 新增 | 当前版本 | 是 | 去重加入 |
| 撤销 | 旧版本 | 否 | 只删指定项 |

练习先判断新增请求的条件，再复制切片。`slices.DeleteFunc` 可能改动底层数组，直接对调用方的切片做删除，操作前的历史快照也可能跟着变。去重再加入后连续调用两次，观察列表里仍只有一条同版本记录。

## 进阶实作　加锁后重读再写精确版本例外

```sh
go run ./cmd/learn -deep 331
go test -overlay=./_deep331/overlay.json -v ./internal/plugin -run '^TestDeep331'
```

在 `_deep331/compatibility.go` 重建 [`SetVersionExemption`](../go/internal/plugin/compatibility.go)，用[进阶测试](../go/internal/plugin/deep331_test.go)检查。

## 为什么不能把文件读到加锁前

设两个编辑器都读到了空表。第一个写入水果插件，第二个根据自己手上的旧副本写入价格插件，哪怕每次替换都完整，第一条记录还是丢了。锁要包住重读、判断、生成新内容和替换这整段操作。

原版 DSH 用 [`setProfileVersionExemption`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L113-L124) 确认新增时的风险和实际版本，进 [`withFileLock`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L126-L132) 后重读上章的文件健康状态，最后才 [`writeFileAtomic`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L133-L140)。进阶用例还要求撤销最后一项后删掉空键。对照 [TS 版本](../ts/plugin-compatibility.ts)和 [Go 写入器](../go/internal/atomicwrite/publish.go)。把上一章的坏记录放回来，确认即使这次目标合法，也要先修复文件才有资格写回。

[330 一条记录坏了还能读取其他项吗](330-policyhealth.md) ← [全书目录](README.md) → [332 一个坏包为什么还能被停用](332-selectbundle.md)
