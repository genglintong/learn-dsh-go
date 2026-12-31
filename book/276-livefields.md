# 276 哪些字段允许在线修改

上次选模型，Go 代码可以直接把默认值写回配置。现在给它做一个设置页。要是直接把插件的配置对象画成表单，用户把页面主题从蓝色改为绿色的同时，也能动到插件初始化时用的地址。正在运行的连接会跟着换吗？

先约定一个有限的例子。商店页面里，`page.accent` 是每次绘制都会读的主题色，`page.host` 是启动时用过一次的地址。只给前者标上 `volatile`。在这里，这个词表示运行期间可以改，和数据能不能保存到磁盘是两件事。

在 `go` 目录运行

```sh
go run ./cmd/learn 276
go test -v ./_work -run '^Test276'
```

在 `_work/276_livefields.go` 补全 `EditableFields`。先读[用例](../go/learn/276_livefields_test.go)，再对照[参考实现](../go/learn/276_livefields.go)。

## 第一次只找出一条路径

1. 拿出 [共用数据](../tests/fixtures/settings.json) 的 `schema.dict.page`。`dict` 把属性名映射到字段的规则，`meta` 描述该字段的约束或用途。
2. 从 `page` 开始。它本身没标记，先别丢掉，继续检查 `accent` 和 `host`。前者留下，后者没有可编辑的后代，返回空。
3. 递归回来时补上父级名字，得到 `page.accent`。若一开始就把普通容器删了，整个颜色选择器都会不见。
4. 把标记挪到 `page`。此时整棵子树获得权限，连地址也包括在内。观察阅读器的第二种输入，想清楚这句声明为什么需要由插件作者决定。

这里的路径字符串方便检查。实际表单保留对象层级、字段类型和约束，否则下一章连数字和字符串都没法区分。

## 进阶实作　按可编辑范围生成表单

```sh
go run ./cmd/learn -deep 276
go test -overlay=./_deep276/overlay.json -v ./internal/settings -run '^TestDeep276'
```

在 `_deep276/schema.go` 重建 [`Form`](../go/internal/settings/schema.go)，用[进阶测试](../go/internal/settings/deep276_test.go)检查。

## 到原版 DSH 找到入口

从 [`SettingsForms`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L223-L236) 开始。服务从配置编辑器获得条目。一次插件挂载会产生一个运行实例，原版把它称为 Fiber。[`FiberState`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/index.ts#L302-L310) 检查它仍然处于活动状态，再看有没有可以转成表单的模式。[`volatileForm`](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings/src/schema.ts#L37-L46) 负责刚才走过的递归。

在 Go 的 `snapshot` 和 [TypeScript 的 describe](../ts/settings.ts) 里寻找同一条链。课程显式登记插件模式，关闭或禁用的条目会消失，不执行外来插件。尝试把两个子项都改成普通字段，期望看到整页缺席。只把控件画成灰色仍会让无关字段流入页面数据。

[275 谁来总结上一个模型的回答](275-answerroute.md) ← [全书目录](README.md) → [277 页面上的值究竟从哪里来](277-formlayers.md)
