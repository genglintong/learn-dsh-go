# 许可与来源

## 本仓库的原创内容

本项目由 Learn DSH Go contributors 维护，独立于 DeepSeek Harness 官方项目。引用、移植和第三方素材的许可见下方各项。

| 你想复用的部分 | 适用许可 | 如何署名 |
| --- | --- | --- |
| 原创 Go、TypeScript、脚本、测试、配置以及教程中的原创示例代码 | [MIT](LICENSE) | 保留版权和许可声明 |
| 原创教程文字、图解与阅读器截图中的原创内容 | [CC BY 4.0](licenses/CC-BY-4.0.txt) | 标明作者、来源、许可链接和所作修改。允许分享、翻译、改编及商业使用 |
| 引用的上游代码、配置、文案和测试数据 | 各自的原许可 | 保留相应声明。代码块和截图中的第三方片段也遵循原许可 |

改编课程时可署名为「改编自 Learn DSH Go contributors《用 Go 从零搭建 Agent》第 05 章（附所用章节的永久链接），按 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 共享。修改了示例和图解。」未改动时如实注明即可。

## DeepSeek Harness

启动器内置的六份 YAML 来自[固定提交的包目录](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/bundle)，按各自清单声明的顺序拼接。稳定的 Schema 词汇、插件配置说明和投影限制来自同版 [配置生成器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/config-schema) 与相应内置插件，保留原版 MIT 许可。课程[提取脚本](tests/launcher-data.mjs)替换两个随环境变化的默认路径，去掉完整应用文档与位置，Go 与 TypeScript 各自生成条目和补丁规则。

[本地对照阅读片段](book/assets/dsh-excerpts.json) 摘自 [DeepSeek Harness 固定提交](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079)。片段按源文件路径和行号组织，展示时标注 Go 实现和原版 TypeScript。文件内不含本课程的运行结果。

