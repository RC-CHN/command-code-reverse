# Prometheus 抓取

`METRICS_ENABLED=true`（默认）启用 `GET /metrics`，不依赖 `DASHBOARD_ENABLED`。
端点沿用原有无鉴权方式，`DASHBOARD_API_KEY` 不保护它；可按部署需要由现有入口限制访问。
仅抓取本地累计和状态，不请求上游余额、不探测 Redis、不占用 key、不保存正文。

- Compose：把 [prometheus.yml](prometheus.yml) 挂到已有 Prometheus；两者加入同一网络，目标填写代理的实际服务名。
- K8s：将 [kubernetes-scrape.yml](kubernetes-scrape.yml) 合并进现有 Prometheus 配置。按 Pod 发现并保留 `instance` / `pod`，不要轮询负载均衡 Service 来混合不同 Pod 的单调计数。调整命名空间和容器名；Prometheus ServiceAccount 需相应的 Pod 发现权限。

## 指标口径

以下名称均带 `commandcode_proxy_` 前缀。

| 指标 | 维度 / 含义 |
| --- | --- |
| `inference_requests_total` | `endpoint=llm\|jev`、`result=ok\|failed\|canceled`；包括本地鉴权和参数拒绝、流内错误及取消 |
| `inference_in_flight` | 按 endpoint 的进行中请求 |
| `inference_attempts_total` | 实际选择上游 key 的次数，包含轮换 |
| `inference_duration_seconds` | 按 endpoint 的完整请求延迟直方图，包含失败/取消；不是首 Token 延迟 |
| `inference_tokens_total` | endpoint、kind=input/output/cached/cache_write/reasoning；后三项是明细，不能五项求和算总消耗 |
| `inference_cost_dollars_total` | endpoint，上游已报告 USD，不估计缺失费用 |
| `inference_usage_reports_total`、`inference_cost_reports_total` | 已报告用量 / 费用的请求数，费用零也算一次报告 |
| `key_requests_total`、`key_attempts_total`、`key_cost_dollars_total`、`key_in_flight` | endpoint、key 配置槽位（或 passthrough），无密钥、前缀或指纹 |
| `key_available`、`key_probing`、`key_next` | 0/1，本地可选、半开探测和下一路由预览；可选不代表上游余额充足 |
| `key_retry_timestamp_seconds` | 冷却截止时间，非冷却时为 0 |
| `session_cache_info` | mode/state：本地、待验证、Redis 正常、降级或关闭 |
| `session_cache_local_entries`、`session_cache_capacity`、`session_cache_ttl_seconds` | 本地驻留映射数、配置容量、空闲 TTL；驻留可能含惰性过期项/Redis 镜像，非 Redis 全局条目数 |
| `session_cache_redis_available` | Redis 模式下，上次观察健康为 1；首次验证前和故障后为 0 |
| `session_cache_redis_errors_total`、`session_cache_redis_last_success_timestamp_seconds` | Redis 操作失败次数（不含调用方取消）与上次成功操作时间；状态来自正常请求/既有恢复任务 |
| `go_heap_bytes`、`go_runtime_bytes`、`go_goroutines`、`go_gc_cycles_total` | Go 堆对象、runtime 映射、goroutine 和 GC；内存值不是进程 RSS / 容器 working set |
| `start_time_seconds`、`uptime_seconds` | 本实例启动时间及运行时长 |

Token 和费用沿用已完成成功响应的记账范围，失败/取消可能仍有上游扣费。
直方图边界为 0.1、0.5、1、2.5、5、10、30、60、120、300、600、1800 秒及 +Inf。
新增指标无模型/请求 ID/会话 ID 标签，时序数量由固定 endpoint、结果及配置 key 数约束。
即使 dashboard 关闭，仍维护有界汇总，最近明细只保留 1 条内部槽位且不对外提供。

旧的 `requests_total`、`tokens_total`、`latency_ms`、`cost_microdollars_total`、`upstream_errors_total` 保留名称和单位。
旧请求计数主要在推理处理函数完成/报错时记录，不含所有入口拒绝；新面板对应 `inference_*`。
旧延迟 summary 为历史口径（LLM 成功、Jev 已调用上游后的结果），不要与新直方图累计混加。
`upstream_errors_total` 现在记录已分类的失败请求，不是每次 key 尝试；取消不算上游失败。
旧模型标签最多 256 个普通值，结果/错误类别各 32 个、Token kind 最多 8 个，额外归入固定溢出标签。

## 查询例子

以下均可加 `job="commandcode-proxy"` 或命名空间过滤，避免混合其他环境。

```promql
# 各接口每秒完成请求数
sum by (endpoint) (rate(commandcode_proxy_inference_requests_total[5m]))

# 失败率；取消不计入失败分子，无请求时返回 NaN 而非伪造零错误率
sum by (endpoint) (rate(commandcode_proxy_inference_requests_total{result="failed"}[5m]))
/
sum by (endpoint) (rate(commandcode_proxy_inference_requests_total[5m]))

# 跨 Pod P95 完整请求耗时（秒）
histogram_quantile(0.95,
  sum by (endpoint, le) (rate(commandcode_proxy_inference_duration_seconds_bucket[5m]))
)

# 输入 + 输出 Token 速率，避免重复计入缓存/思考明细
sum by (endpoint) (rate(commandcode_proxy_inference_tokens_total{kind=~"input|output"}[5m]))

# 每小时上游已报告费用（USD）
sum by (endpoint) (increase(commandcode_proxy_inference_cost_dollars_total[1h]))

# Redis 降级/尚未验证的实例
commandcode_proxy_session_cache_redis_available == 0

# 每实例本地可选 key 数
sum by (instance, endpoint) (commandcode_proxy_key_available)
```

长期记录由 Prometheus 负责。计数在进程重启时归零，用 `rate`/`increase` 处理 counter reset。
命名、秒/字节单位及文本转义参考 [命名约定](https://prometheus.io/docs/practices/naming/) 和 [文本格式](https://prometheus.io/docs/instrumenting/exposition_formats/)，测试使用官方 `expfmt` 解析器。
