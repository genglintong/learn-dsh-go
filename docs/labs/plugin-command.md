# 库存插件装好了，为什么还是看不见

[第 406–417 章](../../book/406-plugintail.md)的贯通实验。先用 Go 和一个 POSIX 终端，在仓库根目录逐段运行。前四步不需要 Node、包仓库或模型。每个代码块独立运行，所有示例文件都写在新建的临时目录内。

先分清三件事。`dependencies` 记录请求安装的依赖，`dsh.profile.bundles` 记录启用顺序，`--dump-default-config` 展示本次通过检查后实际读到的配置层。三者可能各不相同。能读到配置层也不等于第三方代码已经运行。

## 1　在启动前管理店铺

场景来自[命令转交](../../book/406-plugintail.md)和[初始化](../../book/408-manageinit.md)。帮助不选店铺，第一次列规则才需要清单。先预测哪一次会出现 `cordis.yml`。

```sh
(
  set -eu
  lab=$(mktemp -d)
  (cd go && go build -o "$lab/dsh" ./cmd/dsh)
  export DSH_HOME="$lab/home"
  unset DSH_LESSON_INSTALL_ANCHOR
  shop="$DSH_HOME/profiles/shop"
  "$lab/dsh" plugin --help
  test ! -e "$shop"
  "$lab/dsh" plugin --profile shop version-exemptions
  test -f "$shop/cordis.patch.yml"
  test -f "$shop/pnpm-workspace.yaml"
  test ! -e "$shop/compatibility.json"
  test ! -e "$shop/cordis.yml"
  cat "$shop/package.json"
  printf '[\n' > "$shop/cordis.patch.yml"
  cp "$shop/cordis.patch.yml" "$lab/original"
  "$lab/dsh" plugin --profile shop version-exemptions
  cmp "$shop/cordis.patch.yml" "$lab/original"
  test ! -e "$shop/cordis.yml"
)
```

两次列表都是 `{}`。清单里只有 `@deepseek-ai/dsh-base`，尚未添加任何外部依赖。坏补丁也没有被覆盖。应用仍无法读取它，但现在你还有可用的管理入口。

## 2　只批准一对精确版本

这里手工放入一个只有清单和 YAML 的合成插件。用固定数据隔离版本检查，不执行受测包代码。`--accept-risk` 是针对这一份实验数据的明确批准，不应把它放进通用安装脚本。

```sh
(
  set -eu
  lab=$(mktemp -d)
  (cd go && go build -o "$lab/dsh" ./cmd/dsh)
  export DSH_HOME="$lab/home"
  unset DSH_LESSON_INSTALL_ANCHOR
  shop="$DSH_HOME/profiles/shop"
  pkg="$shop/node_modules/stock"
  mkdir -p "$pkg"
  printf '%s\n' '{"name":"shop","private":true,"dependencies":{"stock":"1.0.0"},"dsh":{"profile":{"bundles":["stock"]}}}' > "$shop/package.json"
  printf '%s\n' '{"name":"stock","version":"1.0.0","engines":{"dsh":">=14"},"dsh":{"bundle":{"patch":"rows.yml"}}}' > "$pkg/package.json"
  printf '%s\n' '- insert: [{id: inventory, name: "cordis:stock"}]' > "$pkg/rows.yml"
  version=$("$lab/dsh" --version)
  "$lab/dsh" shop --dump-default-config > "$lab/before.yml"
  if grep -q inventory "$lab/before.yml"; then exit 1; fi
  "$lab/dsh" plugin --profile shop allow-version stock@1.0.0 --dsh-version "$version" --accept-risk
  "$lab/dsh" plugin --profile shop version-exemptions
  "$lab/dsh" shop --dump-default-config > "$lab/allowed.yml"
  grep inventory "$lab/allowed.yml"
  "$lab/dsh" plugin --profile shop revoke-version stock@1.0.0 --dsh-version "$version"
  "$lab/dsh" shop --dump-default-config > "$lab/revoked.yml"
  cmp "$lab/before.yml" "$lab/revoked.yml"
  "$lab/dsh" plugin --profile shop version-exemptions
)
```

应当只在中间看到 inventory。最初和撤销后的默认树相同，最后的规则列表为空。风险提示和跳过不可用插件的警告走标准错误，不会污染保存的 YAML。这里没有改动启用列表，变化只来自[精确版本规则](../../book/409-versionreply.md)。

## 3　上层只有一个同名普通包

复现[第 414 章](../../book/414-hostlookup.md)的同名问题。这次库存包的版本一直兼容。给同一个 Go 进程入口指定不同的查找起点。

