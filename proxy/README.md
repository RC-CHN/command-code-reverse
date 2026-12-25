# commandcode-proxy

Go 版 Command Code → OpenAI 兼容代理。把 `POST /alpha/generate`（NDJSON streaming）
包装成标准 OpenAI 接口，可直接对接任何 OpenAI SDK / 生态工具。

协议依据：`analysis/v1.32.2/README.md`（command-code@1.32.2 静态逆向 + 实测）。
最新核对：[command-code@1.100.3](../analysis/v1.100.3/README.md)（会话识别与共享缓存已接入；网关 `/v1` 路径迁移、客户端升级错误分类和模型目录仍待跟进。聊天消息、CoT 与 Jev schema 保持兼容；离线版本和目录基线仍为 1.91.1）。
现已提供原生 Jev 决策端点 `/v1/systemone`；Responses 端点仍待接入。
此前的 [1.51.3 协议分析](../analysis/v1.51.3/README.md) 和 [真实上游验证](../analysis/v1.51.3/LIVE.md) 保留作为历史记录。
核心 HTTP 代理使用标准库；Redis 客户端使用 go-redis，测试使用 miniredis。

## 功能

- `POST /v1/chat/completions` — 流式（SSE）+ 非流式，工具调用、思考链（reasoning_content）、缓存命中透传
- 历史工具调用保留空参数对象（`arguments: "{}"` → `input: {}`），支持无参数工具执行后的多轮续聊
- `POST /v1/systemone` — Jev 原生 JSON 决策接口，支持 noul / choice / score；独立熔断
- `GET /v1/models` — 动态拉取 `/provider/v1/models`（5min 缓存 + 静态兜底）
- `GET /v1/credits` — 透传 billing/credits + subscriptions（5h/weekly 窗口可见）
- `GET /healthz` / `GET /readyz` — liveness / readiness（readiness 带 30s 缓存的上游 whoami 探针）
- `GET /metrics` — Prometheus 文本格式（请求/token/成本、延迟直方图、key/缓存/运行状态；兼容旧指标）
- 多 key 池：fill-first + 熔断（欠费/凭据失效 1h、限流 1m；5xx/网络故障不熔断、不切换 key）
- 指纹上报（可选）：seed 确定性派生 / 状态文件重放 / 现场采集 三模式
- CLI 版本号：npm registry 24h 自动刷新，可 pin
- `CMD_ZDR=1`：上游请求统一携带零数据留存路由要求；不支持时明确报错，不降级重试
- 流内错误标记（premium_credits_exhausted / model_not_in_plan / insufficient credits）→ 明确 402/403
- 组织消费上限 `USAGE_EXCEEDED` → 403 `spend_limit_error`，保留上游消息，不切换账户、不熔断 key
- 字符串和对象形式的流错误均显式返回；兼容 flat/nested 缓存 token 统计
- 内部事件（start-step / provider-metadata）剥离，成本进日志+指标，可选 `x-commandcode-cost` 响应头

## 快速开始

```bash
cp ../.env.example ../.env   # 填入 COMMAND_CODE_API_KEY 和 PROXY_API_KEY
npm --prefix web ci         # 需要 Node.js 24
npm --prefix web run build  # 构建要嵌入 Go 的前端资源
go run ./cmd/commandcode-proxy
```

```bash
curl -N http://localhost:3050/v1/chat/completions \
  -H "Authorization: Bearer $PROXY_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek/deepseek-v4-flash","stream":true,
       "messages":[{"role":"user","content":"hi"}]}'
```

## Jev / System One

`POST /v1/systemone` 使用与聊天相同的鉴权，转发到上游 `/provider/v1/systemone`。
接受 `typesafe/jev`、`jev`、`jev-latest`、`typesafe-ai/jev`，统一发送 `typesafe/jev`。
返回原生 JSON（`model/answers/usage` 及扩展字段）；Jev 请求应使用本端点。
聊天端点收到这些模型名会返回 400 `unsupported_endpoint`。

```bash
curl http://localhost:3050/v1/systemone \
  -H "Authorization: Bearer $PROXY_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"jev","state":{"value":2},"questions":{
    "greater_than_one":{"type":"noul","instructions":"Is value greater than 1?"}
  }}'
```

