# command-code-reverse

对 [Command Code](https://commandcode.ai) CLI 协议（初始分析 `1.32.2`，最新静态核对 `1.100.3`）的
逆向工程分析，外加一个生产级 Go 代理，把它的上游 API 包装成 OpenAI 兼容接口。

[English README](./README.md)

## 仓库内容

| 路径 | 说明 |
|---|---|
| `analysis/v1.32.2/` | 协议分析（端点、鉴权、wire 格式、流事件、套餐校验、指纹算法、缓存行为——均已实测验证） |
| [`analysis/v1.51.3/`](./analysis/v1.51.3/README.md) | 相对 1.40.1 的新版协议差异、发布包校验记录、模型目录对比与本地兼容测试 |
| [`analysis/v1.54.2/`](./analysis/v1.54.2/README.md) | 上游核对：核心协议未变，已更新离线版本兜底和两个新增模型 |
| [`analysis/v1.62.1/`](./analysis/v1.62.1/README.md) | 上游核对：Jev 决策接口（已实测）、BYOK Responses 支持、8 个新增聊天模型，聊天主协议未变 |
| [`analysis/v1.79.1/`](./analysis/v1.79.1/README.md) | 静态核对：缓存写入用量事件、ACP/RPC 可选请求头和模型目录变化；聊天及思考回传主协议未变 |
| [`analysis/v1.87.3/`](./analysis/v1.87.3/README.md) | 静态核对：拒答别名、Jev 100 问题上限、新模型及富客户端目录 |
| [`analysis/v1.88.1/`](./analysis/v1.88.1/README.md) | 静态核对：CLI 多图/上下文恢复、后台免费模型路由；代理已同步模型目录并修正上游请求过大的 413 映射 |
| [`analysis/v1.91.1/`](./analysis/v1.91.1/README.md) | 静态核对：聊天/CoT/Jev 保持兼容，移除内部 DeepSeek 请求头，新增模型和 CLI 公告；代理已同步离线版本及可见模型目录 |
| [`analysis/v1.100.3/`](./analysis/v1.100.3/README.md) | 静态核对：网关迁移至 `/v1`、客户端升级错误分类缺口、MOAT 信息及 22 个新增模型；会话识别和共享缓存已实现，其余路径/目录变更待跟进 |
| `proxy/` | **commandcode-proxy**——把 `POST /alpha/generate`（NDJSON 流）桥接成 `/v1/chat/completions`（OpenAI SSE）的 Go 服务 |
| `.github/workflows/` | CI（vet + race 测试 + lint + 镜像构建）与 tag 触发的发版流水线 |

## 为什么做这个

Command Code 的多模型订阅绑死在自家 CLI 上。它的 `/alpha/generate` 说
NDJSON 方言、要带一整套伪装请求头、计费/套餐失败以流内标记的形式返回——
跟 OpenAI 生态完全不兼容。这个代理让任何 OpenAI SDK 直接可用，同时把错误
语义摆正（`402 insufficient credits`、`403 model not in plan`），并提供
多 key 池与可观测性。

## 快速开始

```bash
cp .env.example .env   # 填 COMMAND_CODE_API_KEY 和 PROXY_API_KEY
cd proxy
npm --prefix web ci         # Node.js 24
npm --prefix web run build  # embed the dashboard assets
go run ./cmd/commandcode-proxy
```

```bash
curl -N http://localhost:3050/v1/chat/completions \
  -H "Authorization: Bearer $PROXY_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek/deepseek-v4-flash","stream":true,
       "messages":[{"role":"user","content":"hi"}]}'
```

Docker / k8s 部署与完整配置说明见 [`proxy/README.md`](./proxy/README.md)。

Jev 原生决策接口为 `POST /v1/systemone`，与聊天使用独立的 key 熔断状态。
每个 Choice 默认最多 20 个选项，`JEV_UNLOCK_MAX_OPTIONS=true` 可解锁至 255 个。
请求格式和错误处理见 [Jev 接口说明](./proxy/README.md#jev--system-one)。

## 设计要点

- **会话识别**——客户端会话头优先；可选 Redis 共享，有界本地 LRU 降级与自动恢复。
- **Go 实现**——HTTP 处理使用标准库，Redis 使用 go-redis，测试使用 miniredis。
- **fill-first 多 key 池** + 每 key 熔断器，最大化前缀缓存亲和
  （实测相同前缀缓存命中率 >98%）。
- **可重放设备指纹**——seed 的 HMAC 确定性派生，k8s pod 重调度后指纹
  不变，无需 PVC。
- **终止标记映射**——流内的计费/套餐失败变成明确的 402/403 响应，
  而不是莫名其妙的空 429。
- **信息卫生**——上游内部事件（`start-step`、`provider-metadata`）一律
  剥离；成本走日志 / Prometheus 指标 / 可选响应头暴露。
- **运维友好**——`/healthz`、带缓存探针的 `/readyz`、`/metrics`、
  `/version`，SIGTERM 优雅排空在途流。

## 发版

```bash
# 更新 CHANGELOG.md，然后：
git commit -m "chore(release): vX.Y.Z"
git tag vX.Y.Z && git push && git push origin vX.Y.Z
```

发版流水线会把跨平台二进制发布到 GitHub Releases，多架构镜像推到 GHCR。

## 许可证

见 [LICENSE](./LICENSE)。本项目是互操作性研究；计费校验在服务端执行，
代理不做任何绕过。
