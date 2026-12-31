# 没有模型也能查清一次调价

店里明明写着 7 元，机器上却显示 12 元。先别改模型提示词。要判断问题出在哪里，得知道启动器接收了哪些参数，哪些配置行被替换，以及导出配置能证明什么。

这条实验线对应 [390–405 章](../../book/390-argprefix.md)。第一遍只需要 Go 和一个 POSIX 终端。在仓库根目录操作，每个代码块都是独立的。示例使用新建的临时目录。检查配置时也会创建目录、写空的 `cordis.yml` 锚文件，并可能迁移旧模板。别把实验指向已有的 DSH 配置。

## 一笔订单的五个检查点

买 3 件东西，原价 7 元，促销配置改成了 12 元。读者说“我已经改了配置”，开发者说“插件也装好了”，模型说“收据写好了”。要知道实际发生了什么，先把这些话改成能被推翻的判断。

在仓库根目录执行。第一遍建议先读下表的第一列，盖住结果列写下预测。五项实验都用同一间店铺讲解，各自使用独立的临时数据。前一个测试不会替下一个测试准备文件。

```sh
(cd go && go test -count=1 -v ./internal/launcher ./internal/plugin ./cmd/dsh ./internal/mcp -run '^Test(ShopPrice|Deep414HostLookup|Deep417InstallEnd|ShopBundleToDisk|ShopListingBoundary)$')
```

| 先猜一件事 | 看哪个观察点 | 实际会怎样 | 从哪一章改代码 |
| --- | --- | --- | --- |
| 同一组文件换个顺序，最后还是 12 元吗 | [TestShopPrice](../../go/internal/launcher/shop_test.go) 看单价和来源 | 两个固定层先得到 9，先写同值再促销得到 12，反过来又是 9 | [配置来源](../../book/396-layerstack.md) |
| 项目里有库存插件，为什么启动器没选中 | [TestDeep414HostLookup](../../go/internal/plugin/deep414_test.go) 看实际找到的包 | 宿主中的同名普通包先被找到，检查清单后才知道它不提供插件 | [查找顺序](../../book/414-hostlookup.md) |
| 安装完成才发现版本不合，恢复哪份状态 | [TestDeep417InstallEnd](../../go/internal/plugin/deep417_test.go) 同时看清单、锁和安装树 | 原来有锁时按锁重装，没有锁时不制造新锁。这里用可控子进程复现故障 | [安装收尾](../../book/417-installend.md) |
| 模型返回了 36，真的有收据吗 | [TestShopBundleToDisk](../../go/cmd/dsh/bundle_lab_test.go) 看第二次请求和实际文件 | 查价读到 12，回环模型答 36，读取分支没有收据。显式启用写入和空配置恢复默认值都能生成收据 | [从配置到工具](../../book/418-appshape.md) |
| 审批时换了同名工具，这次还应当打印吗 | [TestShopListingBoundary](../../go/internal/mcp/listing_lab_test.go) 看打印机计数 | 审批中换表，旧请求一次也没打印。打印开始后再换表，新请求拿到第 2 号 | [审批后的复查](../../book/429-secondlook.md) |