沿用 CLI 的 1–100 个具名问题限制。`state`、`instructions` 接受字符串、对象、数组或 null；
原始 JSON 数字和扩展字段保留。`noul.criteria` 可省略，提供时只接受 `true/false`；
`choice.criteria` 为选项对象；`score.criteria` 为 2–10 个有序等级。接口不支持 `stream` 参数。

每个 Choice **默认最多 20 项**，这是代理的保守限制，不是 CLI 已确认的限制。
启动时设置 `JEV_UNLOCK_MAX_OPTIONS=true`，重启后允许最多 **255 项**。
开关关闭且请求有 21–255 项时返回：

```json
{"error":{"type":"invalid_request_error","code":"jev_choice_options_locked","param":"questions.pick.criteria","message":"Choice has 21 options; the proxy limit is 20. Set JEV_UNLOCK_MAX_OPTIONS=true and restart the proxy to allow up to 255"}}
```

无论是否解锁，超过 255 项均返回 422 `jev_choice_options_exceeded`。
这两种错误均在本地拦截，不调用上游、不截断选项、不切换 key。下游参数或请求头不能解锁。

managed 模式按配置顺序选择 key，策略与聊天一致，但 **所有熔断、冷却和半开探测状态独立**。
凭证失效、欠费、429 限流会尝试下一个未尝试的 key；每个 key 在单次请求中最多调用一次。
欠费/凭证失效冷却 1h，限流采用有效 `Retry-After`（秒数或 HTTP 日期），缺失时 1m。
套餐错误（`upgrade_required` / `MODEL_NOT_IN_PLAN`）可换 key，但不熔断。
passthrough 只使用调用者的 key，不轮换到配置池。

| 错误 | 下游返回 | 轮换 / 熔断 |
|---|---|---|
| 本地 JSON 损坏 / 请求体超限 | 400 `invalid_json` / 413 `request_body_too_large` | 不请求上游 |
| 题目结构、选项限制错误 | 422，带 `code` 和 `param` | 不请求上游 |
| 上游 400/404/408/413/415/422 等参数错误 | 保留状态、错误码、消息和字段位置 | 不轮换、不熔断 |
| 上游 401 / 明确鉴权失败的 403 | key 用尽后 502 `upstream_auth_error` | 轮换，独立熔断 |
| 上游 402 / `insufficient_credits` | 402 `billing_error` | 轮换，独立熔断 |
| 套餐不支持 | 403 `plan_error` | 轮换，不熔断 |
| 其他 403 权限错误 | 403 `permission_error` | 不轮换、不熔断 |
| ZDR 无可用路由 / `USAGE_EXCEEDED` | 403 `zdr_error` / `spend_limit_error` | 不轮换、不熔断、不降级 |
| 上游 429 | 429 `rate_limit_error`，保留有效 `Retry-After` | 轮换，独立冷却 |
| 当前没有可选 key | 503 `keypool_unavailable`，带最短等待时间 | 不请求上游 |
| 上游 5xx（含 529 过载） | 保留状态和错误码；503/529 保留有效 `Retry-After` | 不轮换、不熔断 |
| 本地超时 / 网络故障 | 504 `upstream_timeout` / 502 `upstream_connection_error` | 不轮换、不熔断 |
| 上游 JSON 非法、缺少答案 / 响应超限 | 502 `upstream_invalid_response` / `upstream_response_too_large` | 不轮换、不熔断 |

默认总超时 90s，覆盖所有 key 尝试及响应读取；客户端断开会取消上游。
响应完整读取、校验后才返回 200；0 概率或 0 分是合法结果。
`CMD_ZDR` 同样生效。日志仅记录模型、状态、耗时、错误码，不记录 state/questions/answers。
用量进入现有指标；没有费用字段时不推算费用。不会缓存决策结果。

## System 缓存扩展

普通 system/developer 内容仍转成 `params.system` 字符串。需要显式缓存边界时，可在文本块设置：

```json
{"model":"meta/muse-spark-1.3","messages":[
  {"role":"system","content":[
    {"type":"text","text":"Stable instructions","cache_control":{"type":"ephemeral"}},
    {"type":"text","text":"Current context"}
  ]},
  {"role":"user","content":"Hello"}
]}
```

