# 263 关掉功能和卸掉功能有何不同

同事想临时关掉一个功能，顺手把它从当前配置中删掉，重启后它又出现了。回到第 260 章的表格看 `Inserted`。如果这个插件由部署包引入，删掉本地修改只会暴露部署包的原值。现在要给“移除”这个动作加上准确的边界。

在 `go` 目录运行

```sh
go run ./cmd/learn 263
go test -v ./_work -run '^Test263'
```

在 `_work/263_ownentry.go` 补全 `RemoveOwned`。先读[用例](../go/learn/263_ownentry_test.go)，再对照[参考实现](../go/learn/263_ownentry.go)。

## 先证明是本层添加的

拿出三张记录卡。第一张添加 `a` 和 `b`，第二张修改 `a`，第三张修改从部署包继承的 `c`。尝试先删 `c`。如果你一看到它的名字就删除修改记录，操作最后虽返回了失败，文档却已经丢掉一行。

1. 在原始输入中寻找当前层对目标的插入证据。找到修改行不够。
2. 找不到就返回失败与原内容。不能为了凑出成功状态，改写上游部署包。
3. 确认归属后再构造新列表，删除目标的插入及其所有修改。保留其他功能及它们的先后次序。

## 进阶实作　按所有权移除本层插件

```sh
go run ./cmd/learn -deep 263
go test -overlay=./_deep263/overlay.json -v ./internal/profile -run '^TestDeep263'
```

在 `_deep263/document.go` 重建 [`remove`](../go/internal/profile/document.go)，用[进阶测试](../go/internal/profile/deep263_test.go)检查。

## 把一层的插入行再拆开

实际文件的一张卡里可以装一组插件。先连续插入 `a`、`b`，末尾同一个列表能容纳它们。接着修改 `a`，再插入 `c`。这时文件末尾是修改记录，不能跳过去把 `c` 塞回最早那个列表，否则改写了动作顺序。

```sh
go test -v ./internal/profile -run '^(TestProfileEdit|TestDeep263Ownership)$'
```

看 [完整的增删测试](../go/internal/profile/editor_test.go)。两次插入只有一张卡，追加修改和新插入后共有三张。删掉 `a` 后，`b` 仍能查询到。最后删完所有本层新增项，页首说明和空列表应当恢复。

## 原版 DSH 的三个入口

[`insert`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L133-L147) 先检查重名，再复用末尾无目标的插入列表。[`editRow`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L119-L124) 可以编辑尚未激活的条目，普通编辑另有激活状态要求。[`remove`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L158-L177) 在文档草稿中倒序删除并检查是否确有插入，缺证据就拒绝提交。对照 [TS 的编辑入口](../ts/profile.ts) 和 [文档操作](../ts/profile-document.ts)。

小练习采用先查再构造结果的两遍做法，真实实现可以边扫边改临时草稿。两种做法都要保证失败时对外可见的文件没有变化。

[262 重置价格为什么旧值又冒出来了](262-resetpatch.md) ← [全书目录](README.md) → [264 看到锁文件该等还是接管](264-lockowner.md)
