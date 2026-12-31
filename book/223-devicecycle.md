# 223 第二次登录怎样认出这台设备

## 换了一轮登录就该换设备吗

平台开始处理交换请求，宿主还需要说明来自哪台设备。第一次登录时本机没有设备记录。退出之后重新登录，已经没有上一次的账号授权，却依然可能是同一个宿主。把设备和账号存成一个不可分的值，就会在每次退出时丢掉这个区别。

在 `go` 目录运行

```sh
go run ./cmd/learn 223
go test -v ./_work -run '^Test223'
```

在 `_work/223_devicecycle.go` 补全 `DeviceStep`。先读[用例](../go/learn/223_devicecycle_test.go)，再对照[参考实现](../go/learn/223_devicecycle.go)。

## 不要把损坏当作第一次

画一个三行表。没有记录时创建，存在且有效时复用，存在但损坏时报告存储错误。把函数简化成有效就复用、无效就创建，看 `Test223Device` 的第三条断言。记录已经存在却无法解释时，静默换一份会把真正的问题掩盖掉。

再把场景换成同时进入的两个调用者。甲读到缺失，乙也读到缺失。各自创建之后，甲的交换数据和最后保存的记录就可能不一致。只让最后一次写入加锁解决不了这一点。读、判断和写要共享一次修改机会。

## 进阶实作　原子创建并复用设备记录

```sh
go run ./cmd/learn -deep 223
go test -overlay=./_deep223/overlay.json -v ./internal/account -run '^TestDeep223'
```

在 `_deep223/login.go` 重建 [`device`](../go/internal/account/login.go)，用[进阶测试](../go/internal/account/deep223_test.go)检查。

打开 [Go 记录仓库](../go/internal/credentials/store.go) 的 `Modify`。在回调里检查旧记录。若不存在，创建一次随机设备编号并返回新记录。已有记录结构正确时，读出它并返回空修改，交给仓库保留原值。损坏时直接返回错误。

```sh
go test -race -count=10 ./internal/account -run '^TestDeep223Device$'
```

测试会同时启动十二个调用者，只断言它们拿到同一个有效结果。再换成损坏记录，所有自动修复都要停下。测试没有打印编号。[TypeScript 的交换流程](../ts/account.ts) 也在 `modifyRecord` 内判断记录是否存在。

## 原版 DSH 什么时候生成设备记录

先看 [`DEVICE`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L33-L36) 与授权记录用不同的键。到 [`deviceRecord`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L794-L798) 能看到首次创建发生在取得合法回调之后。然后在 [`device_id`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/account/deepseek-account/src/index.ts#L799-L804) 观察它和回调地址一起进入交换。原版允许凭据提供方跨进程保留记录。课程把记录放在宿主内存里，关闭整个宿主再启动就会重新创建。

[222 第二个回调为什么返回 410](222-callbackgate.md) ← [全书目录](README.md) → [224 刚登录为什么不用再查一次资料](224-profileonce.md)
