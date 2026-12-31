# 262 重置价格为什么旧值又冒出来了

茶的初始价是 7。你先写了一个覆盖把它改到 12，后来又补了一行把它改到 15。点“恢复默认”后页面显示 12。文件保存成功，程序重启也没有报错，可你刚刚明明选的是 7。哪一步少做了工作？

在 `go` 目录运行

```sh
go run ./cmd/learn 262
go test -v ./_work -run '^Test262'
```

在 `_work/262_resetpatch.go` 补全 `ClearOverride`。先读[用例](../go/learn/262_resetpatch_test.go)，再对照[参考实现](../go/learn/262_resetpatch.go)。

## 先复现一次错误的撤销

把三行排在一起。第三行还有一个状态变化，插件暂时停用。

```yaml
- id: a
  config: {price: 12}
- id: b
  config: {price: 9}
- id: a
  disabled: true
  config: {price: 15}
```

先只清除最后一行里的 `config`。重新合成后，第一行留下的 12 又能生效了。再只删除所有 `a` 行。价格这次对了，停用状态却被你顺手改了回来。

小练习中逐行复制，把目标的改价部分清空，再检查它是否还携带禁用标志。返回一个新切片，第二次做同样操作时应该得到相同结果。真实文档还能包含其他字段，判断空行不能只看禁用标志。

## 进阶实作　按节点撤掉全部价格覆盖

```sh
go run ./cmd/learn -deep 262
go test -overlay=./_deep262/overlay.json -v ./internal/profile -run '^TestDeep262'
```

在 `_deep262/document.go` 重建 [`replace`](../go/internal/profile/document.go)，用[进阶测试](../go/internal/profile/deep262_test.go)检查。

## 真实编辑器的两个方向

日常改价需要找到最后一个可写位置。重置则要从尾到头检查目标的所有修改行，把配置字段全部撤销。反向走可以避免一个常见错误，切片删除第 i 项后，原来的下一项会向左移动，正向循环直接加一就漏掉它。

读 [YAML 节点的处理](../go/internal/profile/document.go) 时，在 `drop` 前检查一次注释。删除第一个节点后，文件开头的说明应该还在。对照 [TS 的 Patch.replace](../ts/profile-document.ts)，尝试把测试输入缩成最后一项，验证空列表还可以再次读取。

## 原版 DSH 如何决定删哪一行

[`replaceConfig`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L180-L191) 先向修改函数提供当前与继承两份值。[`isDeepStrictEqual`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L192-L205) 判断新值是否已等于继承值。相同就删除所有目标覆盖，只剩地址的行可以整体删掉，含有其他信息的行留下。[`deleteItem`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor/src/index.ts#L26-L34) 再为注释找一个新位置。

这也是第 260 章为什么需要算出继承值。把 7 再写成一条显式覆盖，今天看起来相同，明天部署包把底价改为 8，显式写死的 7 就不会跟着更新了。

[261 编辑器为什么不能顺手算个值](261-literalpatch.md) ← [全书目录](README.md) → [263 关掉功能和卸掉功能有何不同](263-ownentry.md)
