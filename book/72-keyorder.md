# 72 参数顺序变了，还算同一次工具调用吗

模型两次要求读取同一个文件。第一次参数是 `{"file_path":"f","offset":1}`，第二次是 `{"offset":1.0, "file_path":"f"}`。网络上传来的字符不同，文件工具却会从同一行开始读。如果直接拿原始字符串判断有没有重复，这次就会漏掉。

## 在 Go 里先写一个小判定器

在 `go` 目录运行，先读 [Test72](../go/learn/72_keyorder_test.go)，再打开 `_work/72_keyorder.go`。

```sh
go run ./cmd/learn 72
go test -v ./_work -run '^Test72'
```

给 `SameCall` 的两个输入都加上换行或空格。直接比较字符串会失败。先约定这里比较的是**同名工具、合法 JSON 对象**，两次请求是否真的读到了相同文件内容留给文件工具判断。

1. 把每个字符串解码到 `map[string]any`。对象的键顺序会丢掉，在这里正合适。拒绝 `null`，它可能解码成一个空指针而不报错。
2. 再用 `encoding/json` 编码。Go 的编码器会排序普通字符串键。对本题给出的英文字段，两边得到相同的结果。数字 `1.0` 和 `1` 也归一到了相同的数值。
3. 单独试一项嵌套的任务清单。交换一项里的 `content`、`status`，结果仍相同。调换两个任务的位置，结果必须不同，任务的先后顺序本来就是输入的一部分。
4. 再把数字改成字符串 `"1"`，或者把路径从 `"f"` 改成 `"./f"`。这两组都应该判成不同。这里没有调用文件系统，也没有替工具填默认值。

看[Go 参考实现](../go/learn/72_keyorder.go)。这个小版本能练清楚比较结构和比较文字的差别。生产代码还要处理跨语言的枚举顺序。

## 原版 DSH 先做哪一步

按 [`sortJsonValue`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L104-L115)、[`canonicalize`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L117-L120)、[`JSON.stringify`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L212-L220) 的顺序读。对象要递归排序。数组内部的对象也要排序，数组自身的次序保持不变。最后用完整的参数与工具名组成同一次调用的判定条件。引入工具名是为了区分两个参数长得一样的工具。

[`previewArguments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L133-L136) 和 [`canonicalArguments`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts#L85-L94) 负责另一个问题，详细提醒里给模型看多少内容。把两条都以 `{"file_path":"lib/` 开头的路径截到六个单元，预览完全一样。若拿这个短串当比较依据，就会错误地认为反复读了同一个文件。截断也不提供脱敏，请避免把密钥放进工具参数。

## 进阶实作　让键顺序稳定下来

```sh
go run ./cmd/learn -deep 72
go test -overlay=./_deep72/overlay.json -v ./internal/progress -run '^TestDeep72'
```

[进阶测试](../go/internal/progress/deep72_test.go)

对照 [Go 的 Canonical](../go/internal/progress/repeat.go) 和 [TS 的 ordered](../ts/sdk-repetition.ts)。用 `{"a":1,"10":2,"2":3,"01":4}` 测试。JavaScript 对象中的合法数组下标名称先按数值枚举，所以顺序是 `2`、`10`、`01`、`a`。`01` 有前导零，属于普通键。单靠 Go 默认字符串排序会把 `01` 放到最前面。

再让 `U+E000` 和 `😀` 作为两个键。原版按 UTF-16 单元排序，表情的第一个单元小于 `E000`，因此表情在前。测试还把结果交回 `Canonical` 处理第二次，要求输出不再改变。这个性质叫幂等，适合检查会被反复读取和回放的数据。

[71 任务清单太长，提醒先保留哪几行](71-excerpt.md) ← [全书目录](README.md) → [73 连续调用两次，插一条记账操作算打断吗](73-streak.md)
