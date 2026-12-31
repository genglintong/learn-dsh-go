# 161 让文字和图片留在原来的位置

## 如果把所有图片都放到末尾

继续沿同一个价格实验走。现在你给商品拍了一张小图，想在说明和结论中间插图。先在纸上写出下面三行所属的输出块。练习用一张固定的 1 × 1 PNG，不读取个人相册。

```ts
const picture = await tools.read_image({file_path:"unit.png"})
inspect(picture.width, picture.height)
inspect("start", picture, "end")
```

第一行只有工具结果，不直接产生 `inspect` 输出。第二行给出尺寸。第三行既有文字又有图片。如果把所有文字合在一起再附图，`end` 就跑到图前面了。目标是第一块显示尺寸和 `start`，第二块是图片引用，第三块显示 `end`。

在 `go` 目录运行

```sh
go run ./cmd/learn 161
go test -v ./_work -run '^Test161'
```

在 `_work/161_ptcimage.go` 补全 `GroupOutput`。先读[用例](../go/learn/161_ptcimage_test.go)，再对照[参考实现](../go/learn/161_ptcimage.go)。

## 写一个尽量小的缓冲区

先写一个只收文字的循环，让“单”和“价”合成“单价”。加上图片时，在放图前执行一次 `flush`，把当前非空文字送走，并清空缓存。循环结束再执行一次，交出图片后的“合计”。尝试让两张图相邻，中间没有文字，不能凭空追加一个空的文字块。

正式的图片还有一个归属问题。程序可以自己创建带有宽、高和编号的普通对象。只有宿主从读图工具取回并登记的引用才可以还原为附件。用 [Go 的 programReply](../go/cmd/dsh/sdk_ptc.go)跟踪引用的来源，再回到输出账本检查编号。

## 原版 DSH 的图从哪里来

[`programImage`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L270-L278) 要求原版的程序文件系统能读到图。其他工具返回的 [`images`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L584-L601) 还可能进入结构替换或延迟上下文。最后看 [`renderRunOutput`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src/ptc.ts#L166-L184) 如何在图片边界上清空缓存。课程给程序图像尺寸和附件标识，省去主机路径，目前只对读图链做了这组对照。

## 进阶实作　生成有序的多块工具结果

```sh
go run ./cmd/learn -deep 161
go test -overlay=./_deep161/overlay.json -v ./internal/ptc -run '^TestDeep161'
```

在 `_deep161/output.go` 重建 [`result`](../go/internal/ptc/output.go)，用[进阶测试](../go/internal/ptc/deep161_test.go)检查。

在 [TS 输出构造器](../ts/ptc-output.ts)和 Go 的 `result` 里找到三个出口。没有打印时给出完成提示，截断时追加说明，程序异常时交出诊断。重看[共享用例](../tests/sdk-ptc.mjs)里的 `unit.png`，对比内层事件和外层结果的附件编号，二者必须指向同一个附件。

[160 输出预算还剩几个字节](160-ptcbytes.md) ← [全书目录](README.md) → [162 一次死循环会留下怎样的环境](162-ptcstop.md)
