# 155 程序抛错后还能用上一次的值吗

## 把异常放在赋值的前一行

上章给同名价格留出了空间。现在旧价格是 6，下一段程序想换成 8，中途却失败。先把两种失败写到纸上，每行代表一种独立的第二轮。两次实验都从旧价格 6 起步。

```ts
throw new Error("early"); const price = 8
const price = 8; throw new Error("late")
```

如果见到异常就丢弃所有新值，第二行里已经完成的赋值也会消失。如果一开始就拿新名字覆盖旧值，第一行会把旧价格无端抹掉。关键问题是读取这个变量时能否得到值。

在 `go` 目录运行

```sh
go run ./cmd/learn 155
go test -v ./_work -run '^Test155'
```

在 `_work/155_ptcretain.go` 补全 `AfterProgram`。先读[用例](../go/learn/155_ptcretain_test.go)，再对照[参考实现](../go/learn/155_ptcretain.go)。

## 用指针表示一个尚未完成的声明

复制旧表，再遍历读取结果。`nil` 表示读取器还拿不到值。新价格是 0 时，指针非空，价格就应该替换成 0。请把判断临时改成只接受正数，看看哪个用例会失败。再把旧表和新表都打印一次，确认读者上一次的输入没有被你写回。

真实程序还有对象和闭包，直接把所有值编码成 JSON 会丢失函数。打开 [Go 嵌入的运行时代码](../go/internal/ptc/guest.js)。读取器和值一直留在解释器里面，宿主只需知道下一次编译允许带入哪些名字。于是又出现一道检查，不能接收本次编译根本没交代过的名字。

## 原版 DSH 在什么时刻取值

在 [`compile`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/evaluators/scoped-repl.ts#L233-L253) 里找被替换的旧值。[`adoptCompiled`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/evaluators/scoped-repl.ts#L274-L282) 核对读取器已经准备好，保存它们。到下一次 [`currentValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src/evaluators/scoped-repl.ts#L284-L291) 才调用读取器，遇到未完成的声明就尝试回退。共享实验还会先打印 42 再抛错，检查错误报告保留输出，下一次依然读得到已经完成的变量。

## 进阶实作　接收经过核对的变量名

```sh
go run ./cmd/learn -deep 155
go test -overlay=./_deep155/overlay.json -v ./internal/ptc -run '^TestDeep155'
```

在 `_deep155/realm.go` 重建 [`retainedKeys`](../go/internal/ptc/realm.go)，用[进阶测试](../go/internal/ptc/deep155_test.go)检查。

在 `retainedKeys` 拒绝多出的名字和重复项。复制接收到的切片，再试着修改发送方那一份。对照 [TS 工作线程](../ts/ptc-worker.ts)里的变量交接。课程把编译器知道的名字与解释器报告的名字分开验证，切换不同会话时不会靠同一份变量表继承状态。

[154 第二段程序该带上哪些变量](154-ptccopy.md) ← [全书目录](README.md) → [156 调用交出去后还能改掉参数吗](156-ptcfreeze.md)