想自己写报价逻辑，回到[前五章的订单示范](../../book/start.md)和[购物车实战](../../book/cart.md)。想查谁改变了配置，接着读下面的 YAML。想看原版如何执行，按[源码导读](../../book/reading.md#四十六启动前查清配置来源)的第四十六至四十九组逐个找断点。

## 先预测，再读三次 YAML

[店铺](../../examples/launcher-shop.patch.yml)有一组商品和一个管理插件。组内的 `price` 是演示行，名称 `shop-quote` 不需要安装。[全局层](../../examples/launcher-home.patch.yml)定价 9 元，[促销层](../../examples/launcher-sale.patch.yml)定价 12 元。先想一想谁覆盖谁，再复制整段。

```sh
(
  set -eu
  lab=$(mktemp -d)
  export DSH_HOME="$lab/home"
  profile="$DSH_HOME/profiles/shop"
  mkdir -p "$profile"
  printf '%s\n' '{"private":true,"dsh":{"profile":{"bundles":[]}}}' > "$profile/package.json"
  cp examples/launcher-shop.patch.yml "$profile/cordis.patch.yml"
  cp examples/launcher-home.patch.yml "$DSH_HOME/cordis.patch.yml"
  cp examples/launcher-home.patch.yml "$lab/same.yml"
  cp examples/launcher-sale.patch.yml "$lab/sale.yml"
  (cd go && go build -o "$lab/dsh" ./cmd/dsh)
  "$lab/dsh" shop --dump-config
  "$lab/dsh" shop --dump-config --patch "$lab/same.yml" --patch "$lab/sale.yml"
  "$lab/dsh" shop --dump-config --patch "$lab/sale.yml" --patch "$lab/same.yml"
  printf '临时实验在 %s\n' "$lab"
)
```

| 观察点 | 先写下预测 | 验证方式 |
| --- | --- | --- |
| 只用两份固定配置 | 9 元 | 找到 `price.config.unit`。全局层在店铺层后面，原有的 `old` 随整个 config 一起被替换 |
| 再写 9，然后写 12 | 12 元 | 第一段 `# ==` 里列出全局文件和 `sale.yml`。`same.yml` 在这一层没有引起变化 |
| 先写 12，再写 9 | 9 元 | `sale.yml` 和 `same.yml` 都留下了变化记录，即使最终回到了原先的 9 元 |
| 三次都没改 admin | 单独一段 | 管理插件与 shop 起源相同，后续变更历史不同，不能合并标题 |

输入是补丁列表，输出是已经装配的条目列表。不要把输出重命名为 `cordis.patch.yml` 当成新一层。组内价格改变会让顶层 shop 出现来源注释。它只能回答该组在哪一层变了，不能证明组内每个字段都被那一层修改。

## 一份无法解析的补丁能否被安全绕过

```sh
(
  set -eu
  lab=$(mktemp -d)
  export DSH_HOME="$lab/home"
  (cd go && go build -o "$lab/dsh" ./cmd/dsh)
  "$lab/dsh" sdk-minimal --dump-default-config > "$lab/base.yml"
  file="$DSH_HOME/profiles/sdk-minimal/cordis.patch.yml"
  printf '%s\n' '- id: [broken' > "$file"
  cp "$file" "$lab/before"
  if "$lab/dsh" sdk-minimal --dump-config > "$lab/failed.yml" 2> "$lab/error"; then
    echo '没有拒绝损坏的补丁'
    exit 1
  fi
  test ! -s "$lab/failed.yml"
  test -s "$lab/error"
  "$lab/dsh" sdk-minimal --dump-default-config > "$lab/recovered.yml"
  cmp "$lab/base.yml" "$lab/recovered.yml"
  cmp "$file" "$lab/before"
  echo '默认层仍可读，原补丁保持不变'
)
```

第一个 `cmp` 验证两次默认导出相同。第二个 `cmp` 检查出问题的文件仍是原件。第 395 章解释为什么“文件坏了”不能当作“用户没有配置”。这里只做诊断。**不要用 `--from-default-profile` 修复一个文件**，它会替换整个自定义目录，包括插件及其他本地改动。

## 有 JSON 为什么仍然退出 1

```sh
(
  set -eu
  lab=$(mktemp -d)
  export DSH_HOME="$lab/home"
  (cd go && go build -o "$lab/dsh" ./cmd/dsh)
  for name in sdk-minimal headless; do
    code=0
    "$lab/dsh" "$name" --dump-config-schema > "$lab/$name.json" 2> "$lab/$name.err" || code=$?
    printf '%s 退出 %s\n' "$name" "$code"
    grep '"complete":' "$lab/$name.json"
    wc -l < "$lab/$name.err"
  done
)
```

在固定基线上，`sdk-minimal` 的 `x-cordis.complete` 为 true，退出 0。`headless` 的值为 false，退出 1。后一份仍有条目、定义和诊断。警告可能来自原生校验逻辑的表达限制，错误也可能来自尚未识别的树载体。看 [第 402 章](../../book/402-configref.md)区分这些状态，读[第 405 章](../../book/405-schemaexit.md)了解输出通道。示例里 `grep` 适合手工找字段，自动化应解析整份 JSON。

## 从课堂动作回到真实入口

只用 Go 验证这条路径，在 `go` 目录运行 `go test -v ./internal/launcher -run '^TestShop'`。测试使用同一组示例文件，明确要求导出时不能触发启动回调。试着删掉最后一份命令行补丁，报错时应没有半份 YAML。

要比较双端，在仓库根目录执行以下命令。单次任务的测试让本地回环服务实际接收模型请求，检查文件工具的开关和任务正文，不调用付费模型。

```sh
npm ci
npm run build
node --test --test-name-pattern='CLI launcher |CLI headless .* launcher selects' tests/contract.mjs
```

想增加原版进程，先按照[来源索引](../sources.md)设置固定发行包的 `DSH_TEST_PROJECT_BIN` 和 `DSH_TEST_PROJECT_NODE`，再执行相同的测试。测试读取自己的临时配置，进程身份由测试启动器选择。使用 [CLI 用例](../../tests/cli-launcher.mjs)对照来源注释、解析后的 YAML、Schema、诊断与退出码，使用[单次任务用例](../../tests/cli-headless.mjs)核对实际请求。三端都能描述某个插件的配置，仍不足以证明课程能运行这个插件。

输出注释会显示文件路径，Schema 默认值可能包含当前目录。课程屏蔽部分常见敏感字段，但任意业务字段也可能包含私人内容。分享结果前请使用这个实验的合成数据，不要粘贴个人配置。

**下一步**　现在有了一个能导出配置的店铺。接着做[库存插件实验](plugin-command.md)，看看磁盘上有一个包、店铺选中了它、它的补丁实际生效分别要找什么证据。
