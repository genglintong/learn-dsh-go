# 从店铺到收据，单步追踪运行中的工具

库存配置包安装后，查价任务能读到单价吗？假如模型执意要求写入，哪个函数能让这次操作停下来？这个实验从[第 418 章](../../book/418-appshape.md)走到[第 425 章](../../book/425-missingwrite.md)。在仓库根目录执行。前四步只需要 Go。

## 1　确认同一个店铺可以启动

```sh
(cd go && go test -v -count=1 ./cmd/dsh -run '^TestShopBundleToDisk$/^只开放读取$')
```

找到这一行的五个观察值，忽略测试文件行号和运行时间。

```text
文件工具 [read] → 请求 read → 回执 completed → 二次请求 total=36 → 收据存在 false
```

打开[实验代码](../../go/cmd/dsh/bundle_lab_test.go)。按下面的顺序读一次，可以直接在函数入口下断点。

| 先停在这里 | 观察什么 | 如果跳过会误判什么 |
| --- | --- | --- |
| `setupShopProfile` | 生成临时目录、真实清单、包文件和 `price.txt`，商品单价 12，数量 3 | 仅在内存构造一个工具，无法验证查找顺序和磁盘路径 |
| `TestShopBundleProcess` | 子进程只拿到 `shop`。启动器从清单认出单次任务宿主 | 用模板名称启动不能证明用户自己的店铺也能运行 |
| `shopProbe.ServeHTTP` 第一次调用 | 请求的 `tools` 中有哪些文件工具。回环服务发出一次目标为 `price.txt` 的读取 | 有声明依然可能被权限检查拒绝 |
| `shopEvents` | 提取 CLI 输出中 `tool_result` 和 `final` 的状态 | 整个回合结束，内部工具仍可能失败 |
| `shopProbe.ServeHTTP` 第二次调用 | 找到相同调用 ID 的 `tool_result`，确认内容里有 `unit=12 count=3` | 事件界面显示结果，下一次模型请求仍可能漏掉它 |
| `TestShopBundleToDisk` 末尾 | 在子进程的工作目录直接检查 `receipt.txt` | 只有回执无法证明是否产生文件 |

这里的 `total=36` 是回环模型核对输入后发出的固定回复。它验证读取和回传的链路。若要验证计算逻辑本身，另看[购物车验收](../../book/cart.md)。实验关闭了远端日志、包清单、遥测和标题请求，不会读取个人模型配置。

## 2　同一条写入为什么会有两种结果

```sh
(cd go && go test -v -count=1 ./cmd/dsh -run '^TestShopBundleToDisk$')
```

四组测试分别使用全新的临时项目。先遮住最右边两列预测，再看真实日志。表格只列文件插件的工具，其他插件还有独立的能力。

| 包层 | 用户层 | 文件工具 | 工具回执 | 真实收据 |
| --- | --- | --- | --- | --- |
| 只开启文字读取 | 空列表 | `read` | 读到价格 | 无 |
| `disabled: true` | 只设置 `config.write: true` | 无 | `UNKNOWN_TOOL` | 无 |
| `disabled: true`，预设只写 | 只设置 `disabled: false` | `write` | 成功 | 内容为 36 |
| 关闭写入和编辑 | `config: {}` | 五项都启用 | 成功 | 内容为 36 |

对比第二行和第三行时，把“有没有写工具的配置”和“整行是否挂载”分别记下来。最后一行替换了整个配置对象，未写的字段回到插件默认值。想看一次严格控制单个变量的实验，可以回到[第 423 章](../../book/423-flagrow.md)，让同一份配置在显式写入 `disabled: false` 前后各停一次。

## 3　沿一份补丁追到原版

把 `[base, headless, lesson-price]` 画成从左到右的三格。再接上店铺覆盖、主目录覆盖和命令行覆盖。

1. [启动器](../../go/internal/launcher/runtime.go)先识别内置顺序，再读回完整包列表。对照[原版选取初始层](../../book/418-appshape.md)里的 `startedBundles`。
2. [包层读取](../../go/internal/launcher/layers.go)等一个包的文件全部成功后才交付它。对照[原版文件循环](../../book/419-wholelayer.md)，故意破坏第二份补丁。
3. [配置组合](../../go/internal/profile/compose.go)把操作放在正确的位置。按[第 421 章](../../book/421-slotdelta.md)计算两份树，检查名字不匹配时的警告数。
4. [配置加载](../../go/cmd/dsh/sdk_model_catalog.go)先读宿主内置数据和已经接纳的修改，再读用户层。[文件工具](../../go/cmd/dsh/sdk_files.go)合并两个独立字段。[第 424 章](../../book/424-mountedfiles.md)有原版默认值和实际注册入口。
5. [工具准备](../../go/harness/tools.go)用请求名查找注册表。回到[第 425 章](../../book/425-missingwrite.md)，分清本次验证的禁用后调用与原版额外提供的动态身份复查。

下面一条命令逐项运行这些进阶断言。上游逐行链接在[源码导读](../../book/reading.md#四十八把配置送进运行中的工具)。

```sh
(cd go && go test -v -count=1 ./internal/launcher ./cmd/dsh ./harness -run '^TestDeep(41[89]|42[0-5])')
```

## 4　检查第一次修复会不会漏掉一个出口

只把 `write` 从模型看到的列表里去掉还不够。想办法证明点名调用也不能写入。先运行第 425 章的注册表断言，再运行上面的子进程测试。

```sh
(cd go && go test -count=1 ./harness -run '^TestDeep425')
(cd go && go test -v -count=1 ./cmd/dsh -run '^TestShopBundleToDisk$/^配置没有启用插件$')
```

第一条检查调用次数。第二条检查工具错误、模型实际收到的错误和磁盘。对于可选的 SDK 包清单，还要验证同一个已禁用插件确实从清单消失。下一步用真实请求把三处连起来。

## 5　固定版本的三端验证

完成[原版 CLI 和离线 pnpm 配置](../sources.md#插件管理与包查找)后执行。未指定外部变量时，命令只跑课程双端的常规测试。指定前后要读测试名称，查找 `Original` 以及 `real offline pnpm changes tools until removal`。

```sh
npm run build
node --test --test-name-pattern='bundle boot|^SDK delivery ' tests/contract.mjs
```

- [启动对照](../../tests/cli-bundle-boot.mjs)用真实离线 pnpm 安装只含配置的 `stock.tgz`，第一次运行只看到 `read`。卸载后从头再运行，文件工具回到五项。另一个用例用 SDK 读取价格，核对第二次模型请求和压缩日志文件名。
- [可选清单](../../tests/sdk-delivery.mjs)只给本机回环服务发送合成数据。核对 `tool-fs` 退出清单时，文件工具也已经从请求移除。
- [工具调用](../../tests/cli-bundle-boot.mjs)让模型请求已经禁用的 `write`。检查错误类型和文件是否存在。禁用这个插件不会自动禁用 Shell 等独立入口，不能把这一条断言外推成整机的写入隔离。

课程只接收已实现模块的受控数据修改。给包声明添加 JavaScript 插件插入、任意表达式或改写会话目录的配置，课程启动会拒绝不支持的变更。检查导出和真正启动由不同路径负责，精确范围见[运行时契约](../protocol.md#从包层启动已实现的应用)。

**下一步**　等工具已经出现在请求里，再让另一个会话把它替换掉。做[打印实验](live-tools.md)，检查旧请求在审批前后和真正执行后的不同结局。