带标记时代理保留 system 分段数组（依据 1.51.3 CLI）；没有标记的数组仍展平成字符串。
可选请求字段 `"prompt_cache":"off"` 映射为上游顶层 `promptCache`，不设置则省略。
这是缓存策略提示：实测 DeepSeek 在 `off` 下仍会返回模型侧缓存命中，不能保证零缓存。
这些属于代理扩展，实际缓存支持取决于上游模型；固定旧版上游时应使用普通字符串。
模型目录包含不同套餐的模型，列出不代表当前账户有调用权限。

`tool_choice: "none"` 通过空工具列表表达；上游不接受 `{type:"none"}`。
未提供 system/developer 或内容为空时，代理自动发送 `params.system: " "`，
避免上游注入默认 CLI 提示（此前实测约 7.6k 输入 token）。
非空 system/developer 内容和显式缓存分段照常保留。
请求头 project slug 和请求体工作目录使用相同的派生 Linux 路径。
跨进程保持会话身份需要固定 `SESSION_SEED`（未设时沿用 `FINGERPRINT_SEED`）；
无显式客户端 ID 的历史识别还依赖缓存记录。多 Pod 共享见下方会话配置。
这与 `FINGERPRINT_ENABLED` 是否启用指纹上报相互独立。

## Docker

```bash
docker build -t commandcode-proxy .
docker run --env-file ../.env -p 3050:3050 commandcode-proxy
# 或 docker compose up（compose 读取 ../.env）
```

需要 Redis 共享时，在 `../.env` 中设置固定 `SESSION_SEED` 和随机十六进制
`SESSION_REDIS_PASSWORD`，运行：

```bash
docker compose --env-file ../.env -f docker-compose.yml -f docker-compose.redis.yml up -d --build
```

该示例只在容器网络内开放 Redis，使用具名卷和 AOF 持久化；Redis 尚未就绪也不阻塞代理启动。

## k8s 要点

- 指纹放 Secret：`FINGERPRINT_SEED=<random>` → pod 重调度指纹不变，无需 PVC
- 探针：liveness `/healthz`，readiness `/readyz`
- 优雅退出：SIGTERM 后排空在途流（`SHUTDOWN_DRAIN_SECONDS`）
- 多副本共用固定 `SESSION_SEED` 和 Redis；无需为会话推断设置 Service 亲和
- 完整 ConfigMap、Secret 模板、代理及 Redis 清单见 [部署方案](../deploy/k8s/README.md)

## 配置

全部通过环境变量配置（支持 `.env` 文件，真环境变量优先）。完整注释版见
`../.env.example`。

