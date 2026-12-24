# Command Code v1.100.3 协议核对

检查日期：2026-12-24。基线为 `command-code@1.91.1`；npm 最新稳定版为 **1.100.3**，发布于 2026-12-24 01:52:49 UTC（北京时间 09:52:49）。官方发布包已下载到 `references/command-code-npm/extracted-1.100.3/package/`，通过 SHA-512 integrity 和 SHA-1 校验，未安装或执行 CLI。

结论：**本次有需要跟进的代理兼容变化**。上游 CLI 将主要 `/alpha/*` 接口迁移到 `/v1/*`，新增带 `minVersion` 的客户端升级错误；代理目前会把该错误误判为套餐限制并轮换 key。模型目录和可选账单信息也有变化。聊天消息、明文思考回传和 Jev schema 保持兼容。随后补查官方在线文档，确认 Provider API 已明确要求会话 ID，下游显式会话标识的识别已在后续实现，见 4.1–4.2 节。

本节协议核对来自静态分析，未用账号凭据验证新路由，不能据此判断旧 `/alpha` 路由是否已经停用。后续按用户确认的策略实现了下游会话标识识别和可选 Redis 共享，见 4.2 节；其余兼容建议仍待实施。

## 来源与方法

- [npm 固定版本元数据](https://registry.npmjs.org/command-code/1.100.3)、[官方发布包](https://registry.npmjs.org/command-code/-/command-code-1.100.3.tgz)及 [registry 发布时间/最新标签](https://registry.npmjs.org/command-code)。
- [provenance.json](./provenance.json)：来源、发布时间、校验结果及原始/格式化源码 SHA-256。
- [comparison.json](./comparison.json)：函数行号和哈希、关键常量、Jev schema 比较、完整模型差异和跟进建议。
- 本地 Prettier 3.6.2 格式化后，用 Babel parser 静态提取函数、赋值、导入和内嵌 client catalog，不执行模块或 getter。下文上游行号均指新版 `dist/cli.beautified.mjs`。

上一轮跟踪的 **87 个函数全部仍存在，38 个完整文本相同**。其他函数包含打包变量重命名和实质改动，结合常量与调用位置逐项核对；不把文本不同直接当作协议变化，也不把函数文本相同当作整个程序等价。Jev 的 14 组定义另外做了显式变量映射后的 AST 比较，并核对两版均导入 `zod.z`，结构相同。

发布包、完整函数文本和提取中间结果留在忽略的 `references/`，一次性分析脚本留在 `/tmp`。

## 1. 主要接口迁移到 `/v1`，Provider API 保持原路径

发布包 CHANGELOG 将此迁移列在 1.95.0。新版集中路由表位于 85110 行，`createModelClient`（46593 行）的生成路由通过 `iM = eo.GENERATE`（98977 行）引用它。

| 功能 | 当前代理 | 新版 CLI |
|---|---|---|
| 聊天生成 | `/alpha/generate` | `/v1/generate` |
| 身份/组织查询 | `/alpha/whoami` | `/v1/whoami` |
| 余额 | `/alpha/billing/credits` | `/v1/billing/credits` |
| 订阅 | `/alpha/billing/subscriptions` | `/v1/billing/subscriptions` |
| 用量汇总 | `/alpha/usage/summary` | `/v1/usage/summary` |
| 已有指纹上报 | `/alpha/fingerprint/record` | `/v1/fingerprint/record` |
| 已有生命周期事件 | `/alpha/lifecycle-events` | `/v1/lifecycle-events` |
| Jev | `/provider/v1/systemone` | 不变 |
| 模型目录 | `/provider/v1/models` | 仍为 `/provider/v1/models?view=client` 富目录 |

`fetchUsageData`（7267 行）仍先取 `whoami?limits=1`，取得组织 ID 后并发读取余额和订阅，再用订阅起始时间查询用量。当前代理的查询顺序和组织参数仍适用，路径需要同步。

公告也仍用 `/provider/v1/notices`。**不能把所有路径统一替换成 `/v1`**，也不能把 CLI 的 `/v1/generate` 当成 OpenAI `/v1/chat/completions`。

建议迁移现有调用路径并更新对应请求测试，保留已有 Provider API 路径。新版代码没有提供旧路由回退协商；不应在收到部分推理输出后换路径重放。旧路径是否仍兼容、何时停止服务，需要独立在线验证。

## 2. `upgrade_required` 出现新的客户端升级含义

新版 `parseUpgradeRequiredError`（41548 行）从顶层或嵌套错误中读取 `code/message/minVersion`，仅在错误码为 `upgrade_required` 且 message、minVersion 都存在时识别为客户端过旧。`formatRunError`（41904 行）优先处理它；CLI 的 `startRequiredUpdate`（61498 行）会按其更新流程检查并启动客户端更新。

当前代理存在确定的分类冲突：

- `proxy/internal/commandcode/client.go` 的 `APIError` 和 HTTP 错误解析没有保留 `minVersion`；`IsModelNotInPlan` 把所有 `upgrade_required` 都归为套餐限制。
- `proxy/internal/stream/stream.go` 的结构化流错误及内嵌 JSON 解析同样没有该字段。
- `proxy/internal/keypool/keypool.go` 对套餐限制返回允许轮换。因此收到客户端过旧错误时，会尝试其他 key，而所有 key 使用的仍是同一个客户端版本。
- `proxy/internal/server/errors.go` 会向下游返回 `403 plan_error`，解释成模型不在套餐内，掩盖真正的升级要求。

建议补齐 HTTP 与流内错误中的 `minVersion`，先区分客户端升级，再进入原有套餐分类。客户端升级错误应保留明确错误码及最低版本信息，不轮换、不熔断 key；不能仅凭同名错误码改掉现有 Jev 套餐行为，历史测试中没有 `minVersion` 的 `upgrade_required` 仍代表套餐升级。具体 HTTP 状态不能只凭 CLI parser 推定为 426。

这属于静态代码确认的分类缺口，本轮没有在真实服务上触发最低版本限制。代理自动刷新上报版本也不能替代实际协议兼容更新。

## 3. 聊天、思考回传及流结束

`toWireTools`、`toWireMessages`（46230 行）、`toWireSystem` 与 1.91.1 完整文本相同；`reasoningProviderOptions`（49844 行）、`readReasoningMetadata`（50010 行）和 BYOK `responsesProviderOptions`（49517 行）也相同。

继续遵循既定原则：尊重下游，按原版网关格式转发其明确提交的历史明文 reasoning；没有发现 Gemini thought signature 或 OpenAI encrypted reasoning 新增进入网关消息的通道。BYOK Responses 的 encrypted-content 配置不能套到网关里。

生成请求有两个增量：

- 可选顶层 `subagent`，原版子代理填 `{toolCallId, agentType}`（31435 行）。普通会话不需要构造该字段；若以后提供显式扩展，应由下游提供真实关联信息。
- 读取响应头 `x-cmd-span-receipt`，交给当前 tracing span 的 `setReceipt`。这是诊断信息，不是结束标志，也不改变 NDJSON 结构。可选跟进为有界的服务端诊断字段，无需作为下游正文返回。

默认 `max_tokens` 仍为 64000，pause continuation 上限仍为 5。请求中的 model、system、messages、tools、temperature、reasoning_effort、promptCache 等既有字段保持原格式。

`consumeStream`（46404 行）现在在读完流后，遇到 `abort` 会抛 `AbortError`；旧版允许 abort 绕过“无 finish”校验后返回。当前代理已经把 abort 识别为 `upstream_aborted`，包括尾部 abort，因此此项无需重复修复。新版仍继续读取 finish 后的尾部，没有改为一收到 finish 就立即结束。

`readLines`、`guardStreamFailures`、`readStreamErrorEvent`、缓存用量提取和 stop-reason 转换的已核对函数保持不变；拒答别名和流内终止标记常量也一致。没有发现可直接解决此前偶发流尾中断的新重试协议。

## 4. MOAT、可选请求头与 BYOK 会话标识

`parseUsageMoat`（6772 行）从 billing credits 响应的顶层 `moat` 读取：会员周期 `interval`、`currentPeriodEnd`、`cancelAtPeriodEnd`、累计节省 `savingsTotalUsd`，以及逐模型 `discounts[{modelId, percentOff}]`。折扣只接受 1–99 的整数。`projectUsageView` 在现有余额、用量和窗口信息之外加入这些会员信息。

当前代理仍只展示原有白名单字段，因此不会显示 MOAT 会员与折扣。可按需为面板补充有界白名单字段；不要把折扣推算成实际扣费，不要把会员信息误当成一个新余额字段。

`x-cmd-moat-credits: 1` 是另一件事：它表示用户选择优先按 MOAT credits 结算。原版在 Command lane 且明确开启 `moatCreditsFirst` 时发送，普通配置不默认打开。代理若接入，应显式选择，不能因为账号有会员就自动改变扣费路径。限流错误还可携带 `rateLimit.moatPercentOff`，属于提示元数据。

`cliSurfaceHeaders`（29607 行）新增可选 `x-cli-surface-version`，只有 surface 存在时才发送对应版本；不能给普通请求填统一的虚构 surface/version。

1.100.2 的 `commandcode-session-id` 修复位于 **自定义 Provider/BYOK** 分支：`sessionRoutingHeaders`（49553 行）按 `api.commandcode.ai` 主机映射会话头，并保留调用方已有 header。网关 `buildCommandAuthHeaders` 仍使用 `x-session-id`，不应全局替换。

现有 ZDR header、`CMD_ZDR_NO_PROVIDERS` 分类未见需要改变的协议。指纹与心搏函数的差异为已核对的导入/常量名称变化，collectorVersion 仍为 1；已有上报端点迁移见前表。

## 4.1 补查：Provider API 已明确要求会话 ID

2026-12-24 补查[官方 Provider API 文档](https://commandcode.ai/docs/provider#session-id)：聊天、Responses、Messages 三个 Provider 端点要求同一对话保持同一 ID，新对话使用新 ID。首选 `CommandCode-Session-Id`，也接受 `x-session-id` 等已有客户端头；决策模型及图片生成除外。不能把这条公告直接扩展成对 CLI `/v1/generate` 的服务端校验结论。

[官方错误说明](https://commandcode.ai/docs/troubleshooting/errors/session_id_required)明确，GOAT/Pro/Max 自 2026-12-23 23:59 UTC（北京时间 12-24 07:59）起，缺失有效 ID 会在推理前返回 `400 session_id_required`，不计费。值须为 1–256 个可打印 ASCII 字符，不能是空值、`null` 或 `undefined`。当前 Provider 页面还明确 Go 套餐没有 Provider API 权限，不能仅据 1.100.2 CHANGELOG 中的 Go 字样推断其开放。

以下代理缺口以改动前 v0.3.7 为基线；显式头与错误分类已在后续实现（4.2 节）。本地源码交叉核对：

- 新版 CLI 网关仍发送 `x-session-id`（29626 行）及 UUID 格式的 `threadId`（46345、46641 行）；1.100.2 增加的专用 header 位于自定义 Provider 路径。普通 agent 的 thread 来源为显式 thread 或当前 session（5550 行），不是请求内容摘要。
- 我们的代理也已发送 `x-session-id` 和 `threadId`，因此不能称为“完全没带 ID”。但 `handleChatCompletions`（`proxy/internal/server/chat.go:64`）仅用消息的 `ConversationRoot` 派生身份，没有读取下游显式会话头；`ChatRequest` 也没有会话字段。
- 当前 root 取开头的 system/developer 加首条非 system 消息。同开场的两个独立对话会得到相同 root；摘要替换或首条历史变化会改变 root。`SessionID` 还含上游 key，换 key 会变化；`ThreadID` 不含 key。未设 seed 时重启也会改变派生结果。这些是当前实现的边界，不能用“已发非空 UUID”证明对话语义准确。
- 当前 `session_id_required` 会落入通用上游错误并被下游包装成 502；普通 400 在 keypool 中已不轮换、不熔断。需要补的是清楚保留其 400、错误码和提示，而非增加重试。

建议下游明确提供会话 ID 时优先采用，并按网关要求作稳定格式映射和调用方隔离；没有显式标识时才保留尽力推断，同时说明其局限。不要把所有会话压成固定 ID，也不要每轮重建 ID。该建议用于保持真实会话边界，后续实现见下一节；静态核对没有证明网关服务端的强制校验范围。

## 4.2 已实现：客户端 ID 优先，Redis 共享与本地 LRU 降级

最终策略以用户后续确认的可选有状态方案为准；下游无需修改普通聊天请求。有效客户端会话头始终优先，按官方兼容头集合与代理约定的固定优先级选择，使用现有种子派生机制隔离认证主体并映射为网关格式，不经过缓存推断。

没有有效 ID 时，对非 system/developer 历史作规范摘要，匹配最长的已完成 assistant 检查点及完整输入重试检查点。只在完整上游响应通过结束和错误检查后记录；流式文本增量计算摘要，不额外保留完整输出。首次或未命中时使用新随机 root，同开场不同回复可分开；已知冲突标为不确定，停止向更短前缀回退。最多查询 64 个近期检查点，连续工具结果不会挤掉相邻 assistant 检查点。

文本字符串与等价 text 分块一致，工具参数使用稳定 JSON；图片使用收到的完整 URL 摘要，包括 data URL，不解码或下载。可选 reasoning 不参与匹配，以兼容客户端未回送思考字段；实际聊天内容仍按现有规则转发。摘要使用带私有种子的命名空间，不缓存原文或凭据。

默认内存 LRU；存在 `SESSION_REDIS_URL` 时自动使用 Redis，可显式指定 memory/redis/off。空闲 TTL 默认 86400 秒、容量默认 32768 条映射，均可配置；每次成功回复最多两条映射。Redis 使用 HASH/ZSET 与 Lua 原子查询、续期、冲突标记和容量淘汰。连接失败降级本地，默认每 5 秒重连；分批回补本地未过期记录，保留原期限，队列共用 LRU 容量。连接池限制为 8，单次 Redis 操作默认超时 200 ms。Redis 模式要求固定 `SESSION_SEED`（或沿用 `FINGERPRINT_SEED`），所有 Pod 共用种子、前缀、认证和缓存配置。

`threadId` 继续按对话派生，换上游 key 不变；`x-session-id` 保留账号作用域，换 key 会变化。`session_id_required` 在 HTTP/流内错误分类中保留 400、原错误码及消息，不新增 key 轮换或熔断。

边界：完全相同历史、历史截断/摘要替换、容量淘汰、过期及 Redis 网络分区都可能重新分配身份；这是尽力识别，不是官方保证。managed 模式共享代理 key 的客户端属于同一主体。显式有效会话 ID 才能稳定表达下游真实边界；缓存关闭时使用开场摘要兜底，同开场可能合并。24 小时是空闲过期上限，不保证最低留存时间。

功能测试覆盖流式/非流式续聊、跨实例 Redis 共享、显式 ID 优先/隔离、并发冲突、100 个并行工具结果、容量和空闲过期、自动断线重连、分批恢复、失败响应不注册，以及 session_id_required 不重试/不熔断。配置和部署说明见 [代理文档](../../proxy/README.md#会话识别与共享缓存)与 [K8s 部署方案](../../deploy/k8s/README.md)。

## 5. 模型目录：120 → 142，新增 19 个可见项

以 80819 行的内嵌 client catalog 为准：schemaVersion 仍为 1，refreshAfterSeconds 为 900；新增 22 个 ID，没有删除旧 ID。默认及功能模型 roles 未变，仍以 V4.1 Flash 为主。以下仅表示目录元数据，不保证账号权限、在线可用性或实测上下文能力。

| 新增可见模型 ID | 上下文 |
|---|---:|
| `claude-sonnet-5-6` | 1,000,000 |
| `claude-opus-5-6` | 1,000,000 |
| `gpt-6.3-astra` | 1,050,000 |
| `google/gemini-4-neon` | 1,000,000 |
| `google/gemini-helium` | 1,000,000 |
| `zai-org/GLM-5.4` | 1,000,000 |
| `minimax/minimax-m4` | 1,000,000 |
| `stepfun/Step-5` | 1,000,000 |
| `mistral/mistral-5-flash` | 1,048,576 |
| `mistral/mistral-5-nano` | 1,048,576 |
| `thinkingmachines/inkling-2-small` | 1,000,000 |
| `thinkingmachines/inkling-2-mini` | 1,048,576 |
| `meta/muse-ember-1.1` | 1,048,576 |
| `amazon/ergo-1.0` | 1,048,576 |
| `subquadratic/subq-savant-1.4` | 4,194,304 |
| `subquadratic/subq-savant-1.5` | 4,194,304 |
| `recursive/flint-v1.1:free` | 262,144 |
| `reflection/beam-contributor:free` | 1,048,576 |
| `stealth/crux-alpha:free` | 1,048,576 |

另 3 项在本包内嵌目录中 hidden：`meta/muse-ember-1.1:free`、`stealth/tinsel-alpha:free`、`subquadratic/subq-savant-1.4:free`，不建议加入离线推荐目录。

已有条目中，以下 5 项新变为 hidden；其中前 4 项存在于当前代理的 69 项兜底目录，需要更新其展示：

- `thinkingmachines/inkling-2-small:free`
- `recursive/flint-v1.0:free`
- `meta/muse-spark-1.3-contributor`
- `stepfun/Step-5-Preview`
- `meta/muse-spark-1.2-contributor`（代理兜底原本未列出）

其余 65 个既有兜底条目的名称、上下文和可见性与新版目录相符。若仅按这批差异更新，将成为 84 项。保留动态目录优先，不自动替换下游明确指定的旧 ID；hidden 本身不等于已经实测服务端拒绝该 ID。

其他相关元数据变化：

- V4.1 Flash Ultrafast 的 input/output/cache-read 报价从 2.4/9.6/0.048 改为 1.2/4.8/0.024；这是目录报价，不能用来覆盖实际响应或账单用量。
- MiMo V2.6 Pro、Pro UltraSpeed、Flash 的 reasoningEfforts 从 null 改为 `[off, high]`。代理已经透传下游 `reasoning_effort`，无须自动设置 off。
- 新增 Ergo 1.0 的 reasoningEfforts 为 null。发布说明明确它不接受用户选择思考级别，也不再经 Provider Messages API 服务；这不等于本网关需要改为 Messages 请求。若增加本地能力校验，应对明确不支持的显式参数报清楚错误，不静默改模型或删除参数。

## 6. 不直接移植的 CLI 功能

- Jev 仍走 `/provider/v1/systemone`，请求 `state/questions`、响应 `answers/usage` 及别名不变；每次 1–100 个问题，Choice schema 仍没有选项数上限。代理默认 20、显式解锁 255 的策略不受影响。
- `withContextRecovery`（41148 行）新增“无输出、未取消、接近上下文窗口、只有泛化 400 错误”时的自动压缩重试，使用前次 billed tokens 校准估算。它依赖 CLI 自己管理的历史和压缩器，不能把代理遇到的任意 400 都当成上下文超限或擅自压缩下游历史。
- Design Canvas、同机会话通信、Agent Plugins、终端快捷键、MOAT 登录选择、排队消息及工具循环处理属于客户端功能，不要求代理重建这些流程。
- package.json 对比中 engines 未变，依赖范围的差异是移除 `dotenv`；其余已声明依赖范围未变。这不证明用户实际安装的依赖解析版本完全相同，也不要求删除 Go 代理的环境变量配置能力。

## 建议实施顺序与验证边界

1. 优先同步现有网关调用的 `/v1` 路径，并补齐客户端升级错误分类、字段保留和 key 不轮换行为；HTTP、流内错误和旧 Jev 套餐语义都要覆盖。
2. 已补充下游显式会话 ID、历史缓存识别和 `session_id_required` 错误透传，详见 4.2 节；不据此推断 CLI 路径的服务端校验规则。
3. 更新离线 CLI 版本与模型目录，继续保留动态刷新及显式配置优先。
4. 再按需补 MOAT 面板信息和 receipt 诊断；MOAT 扣费选择需独立显式配置。

本轮完成包校验、静态函数/常量比较、Jev schema AST 检查和模型目录逐项比较。静态分析阶段未运行 Go 测试；后续会话实现通过全量 race 测试和 go vet。未实测新路由、最低客户端版本限制、MOAT 扣费、新模型权限或历史网络异常；这些应在实施后的兼容测试与少量受控真实请求中分别验证。
