# 330 一条记录坏了还能读取其他项吗

上章的授权记录已经落盘。第二天用户手工补了一行，只写了包名，忘了版本。宿主启动时整份拒绝，会让无关的插件也突然停用。遇到坏行就跳过再自动保存，又会默默删掉用户刚写的内容。

在 `go` 目录运行

```sh
go run ./cmd/learn 330
go test -v ./_work -run '^Test330'
```

在 `_work/330_policyhealth.go` 补全 `RecordHealth`。先读[用例](../go/learn/330_policyhealth_test.go)，再对照[参考实现](../go/learn/330_policyhealth.go)。

## 同一份文件回答两个问题

```json
{
  "fruit@1.0.0": ["0.2.3-alpha.3"],
  "unversioned": ["1.0.0"]
}
```

把读操作缩成一串布尔值。整个文档可以解析，第一项合法，第二项不合法。循环结束时保留数为一。写入许可还要求所有记录都能解释，因此此时只读。

换成截断的 JSON。无法确定原来有几条记录，返回零项并禁止写入。最后再想文件从未创建时怎么办。这一次可以从空集合开始。把它和内容损坏归入同一个错误会让新用户无法保存第一次授权。

## 进阶实作　保留有效项并冻结有损写回

```sh
go run ./cmd/learn -deep 330
go test -overlay=./_deep330/overlay.json -v ./internal/plugin -run '^TestDeep330'
```

在 `_deep330/compatibility.go` 重建 [`ReadCompatibility`](../go/internal/plugin/compatibility.go)，用[进阶测试](../go/internal/plugin/deep330_test.go)检查。

## 原版 DSH 把警告交给谁

看 [`readProfileCompatibility`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L62-L70) 里单独处理的文件不存在分支。根对象必须是记录表，数组和空值都不行。循环中 [`isVersionList`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L78-L91) 检查整条版本列表，遇到坏值跳过整条记录，保留可解释的其他记录。[`rewritable`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/profile-compatibility.ts#L90-L93) 取决于警告数量，渲染列表的调用者和写文件的调用者需要看不同字段。

实际写进临时文件之后，先断言仍能取出 `fruit@1.0.0`，再断言一条警告和不可写。对照 [TS 的 readProfileCompatibility](../ts/plugin-compatibility.ts)，两端会限制读入量并收窄警告内容。原版内部警告可携带文件名，课程对外只给分类，避免暴露本机目录。

[329 作用域包名里有两个符号怎么拆](329-exactpair.md) ← [全书目录](README.md) → [331 为什么能撤销旧授权却不能新增](331-grantversion.md)