### 上游凭据

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `COMMAND_CODE_API_KEY` | ✅ | — | 上游 API key（[studio 页面](https://commandcode.ai/studio) 获取）。逗号分隔多个组成 key 池，**fill-first** 策略：打满第一个 key 直到限流/熔断才溢出到下一个，最大化缓存命中 |

### 上游连接

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `COMMAND_CODE_API_BASE` | | `https://api.commandcode.ai` | API base；staging 环境用 `https://staging-api.commandcode.ai` |
| `COMMAND_CODE_VERSION` | | 空 | 上报的 CLI 版本号初始值；空 = 从 npm registry 每 24h 自动刷新 |
| `COMMAND_CODE_VERSION_PIN` | | 空 | 固定版本号，设置后禁用自动刷新（服务端强制最低版本时的兜底） |
| `CMD_ZDR` | | `0` | `1`/`true` 开启零数据留存路由要求，`0`/`false` 关闭；非法值启动失败 |

设置 `CMD_ZDR=1` 后重启代理，聊天及其他上游 API 请求统一携带
`x-cmd-zdr: 1`；managed 和 passthrough 两种鉴权模式均生效，下游不能关闭此要求。
上游返回 `CMD_ZDR_NO_PROVIDERS`（或错误类型 `cmd_zdr_no_providers`）时，
代理返回 403 `zdr_error`，保留错误码和消息，不切换 key、不熔断，也不会去掉 ZDR 头重试。
若 SSE 已开始，则通过流内错误事件返回相同错误信息。
模型目录可能仍包含不支持 ZDR 的条目，实际路由由上游判断。
固定发送的 `x-taste-learning: false` 仅关闭 taste learning，不能代替 ZDR。
本开关传达上游路由要求，不改变本地日志或可选指纹上报配置。
已做少量真实请求对照：[ZDR 路由实测](../analysis/v1.62.1/README.md#5-zdr代理已接入路由策略已实测)；
上游实测返回的 422 策略拒绝也统一映射为上述 403。

### 下游鉴权

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `AUTH_MODE` | | `managed` | `managed`：下游用 `PROXY_API_KEY` 鉴权，CC key 留在服务端（k8s 推荐）；`passthrough`：下游直接传自己的 CC key（兼容旧代理） |
| `PROXY_API_KEY` | managed 必填 | — | 下游客户端的鉴权 key。**永远不会被发往上游** |

### 会话识别与共享缓存

下游无需增加字段。首先读取其已有的有效会话头，按以下固定优先级选择：
`CommandCode-Session-Id`、`X-Claude-Code-Session-Id`、`session-id`、`session_id`、
`x-session-affinity`、`x-deepseek-harness-session-id`、`agent-session-id`、`x-session-id`。
有效值为去除首尾空白后 1–256 个可打印 ASCII 字符，非 `null`/`undefined`，同名头只能有一个值。
有效 ID 按认证身份稳定映射到网关格式，始终优先于缓存，不修改消息正文。

没有有效 ID 时，匹配已成功完成的历史检查点；越长的匹配优先，未命中就新建会话。
同一开场的独立首轮不会自动合并，成功回复不同可在下一轮区分。
system/developer、模型、stream 和可选思考字段不参与匹配；文本、图片 URL、工具 ID、名称和参数参与摘要。
文本字符串和等价 text 分块一致，工具 JSON 参数忽略对象键顺序；图片使用收到的完整 URL（包括 data URL），不下载图片。
只在完整响应通过结束检查后写入检查点，失败或取消的响应不注册。流式输出增量计算摘要，不另存整段响应。

| 环境变量 | 默认 | 说明 |
|---|---|---|
| `SESSION_CACHE_BACKEND` | 自动 | 有 Redis URL 用 `redis`，否则 `memory`；可显式选 `memory`、`redis`、`off` |
| `SESSION_CACHE_TTL_SECONDS` | `86400` | 空闲过期秒数，命中续期；范围 1–2592000 |
| `SESSION_CACHE_MAX_ENTRIES` | `32768` | 映射数上限，范围 1–1000000；每次成功回复最多新增两条，不是会话数量 |
| `SESSION_SEED` | 沿用 `FINGERPRINT_SEED` | 固定私有种子；两者都为空时每次启动随机。Redis 模式必须设置固定种子 |
| `SESSION_REDIS_URL` | 空 | `redis://[user:password@]host:6379/0` 或 TLS `rediss://...`，放 Secret |
| `SESSION_REDIS_PREFIX` | `commandcode:session:v2` | Redis 命名空间，1–128 个 ASCII 字母、数字、冒号、下划线或连字符 |
| `SESSION_REDIS_TIMEOUT_MS` | `200` | 单次 Redis 操作超时，范围 1–5000 ms |
| `SESSION_REDIS_RETRY_SECONDS` | `5` | 后台重连及回补周期，范围 1–3600 秒 |

Redis 可用时以共享记录为准，连接失败自动退回有界本地 LRU；后台自动重连并分批回补未过期记录，
不延长其原有空闲期限。回补不使用额外无限队列，连接池最多 8 个连接。
容量同时约束 Redis 命名空间和每个 Pod 的本地 LRU；满时淘汰较久未用的映射，因此不保证一定保留 24 小时。
多 Pod 必须共用种子、Redis 前缀、TTL、容量和下游认证配置。可使用外部 Redis，当前不自动发现 Sentinel/Cluster。
缓存仅保存带密钥摘要、随机 root 和时间，不保存正文、思考或明文凭据；不属于面板的请求日志或 LLM 内容缓存。

边界：历史截断、摘要替换、改变旧消息或图片 URL 可能导致新会话；完全相同的历史不能可靠区分，
已知冲突会停止匹配并新建会话。分区时各 Pod 只能使用自己的本地历史，不能保证全局一致。
managed 模式共享同一个代理 key 的客户端属于同一认证主体；要可靠区分相同历史需由客户端提供会话 ID。
`off` 关闭缓存，保留显式头优先和开场内容的确定性兜底，同开场可能合并。
`threadId` 仍按对话派生，切换上游 key 不变；`x-session-id` 沿用账号作用域，换 key 时变化。
上游 `session_id_required` 保留为 400 和原错误码；SSE 开始后返回流内错误，不轮换或熔断 key。

### 指纹（可选伪装，协议不强制）

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `FINGERPRINT_ENABLED` | | `false` | 仅已接受的推理激活账号；每个逻辑 CLI 会话异步上报一次指纹和会话事件，无周期心搏 |
| `FINGERPRINT_SESSION_IDLE_SECONDS` | | `1800` | 会话空闲基准秒数，正整数；按 seed/key 确定性偏移 ±20%，默认实际为 24–36 分钟 |
| `FINGERPRINT_SEED` | | 空 | 确定性派生种子（放 k8s Secret）。所有组件由 `HMAC-SHA256(seed, component)` 派生，pod 重调度指纹不变，无需 PVC。**优先级最高** |
| `FINGERPRINT_STATE_FILE` | | `./data/fingerprint.json` | 采集一次→持久化→永久重放模式（挂 PVC）。仅 seed 为空时生效 |

仅聊天或 Jev 推理获得上游 2xx 响应后，才触发对应 key 的首次上报；
覆盖实际承接推理的 managed 轮换账号和 passthrough 调用者。
未使用的账号、被拒绝的推理请求、模型目录、余额及 readiness 探针均不触发上报。
同一实例的所有 key 共用设备指纹，遥测 session 按 key 区分，与推理会话独立。
在途响应（包括长流）一直保持活跃；响应读完、出错或关闭后开始计算空闲。
空闲过期不会发送请求，下次真实推理才创建新的遥测 session；CLI 版本变化也建立新会话。
聊天会话及项目身份仍跟随原对话，不随遥测过期重置。生命周期事件采用 `non-interactive`，
上报请求头及事件正文都沿用激活它的推理请求版本，排队期间版本刷新也不会造成不一致。
遥测不参与推理熔断，同一会话失败不重试，不阻塞推理，不记录 key 或上游错误正文。
后台最多 2 个工作任务、64 个排队账号；队列满时跳过该次上报，后续使用可再次排队。
活动表仅保存 key 的 SHA-256，最多记录 4096 个账号；达到上限先回收已空闲的账号，
仍满则跳过新增账号的遥测。排队任务发送前重新检查活动状态，已过期或被新会话替换的任务丢弃。

**k8s 无状态部署**：配置 `FINGERPRINT_ENABLED=true` 和实例私有的 `FINGERPRINT_SEED` 即可。
seed 模式的完整设备资料（CPU/核心数/内存、架构、系统版本、时区、容器标记等）由固定的 v1 派生规则生成；
不探测宿主机、不读写状态文件，无需 PVC。同 seed 跨节点、跨进程的完整指纹一致；不同 seed 使用不同资料组合。
多副本共用 seed 表示同一设备上的多个 CLI 进程，各副本只为自己实际承接的账号维护会话。
无 seed 时优先真实采集，缺失的硬件项在启动时补齐并固定；配置状态文件时继续支持重放。

升级说明：旧实现只有部分字段来自 seed，且统一使用 `Virtual CPU / 4 核 / 16 GiB / 3 MAC`。
v0.2.0 改为完整的 v1 设备档案，首次升级的部分资料和 thumbmark 可能变化；此后由完整指纹固定向量测试防止意外漂移。
协议固定值（如 `runtime=cli`）保留。以上是客户端行为模拟，不能保证上游无法识别代理。

### 服务器

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `HOST` / `PORT` | | `0.0.0.0` / `3050` | 监听地址 |
| `SHUTDOWN_DRAIN_SECONDS` | | `30` | SIGTERM 后在途流式请求的排空窗口 |

### 防护与超时

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `MAX_BODY_BYTES` | | `67108864` (64 MiB) | 启动时读取的请求体字节上限，包含 base64 图片和 JSON；超限返回 413 |
| `JEV_UNLOCK_MAX_OPTIONS` | | `false` | 每个 Choice 默认 20 项；`true`/`1` 放宽至 255 项；非法布尔值启动失败 |
| `JEV_TIMEOUT_SECONDS` | | `90` | Jev 请求总超时（含轮换和读取）；正整数 |
| `JEV_MAX_RESPONSE_BYTES` | | `8388608` (8 MiB) | Jev 完整 JSON 响应上限；正整数，超限返回 502 |
| `MAX_TOKENS_CLAMP` | | `200000` | max_tokens 钳制上限 |
| `STREAM_IDLE_TIMEOUT_SECONDS` | | `30` | 流式上游 I/O 空闲超时；收到响应字节即续时，包括分片和心跳 |
| `NONSTREAM_IDLE_TIMEOUT_SECONDS` | | `90` | 非流式上游 I/O 空闲超时，同样按响应字节续时 |

LLM 没有固定请求总时长上限。超时窗口覆盖连接建立及等待响应头，之后仅在读取上游响应体时计时；
下游写入和本地事件处理不消耗上游空闲窗口。只收到部分 JSON 或心跳也算有数据，`Read` 返回 `(0, nil)` 不续时。
真正空闲超时返回 504 `upstream_idle_timeout`，其他网络超时为 504 `upstream_timeout`，
连接重置、异常 EOF 等读取故障为 502 `upstream_connection_error`，不再误报限流 429 或提示缩短上下文。
流式响应已开始时无法改变 HTTP 状态，改为发送带对应错误码的 SSE error 和一个 `[DONE]`，不会发送成功结束帧。
这些本地 I/O 故障不触发 key 轮换、熔断或请求重放；下游断开记为 canceled。

多图请求的大小按编码后的整个 JSON 计算，base64 数据通常比原图片大约三分之一。
可在启动环境中设置 `MAX_BODY_BYTES=134217728`，将上限提高到 128 MiB。
旧 `.env` 中显式设置的 `MAX_BODY_BYTES=10485760` 会继续覆盖新默认值，需修改后重启。
此入口限制与上游 NDJSON 单行读取独立；上游 `start-step` 回显不再受原 4 MiB 单行限制。

聊天上游返回 HTTP 413、`request_too_large` 或原版 CLI 已识别的请求大小错误时，
返回 413 `invalid_request_error`，错误码为 `upstream_request_too_large`。
若 SSE 已开始，则发送同样的错误码及一个 `[DONE]`。这类失败不附加重试提示、不轮换 key、
不熔断，也不自动删图、清除思考或改写模型。上游限制不能通过调大本地 `MAX_BODY_BYTES` 解除，
需要由调用方缩减请求；错误提示使用固定文本，不回显上游返回的 HTML 或请求内容。

### 可观测性

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `LOG_FORMAT` | | `json` | `json` / `text` |
| `LOG_LEVEL` | | `info` | `debug` / `info` / `warn` / `error` |
| `METRICS_ENABLED` | | `true` | Prometheus `/metrics` 端点开关 |
| `COST_HEADER_ENABLED` | | `false` | 非流式响应附带 `x-commandcode-cost` 成本头 |
| `DASHBOARD_ENABLED` | | `false` | 启用 `/dashboard/` 实时管理面板，与 Prometheus 开关独立 |
| `DASHBOARD_API_KEY` | | 空 | 留空时面板免登录；设置后启用独立管理密钥鉴权，不使用下游或上游 API key 登录 |
| `DASHBOARD_RECENT_REQUESTS` | | `100` | 内存中的最近完成请求数，范围 1–1000，LLM/Jev 共用环形队列 |

聊天请求的错误日志统一为 `chat request failed`，记录 `requestId`、模型、`stream`、
`stage`（`generate` 建连/响应头阶段或 `stream` 读取响应体阶段）、实际 `keyId`、尝试次数、
`responseStarted`、`errorStatus`、归一化 `errorType`/`code` 和耗时。
`requestId` 由代理生成，经 `X-Request-ID` 响应头返回，并与本次上游 trace ID 一致；
启用面板时额外记录 `recordId`，可关联最近请求记录。关闭面板仍有错误诊断，无需启用历史留存。

读取故障另记 `ioErrorKind`，区分 `unexpected_eof`、`connection_reset`、`connection_aborted`、
`broken_pipe`、`connection_closed`、`network_timeout`、`idle_timeout`、DNS/TLS 故障等。
Go 内置 HTTP/2 的流错误、连接错误和 GOAWAY 分别记录为 `http2_stream_error`、
`http2_connection_error`、`http2_goaway`，附带白名单内的 `http2ErrorCode`（如 `INTERNAL_ERROR`）；
无法识别的错误记为 `other`，不会回退到输出原始错误文本。

每条失败日志还包含以下进度信息，流式和非流式均适用：

| 字段 | 含义 |
|---|---|
| `idleTimeoutMs` / `ioWaitMs` | 配置的空闲阈值 / 最近一次上游操作的等待时长；`generate` 阶段为请求发送至响应头，`stream` 阶段为一次底层读取（含连续空读） |
| `receivedBytes` / `eventCount` | 已读取的响应体字节数 / 已解析的事件数；字节数包含心跳和未完成 JSON，不保存这些内容 |
| `lastEvent` / `sinceLastEventMs` | 最后解析出的事件类型 / 距解析该事件的时间；未知类型统一为 `unknown` |
| `sinceLastByteMs` | 距最近一次读到非空字节的时间；包含本地处理或下游写入时间，不能直接等同于上游空闲等待 |
| `finishSeen` / `finishReason` / `sinceFinishMs` | 是否收到 `finish` / 归一化结束原因 / 距首次收到 `finish` 的时间 |
| `pendingToolCalls` | 已开始传输参数但尚未收到完整 `tool-call` 的数量 |

未收到字节、事件或 `finish` 时，相应时间字段省略。`finishSeen=true` 只表示收到过结束事件，
不代表整轮成功：后续仍可能出现错误、未完成工具调用或连接中断。
例如 `ioErrorKind=idle_timeout` 且 `finishSeen=true` 表示已收到结束事件后仍在等待尾部；
`ioErrorKind=http2_stream_error` 且 `finishSeen=false` 表示结束事件到达前 HTTP/2 流发生错误。
这些计数和时间仅保留在当前请求中，不缓存响应正文，也不新增逐事件日志。

`errorStatus` 是错误分类状态：SSE 已开始时实际 HTTP 状态仍为 200。
`upstreamStatus` 仅在有上游 API 错误时记录，表示解析出的错误状态（流内未提供状态时可能归一化为 502），
不能把它当作流式连接建立时的 HTTP 状态。`key-1` 等编号对应启动配置顺序，透传模式仅记 `passthrough`；
未选到 key 时记 `unselected`。日志不记录原始错误文本、未知上游 code/type、请求正文、回复、CoT 或密钥前缀。
例如 `upstream_rate_limited`、`upstream_server_error`、`upstream_idle_timeout`、`upstream_truncated`、
`upstream_invalid_tool_call` 可区分限流、服务异常、空闲超时、截断和未完成工具调用。
新增诊断码仅用于日志，不改变原有响应体、请求重试或 key 轮换/熔断策略。

### 实时面板

设置 `DASHBOARD_ENABLED=true`，重启后访问
`http://localhost:3050/dashboard/`。界面使用 React + TypeScript + Ant Design + Recharts；资源随 Go 二进制打包，运行时无需 Node、数据库或外部 CDN。
源码构建需要 Node 24：先在 `proxy/web` 运行 `npm ci && npm run build`，再编译 Go，或直接在 `proxy` 运行 `make build`。详见 [前端开发说明](web/README.md)。
默认 `DASHBOARD_API_KEY` 留空，打开即进入面板；任何能访问面板地址的人都可以查看统计、路由与账号额度。
如需鉴权，设置独立的 `DASHBOARD_API_KEY`，页面会自动显示登录表单，数据 API 要求该 key 的 Bearer 认证。
密钥仅保存在当前页面内存中，刷新页面需重新登录。仅含 `authRequired` 的初始化配置不需要鉴权。
已有部署设置了管理 key 时仍会要求登录；清空环境变量并重启代理可改为免登录。聊天及 Jev API 的鉴权独立生效。

- **可视化与交互**：请求速率面积图、结果环图、模型输入/输出条形图、key 请求分布与容量进度；请求可搜索、按结果/key 筛选，点击时间查看尝试顺序与完整用量。模型表可排序，移动端提供导航与横向滚动表格。当前队列 P50/P95 只代表保留样本，不是完整启动历史。
- **运行状态**：显示 Go 堆对象/runtime 映射、goroutine、GC、运行时长；会话缓存模式、TTL、容量、本地驻留数和 Redis 降级/恢复状态均为本地只读观测。
- **本实例统计**：启动以来的请求、成功/失败/取消数、在途请求、Token、上游已报告费用、平均耗时和模型分布。LLM 与 Jev 分开查看；浏览器每 5 秒更新，可暂停，隐藏页面不轮询。
- **Key 与路由**：`key-1`、`key-2` 对应启动配置中的顺序，不暴露凭据或前缀。本地可选表示当前没有熔断或半开探测占用，不保证上游余额充足。预计路由按现有 fill-first 策略只读计算，不预占 key；LLM 与 Jev 的熔断互不影响。
- **实际调用归属**：在 key 池拿到真实候选时记录尝试，返回的用量归入最后实际使用的 key。每个 key 的“尝试”包含失败后轮换的尝试，“完成”统计以该 key 为最后候选的请求。只保存模型、时间、状态、耗时、Token、费用与尝试顺序，不保存请求体、回复或 CoT。
- **上游账号数据**：点击各 key 的“查询额度”读取余额（月度/购买/免费）、订阅账期、5 小时/每周额度和重置时间、组织限额及账期请求/Token/费用。遵循原版 CLI 的 `whoami?limits=1` → 带 `orgId` 的 billing → 带账期 `since` 的 usage summary；账号数据可能包含其他客户端的调用，不能当成本代理消耗，同一账号的多个 key 余额不能相加。
- **查询开销**：每个配置槽位缓存上游查询 60 秒，并合并并发查询；每实例最多同时查询两个账号，不后台遍历 key。查询不激活推理遥测，不改变熔断。部分接口失败会显示缺失项，不把未知余额/费用显示为零。透传模式不保留调用者的 key，也不提供其余额查询。
- **内存边界**：最近请求固定容量循环覆盖；每类接口最多 256 个普通模型汇总，新增维度归入 `[other models]`；模型名限制长度，单条最多保留 32 次尝试详情并报告省略数量。累计总数不随明细淘汰；账号缓存数量仅取决于配置的 key 数。浏览器活动曲线也限制为最近 5 分钟、最多 61 个采样点。

费用仅累计上游明确提供的数值，缺失与明确为零分开统计；Jev 目前没有接收到费用字段，面板不估价。
Token/费用沿用成功完成响应的记账范围，失败、中断或取消可能已产生上游扣费，因此不能据此核对完整账单。
缓存读与思考 Token 属于细分项，不重复叠加至输入/输出总数。平均耗时包含失败请求，不是 P95。

所有统计仅属于当前进程，重启清零，不写数据库或请求日志文件。多个 K8s Pod 互不聚合，
请通过单 Pod 端口转发或会话亲和访问；界面发现实例变化时提示并重置活动曲线。
对外使用时让现有入口提供 HTTPS。`/metrics` 仍沿用原有访问方式，不受面板管理密钥保护。
Prometheus 的模型标签也限制为 256 个普通值，超出后合并为 `[other models]`，累计数继续保留。

### Prometheus

`/metrics` 保留旧指标，新增覆盖所有入口拒绝/流内错误/取消的 `inference_*`、秒单位延迟直方图、key 状态、Redis 降级与 Go 运行指标。关闭 dashboard 时仍独立计数。
配置样例、口径与 P95/错误率 PromQL 见 [Prometheus 部署说明](../deploy/prometheus/README.md)。

## 设计文档

`references/design/README.md`（不进 git）。