[固定版本的工具恢复提示](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/session/src/repair.ts#L37-L40) 用于 Go 与 TypeScript 分支历史里的两条模型可见诊断。[启动回执](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent/src/index.ts#L275-L284)和[子任务完成通知](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src/continuation-messages.ts#L106-L174)的固定英文措辞也沿用上游。原许可如下。

本地项目工具的模型描述、参数说明、系统提示和错误文案对应 [tool-fs](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs)，语言后缀对应 [code-language](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/code-language)。本书引用的本地读写、版本检查和预检片段保留原始行号。

**补丁语法和文本算法的来源**　[fs-patch](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/fs-patch) 说明其部分工作改编自 OpenAI Codex rust-v0.158.0，Copyright 2025 OpenAI，这些部分仍按 Apache License 2.0 许可。第 30 章的原版片段按固定提交保留。课程独立用 Go 和 TypeScript 编写解析器与文本匹配，并增加前缀匹配、资源限制和本地写入保护。有关原始归属、上游修改说明及许可证全文见[随附的 fs-patch 许可](licenses/fs-patch.txt)。

[工作区说明](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/context/agent-instructions/src/render.ts)的英文开场、位置、截断和更新提示属于模型可见协议。课程在 Go、TS 和对照断言中沿用固定文案。

[技能目录和工具说明](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/tool-skill/src/index.ts)与[按需加载的正文外框](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/skill/skill/src/index.ts#L173-L218)对应本书第 51–56 章。两端独立实现本地加载，模型可见的英文提示和错误文案沿用固定版本。

[项目搜索](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/fs/tool-fs-search/src)的英文工具定义、指导语、展示与报错文案沿用固定版本。第 57–62 章实现两份独立的进程适配器，实际搜索使用 [ripgrep](https://github.com/BurntSushi/ripgrep) 和 [VS Code 的平台安装包](https://github.com/microsoft/vscode-ripgrep)。仓库通过 npm 锁定依赖，未收录外部可执行文件。

[本地结果存储及展示策略](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/spill) 的取回提示、长结果通知和图片引用用于第 63–68 章的独立实现和同题检查。

[任务工具](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/todo/tool-todo/src)和[重复提醒](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/guard/repeat-tool-reminder/src/index.ts)的工具说明、回执、错误和模型可见提示用于第 69–74 章，两端运行时和状态回放独立编写。

[子任务委派和控制](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent)中的模型工具说明、身份说明与交付提示用于第 24 章的两种创建方式。

[团队工具](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/tool-agent-team/src) 的参数描述、系统提示和[团队任务板](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/team/agent-team/src) 的公开错误文案按下列 MIT 许可保留。

[独立命令](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-bash/src)和[作业控制](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/jobs/tool-jobs/src)的公开描述、策略段与工具消息按下列 MIT 许可保留。

[Cordis 计时器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/vendor/timer)的对照片段来自同一提交，Copyright (c) 2021-present Shigma，适用单独的 [MIT 许可](licenses/cordis-timer.txt)。

[MCP 客户端](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-client)与[资源工具](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/mcp/mcp-resources)的工具声明、系统提示、错误文字和对照片段沿用原版的 MIT 许可。Go、TS 各自实现协议传输和目录管理。

[DSH 网页工具](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/web)的声明、提示、转换规则和原版对照片段遵循上游的 MIT 许可。TS 排版使用 [Turndown](https://github.com/mixmark-io/turndown) 与 GFM 插件，Go 使用 [x/net/html](https://pkg.go.dev/golang.org/x/net/html) 解析 HTML。依赖的许可文本随各自软件包提供。

[DSH 会话标题](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session)中的提示、封装格式、处理规则和原版对照片段遵循上游的 MIT 许可。

[会话查询](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query)的语义对照和中断提示沿用同一固定提交。Go 查询器通过 Go Modules 使用 [go-sqlite3](https://github.com/ncruces/go-sqlite3/tree/v0.28.0) 及 [julianday](https://github.com/ncruces/julianday/tree/v1.0.0)。依赖的 MIT 许可随对应模块提供，源码包不捆绑模块缓存。

PowerShell 的模型说明、命令包络和固定输出文字对照同一提交的 [tool-pwsh-persistent](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh-persistent)、[tool-pwsh](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/shell/tool-pwsh) 与 [terminal-bash](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/terminal/terminal-bash)。课程不随源码分发 PowerShell 解释器。

命令目录的展示描述、参数提示、定义标识和固定回执对照同一提交的 [commands](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/commands)、目标、计划、权限、压缩、反馈和日志导出定义。对应 [Go](go/internal/commands/builtin.go)、[TS](ts/commands.ts)和[行为夹具](tests/commands-scenario.mjs)。

第 143–151 章的下载格式、固定文案和示例依据 [session-log-export](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/session-query/session-log-export) 和 [attachment-local](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/attachment/attachment-local) 编写。TS 使用 fflate 0.8.4 流式压缩，可选 Office 组件的解包依赖通过 npm overrides 复用相同版本，[许可全文](licenses/fflate.txt)随附。

第 152–163 章按 [tool-registry-ptc](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tool-registry-ptc/src) 和 [ptc-runtime-node](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/ptc-runtime/ptc-runtime-node/src) 编写工具字段、模型提示和错误回执。Go 通过 go.mod 使用 esbuild、tdewolff/parse 和 fastschema/qjs。TS 通过 npm 使用 TypeScript、quickjs-emscripten。运行依赖由各自的包管理器下载，源码快照不收录第三方引擎二进制。

第 164–177 章依据 [tool-workflow](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/workflow/tool-workflow/src) 和 [subagent](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/subagent/src) 中的工具描述、提示、字段及返回格式编写对照。两端各自实现调度和子会话接入。

第 231–248 章的固定模型信息与行为依据同一版本的 [DeepSeek 适配器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src) 和 [账号提供方](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek-account/src)。Go 依赖 [uniseg v0.4.7](https://github.com/rivo/uniseg/tree/v0.4.7)（MIT）与 [x/mod v0.38.0](https://github.com/golang/mod/tree/v0.38.0)（BSD 三条款）。TypeScript 直接依赖 [semver 7.8.6](https://github.com/npm/node-semver/tree/v7.8.6)（ISC）。源码包不包含已安装的依赖或已构建的二进制。

第 249–257 章使用上述固定版本 [DeepSeek 内建目录](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/llm/llm-deepseek/src/models.ts)的模型标识、名称、能力与说明，保持模型表逐项比较所需的值。

[第 258–275 章](book/258-patchorder.md) 对照固定版本的 [配置编辑器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/config-editor)、[文件锁](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/atomic-write)、[默认模型服务](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/agent-default-model) 与 [会话控制器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller)，引用了协议字段、模型选择项名和本地源码片段。

[第 276–289 章](book/276-livefields.md) 对照 [设置服务与表单规则](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/settings/settings) 和 [设置控制器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/settings-controller)。本机阅读器嵌入的固定源码片段沿用下列许可。商店示例为课程数据。

[第 290–305 章](book/290-presetshape.md) 对照 [预设注册表](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/preset/agent-preset-registry)、[会话控制器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/api/session-controller)、[工具作用域](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/core/tools)和[子代理工具](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/subagent/tool-subagent)。阅读器中的固定源码片段沿用下列许可，商店与盘点例子由课程构造。

[第 306–321 章](book/306-pluginmention.md) 对照[插件管理器](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager)的引用、来源解析、版本、镜像和审批模块。阅读器所附固定片段适用下列许可。

[第 322–337 章](book/322-bundlecatalog.md) 对照[启动与兼容性](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/plugin-compatibility.ts)、[管理逻辑](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts)与[官方目录](https://github.com/deepseek-ai/deepseek-harness/tree/841f76d3c51966375ebed9b25512ebce4ac02079/packages/util/official-bundles/src)。Go 和 TS 固定了该版模块名称与保护清单，所附源码片段适用下列许可。

[第 338–349 章](book/338-lookupanswer.md) 对照[管理器](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/index.ts#L629-L1225)与[进程操作](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/operations.ts#L296-L585)，阅读器的固定源码片段适用下列许可。

[第 350–355 章](book/350-checkaccess.md) 对照[工具定义和操作建议](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/plugin-manager/src/tools.ts#L13-L160)与[审批结果](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox/src/escalation.ts#L210-L262)。模型接口说明、错误提示、操作建议和阅读器内的固定摘录沿用下列许可。

[第 356–371 章](book/356-stocklive.md) 对照原版 [HMR](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/index.ts#L268-L304)、[文件协调](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/src/module-files.ts#L39-L123)和[启动重组](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/app-boot/src/index.ts#L363-L428)。其中 `packages/boot/hmr/` 的摘录和相应移植保留 [HMR 独立许可](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/boot/hmr/LICENSE) 中的 Copyright (c) 2021-present Shigma（MIT），[许可全文](licenses/cordis-timer.txt)与上游计时器的许可逐字相同。`packages/boot/app-boot/` 的片段保留下方 DeepSeek 的声明。

[单次任务策略提示](go/internal/headless/policy.go)和 [TS 对应提示](ts/headless-policy.ts)采用上游 [sandbox-policy](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/sandbox/sandbox-policy/src/index.ts) 和 [user-approval](https://github.com/deepseek-ai/deepseek-harness/blob/841f76d3c51966375ebed9b25512ebce4ac02079/packages/interaction/user-approval/src/index.ts) 的提示文案。

MIT License

Copyright (c) 2026 DeepSeek

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## 应用配置、技能资源和日程对照

[应用目录](go/internal/appspec/stock.go)中的工具说明、公开 API 数据、默认配置、`dsh-doc` 与 Office 技能资源来自上述 DeepSeek Harness 固定提交及对应的 `0.2.3-alpha.3` 发行包。日程说明、固定提示和[日程契约测试](go/internal/schedule/contract_test.go)使用的输入预期 `go/internal/schedule/testdata/original.json` 部分来自同一版的时间工具与调度测试，沿用上文的上游许可。提取和核验入口见[源码索引](docs/sources.md)。

Go 使用 [rrule-go](https://github.com/teambition/rrule-go)（MIT）。TypeScript 使用 [rrule](https://github.com/jkbrzt/rrule)（BSD-3-Clause）、[Temporal polyfill](https://github.com/js-temporal/temporal-polyfill)（ISC）和 [Zod](https://github.com/colinhacks/zod)（MIT）。协议测试使用 [ACP SDK](https://www.npmjs.com/package/@agentclientprotocol/sdk)（Apache-2.0）。[LibreOffice Kit](https://www.npmjs.com/package/@deepseek-ai/libreoffice-kit)（MPL-2.0）是可选的外部文档引擎。平台二进制、字体与可选系统工具按各自许可证分发，未将这些二进制写入本仓库。
