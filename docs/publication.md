# 源码交付清单

从仓库根目录开始。课程交付包含两类内容。当前版本有 Go 主线、100 个小实验、两套实现和测试。14 个教学标签单独提供可从失败开始的练习。ZIP 只带当前目录树。读者用普通 Git 克隆才能直接运行按标签建立工作树的命令。

## 先检查准备交付的版本

检查对象应当是准备交付的干净克隆。先确认 `git status --short` 没有意外改动、仓库非浅克隆，分支与标签和计划交付的版本一致。下面的命令只读本地数据。

```sh
git status --short
git rev-parse --is-shallow-repository
git branch --all
git tag --list 'lesson-*'
npm run check:privacy
npm run check:privacy -- --history
```

- `check:privacy` 读取 **HEAD 已提交的目录树**，检查文件名、凭据形状、个人目录、局域网地址、联系方式、会话和临时导出。未提交的文件不在检查范围内。PNG 只接受基本图像块，仍须亲眼检查图片内容。意外二进制、符号链接、异常条目或超限数据会中止交付。
- `--history` 在完整克隆中检查本地所有引用可达的历史目录树、提交人和作者邮箱、署名、提交消息及教学标签。相同路径和内容只扫一次。**邮箱按提交计数**，同一邮箱用于十次提交就计十次。隐私邮箱只影响新提交。标签也可能带回主分支没有的祖先。远端未取得的分支、缓存和托管平台数据仍须另查。
- 只报告文件序号或分类。用 `git ls-tree -r --name-only HEAD` 的顺序在本机定位当前文件。历史目录树先计 HEAD，随后按 `git log --all --format=%T` 的顺序去重。必要时对照该树运行 `git ls-tree -r --name-only`。不要把含敏感值的检查输出贴进问题或 PR。

再用本机的 Gitleaks 8 交叉检查各分支和标签的补丁，关闭明文输出。

```sh
gitleaks git --log-opts="--all --full-history --diff-merges=first-parent" --ignore-gitleaks-allow --redact=100 --no-banner .
```

### 怎样复核通用密钥告警

从告警所在版本的读取方确认用途。举例来说，[官方模型夹具](../tests/fixtures/official-models.json)的 `base` 会传给 [baseURL](../tests/official-provider-peer.mjs)，[Go 测试](../go/internal/discovery/official_test.go)核对端口与目录。在本版用 Gitleaks 8.28.0 扫描时，`port` 用例的 `base` 被标成 `generic-api-key`。核对地址含非默认端口 9443，路径为 `/anthropic`，无用户信息、查询参数和片段。该行没有密钥。这个命中会使扫描返回非零，再次出现时仍要检查原始上下文和数量。浏览器本地存储也要区分固定键名和用户实际存入的值。

保留检测规则，按每次扫描的实际内容复查。若确认有真实凭据，依[安全说明](../SECURITY.md)先撤销或轮换，再处置相关副本。检查通过也不能保证发现了所有私人信息。重点人工查看截图、个人作答、模型配置、会话、私有地址和各阶段的署名。

## 验证读者会拿到的内容

在 macOS 上用独立目录、无模型凭据的环境和可信源码运行。首次安装会从 npm 和 Go 模块源下载依赖。Go 使用 1.26.12+，双语言实验使用 Node.js 22.19+，建议 22.23.2。

```sh
npm ci
npm run verify
npm run check:snapshots
```

`verify` 负责构建、静态检查、Go 测试、教材链接和两端的本地契约。查看末尾的通过、失败和跳过数。只有实际启用可选依赖时才记录相应的外部证据。默认不连接真实模型。

`check:snapshots` 在临时本地克隆建立 14 个工作树，核对许可与锁文件，然后重做[九组起点与完成版](lessons/README.md#从哪一个失败开始)和[第 09 阶段 SDK 握手](labs/sdk-parity.md#从失败开始)。命令会执行快照中的代码，只对可信的教学标签运行。起点应在对应断言失败，完成版应有实际通过的测试。安装失败、编译失败、进程超时和空测试不算通过。结束后移除本次临时克隆，保留读者的作答。

维护依赖时，从根目录运行 `npm ls fflate --all` 和 `npm audit`，并在 `go` 目录运行 `go mod verify`、`go mod tidy -diff`。审计会联系 npm 服务。已安装 [govulncheck](https://go.dev/security/vuln/) 时，在 `go` 目录执行 `govulncheck -scan=package ./...`，只需导入包清单时可使用下载的官方数据库。更新后仍须复跑真实文档转换、图像、网络和归档实验，不能只依赖版本检查。

另在新目录复做[第一章](../book/01-ask.md)和[第 05 章](../book/05-policy.md)的两次报价，检查修改的确是自己的练习。打开阅读器，验证章节进度、对照源码和日程输入表。改动引用时[准备原版固定提交](original-dsh.md#复跑的方法)，从根目录运行 `npm run compare:book -- ../original-dsh`。它会核对教材与索引中的原版链接。`tree` 对应目录，`blob` 对应文件，行号须落在固定提交的文件内。对照阅读器还会逐字核对摘录及要高亮的符号。

## 导出独立源码包

```sh
npm run export:source
unzip -t dist/dsh-lesson-source.zip
```

导出再次检查已提交的目录树。存在已跟踪的改动或同名目标时停止。包内顶层目录为 `dsh-lesson/`。使用树对象导出，包中不带提交对象、作者邮箱、远端、分支和标签。在新的空目录解包，检查图片和许可，再运行 `npm ci && npm run verify`。ZIP 中可执行课程，隐私检查、重新导出和标签实验需要 Git 克隆。

## 许可和归属

- 原创程序和示例采用 [MIT](../LICENSE)，原创教程文字、图解与截图中的原创部分采用 [CC BY 4.0](../licenses/CC-BY-4.0.txt)。第三方素材按[逐项说明](../THIRD_PARTY.md)保留许可。源码包不包含已安装的外部依赖。单独分发二进制或捆绑第三方库时重新核对所含组件的许可与交付材料。
- 教学标签来自各阶段独立核查的源码快照。保留 `lesson-00` 至 `lesson-09` 和 `lesson-04-start`、`lesson-07-start`、`lesson-08-start`、`lesson-09-start`。每个快照自带来源说明。保留私有历史时，通过干净目录树建立新提交，不复制旧 `.git`，不要从归档库镜像推送或直接推送旧标签。

## 托管平台检查

1. 核对仓库可见性、提交署名、协作者、分支和标签。另查 Issue、PR、讨论、发布附件、Wiki、Pages、部署、工作流日志及产物。先在私有状态完成验收。
2. 仓库从私有变成公开时，主分支不会自动收到新的提交。`.github/workflows/ci.yml` 中的 macOS 检查用 [`public` 事件](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#public)验证已有的主分支提交。之后推送到 `main` 和向 `main` 提交 PR 都会运行检查。任务只有读取源码权限，不持久化检出凭据。私有期间跳过托管任务，本地必须实际验收。
3. 可见性变更和正式发布需要维护者单独决定。获得授权且平台提供入口后，开启 [GitHub 私密漏洞报告](https://docs.github.com/en/code-security/security-advisories/working-with-repository-security-advisories/configuring-private-vulnerability-reporting-for-a-repository)，复查匿名访问、首次 CI 与[安全说明](../SECURITY.md)中的联系路径。上述本地命令均不发布代码。