```sh
(
  set -eu
  lab=$(mktemp -d)
  (cd go && go build -o "$lab/dsh" ./cmd/dsh)
  export DSH_HOME="$lab/home"
  unset DSH_LESSON_INSTALL_ANCHOR
  shop="$DSH_HOME/profiles/shop"
  pkg="$shop/node_modules/fresh"
  host="$lab/host"
  mkdir -p "$pkg" "$host/node_modules/fresh"
  printf '%s\n' '{"name":"shop","private":true,"dsh":{"profile":{"bundles":["fresh"]}}}' > "$shop/package.json"
  printf '%s\n' '{"name":"fresh","version":"1.0.0","dsh":{"bundle":{"patch":"rows.yml"}}}' > "$pkg/package.json"
  printf '%s\n' '- insert: [{id: inventory, name: "cordis:stock"}]' > "$pkg/rows.yml"
  printf '%s\n' '{"name":"example-host","private":true}' > "$host/package.json"
  cp "$shop/package.json" "$lab/saved"
  "$lab/dsh" shop --dump-default-config > "$lab/local.yml"
  grep inventory "$lab/local.yml"
  export DSH_LESSON_INSTALL_ANCHOR="$host/package.json"
  "$lab/dsh" shop --dump-default-config > "$lab/empty-directory.yml"
  cmp "$lab/local.yml" "$lab/empty-directory.yml"
  printf '%s\n' '{"name":"fresh","version":"2.0.0"}' > "$host/node_modules/fresh/package.json"
  "$lab/dsh" shop --dump-default-config > "$lab/shadow.yml"
  if grep -q inventory "$lab/shadow.yml"; then exit 1; fi
  cmp "$shop/package.json" "$lab/saved"
)
```

只有空目录时继续往下找。新增上层包清单后，查找在 host 停止。它没有插件补丁，店铺的同名插件就不会参与这次导出。最后的 `cmp` 确认店铺清单没有被重写。`DSH_LESSON_INSTALL_ANCHOR` 是课程宿主提供的可选绝对路径。不要从模型请求或未知项目读取这个值。

## 4　版本冲突和平台拒绝留下不同现场

```sh
(
  set -eu
  cd go
  go test -count=1 -v ./internal/plugin -run '^TestDeep41[4-7]'
)
```

| 故障 | 先检查哪个证据 | 可以推导什么 |
| --- | --- | --- |
| 安装前明确冲突 | 是否调用了 add | 已知冲突可在改动依赖之前拒绝 |
| 安装后才发现冲突 | 文件原文、旧锁原本是否存在、修复进程的参数和退出码 | 进程退出 0 只是第一步，核对失败还要恢复旧依赖 |
| 重装失败 | 安装树里是否仍有被拒绝的包 | 仅恢复两份文件不足以证明安装树可用 |
| 平台不支持 | 新依赖仍在，启用列表没写入 | 这次失败没有卸载依赖 |

[进阶测试](../../go/internal/plugin/deep417_test.go)使用 Go 测试程序模拟 pnpm，验证前后顺序与修复参数。[三端契约](../../tests/cli-plugin.mjs)另有故意让重装失败的用例。通过 [415](../../book/415-layerselect.md)、[416](../../book/416-activateall.md) 和 [417](../../book/417-installend.md) 分别检查这三处状态。

## 5　用真实 pnpm 验证离线安装和卸载

这一步另需已安装的 Node、pnpm、tar 及仓库构建产物。在 POSIX 终端使用可运行当前 pnpm 的 Node，pnpm 入口必须是该 Node 能执行的 JavaScript 文件。如果本机采用独立二进制包装器，应先选定对应的脚本入口。测试不访问包仓库，不安装真实第三方插件。

```sh
(
  set -eu
  export DSH_TEST_PNPM_NODE="$(command -v node)"
  export DSH_TEST_PNPM_SCRIPT="$(node -e 'process.stdout.write(require("node:fs").realpathSync(process.argv[1]))' "$(command -v pnpm)")"
  node --test --test-name-pattern='^CLI plugin .* real offline pnpm lifecycle' tests/contract.mjs
)
```

测试现场生成一个没有脚本的 `stock.tgz`，通过 `add ../stock.tgz` 安装，在下一次默认导出里找到 inventory，最后用 `remove stock` 核对层列表回到初始值。两种课程实现都用独立的临时目录。按[源码核对指南](../sources.md#启动器与内置配置声明)设定 `DSH_TEST_PROJECT_BIN` 和 `DSH_TEST_PROJECT_NODE` 后，命令会追加固定发行版的第三份证据。

再去掉真实 pnpm 的两个环境变量，单独跑可控故障。测试中的固定程序不会转调系统包管理器。

```sh
(
  set -eu
  unset DSH_TEST_PNPM_NODE DSH_TEST_PNPM_SCRIPT
  node --test --test-name-pattern='^CLI plugin ' tests/contract.mjs
)
```

**使用边界**　命令行转交等同于用户亲自运行本机 pnpm。只在自己信任的安装目录和配置里使用。课程隔离了继承环境，默认忽略生命周期脚本，不会把任意命令接口开放给模型或 SDK。它不构成操作系统沙箱，不能把陌生的 pnpm 参数、工程配置或插件视作安全输入。

**下一步**　安装成功后，回到[从店铺到收据](tool-activation.md)。跟着一份配置走到第一次模型请求，再验证模型越过声明强行要求写入时，磁盘上会留下什么。
