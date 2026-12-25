# 会话共享部署

代理 Pod 不落盘。所有副本共用 `SESSION_SEED`、Redis URL、前缀、TTL、容量及下游认证配置；不需要 Service 会话亲和。默认空闲 24 小时、每个 Redis 命名空间最多 32768 条映射，每个 Pod 的本地 LRU 也最多 32768 条。容量统计的是历史检查点，不是对话数量；每次成功回复最多新增两条。

## 新建部署

1. 将 `secret.example.yaml` 复制到仓库外，填写上游 key、下游 key、固定 seed 和 Redis 密码。分别用 `openssl rand -hex 32` 生成 seed、密码；Redis URL 使用同一密码。Secret 示例不在 kustomization 里，不会误部署占位凭据。
2. `kubectl apply -f deploy/k8s/namespace.yaml`，再应用填写好的 Secret。
3. 按集群选择 `redis.yaml` 中 PVC 的 `storageClassName`，按需调整副本数、资源、镜像仓库与 Service 暴露方式。默认代理 2 副本，Redis 1 副本、1 GiB PVC。
4. `kubectl apply -k deploy/k8s`，检查 `kubectl -n commandcode-proxy rollout status statefulset/commandcode-session-redis` 和 `kubectl -n commandcode-proxy rollout status deployment/commandcode-proxy`。
5. `kubectl -n commandcode-proxy port-forward svc/commandcode-proxy 3050:3050`，使用下游 key 调用聊天接口。`/healthz` 是本地探针，`/readyz` 会额外探测上游；Redis 故障不应使代理 Pod 被摘除，因为有本地降级。

现有集群升级时合并 ConfigMap 和 Deployment 的会话配置，保留原 Secret、Service、面板、资源及镜像拉取配置；不要直接用本示例覆盖现有部署。环境变量变动后需要 rollout restart。

面板按需设置 `DASHBOARD_ENABLED=true`。`DASHBOARD_API_KEY` 留空时免登录；需要独立鉴权时通过 Secret 配置该变量。已有 Deployment 显式引用了管理密钥时，需要删除对应 env/Secret 引用或将该变量设为空，并滚动重启，才能改为免登录。免登录时所有能访问面板的人均可查看统计、路由和账号额度；推理 API 仍使用自身的认证配置。

## Harbor 代理镜像

若集群通过 Harbor 拉取 GHCR，将代理镜像改为：

```yaml
image: harbor.example.com/ghcr/rc-chn/command-code-reverse/commandcode-proxy:0.3.8
```

Redis 对应 Docker Hub 代理项目，例如 `harbor.example.com/dockerhub/library/redis:7.4-alpine`。正式部署建议同时固定已验证的镜像 digest。Harbor 项目需要认证时使用集群已有的 imagePullSecrets；这里不保存任何仓库凭据。

## 已有 Redis / 只用本地缓存

使用已有 Redis 时，从 kustomization 的 resources 删除 `redis.yaml`，Secret 的 `SESSION_REDIS_URL` 指向可访问的主节点（支持用户名/密码、数据库编号、`rediss://` TLS）。当前是单端点客户端，不自动发现 Sentinel 或 Redis Cluster。需要允许 PING、EVAL，以及脚本使用的 HASH/ZSET、TIME、DEL、PEXPIRE 操作。前缀不同的部署相互隔离。

只用本地 LRU 时，设 `SESSION_CACHE_BACKEND=memory`，移除 Redis URL、Redis 资源和会话 Secret 引用，或保留只含 seed 的 Secret。也可以不设 backend/URL，程序默认 memory。显式客户端会话 ID 在固定 seed 下仍可跨 Pod 稳定；无 ID 的推断只能命中当前 Pod。`off` 关闭缓存，退回开场内容的确定性推导，同开场可能合并。

## 故障、容量与持久化

配置 Redis 后即使启动时连接失败，代理也可用本地 LRU 服务；默认每 5 秒重连，单次操作最多等待 200 ms。恢复后分批回补本地尚未过期的记录，保留原空闲期限；恢复中的请求会优先补齐自己的待写映射。回补记录共用 LRU，没有额外无限队列。分区期间各 Pod 只能看见自己的历史，无法保证全局一致；冲突会标记为不确定并为后续请求新建会话。

Redis 用 HASH + ZSET 管理本命名空间的映射及空闲到期时间，通过 Lua 原子查询、续期、处理冲突和按最早到期淘汰。`SESSION_CACHE_MAX_ENTRIES` 是应用容量上限；Redis 另外配置 64 MiB maxmemory、128 MiB 容器上限和 `noeviction`，避免 Redis 单独淘汰整张索引。内存不足的写入错误会触发本地降级。扩大映射容量时也要调整 Redis 和代理内存预算。[Redis 内存与淘汰说明](https://redis.io/docs/latest/develop/reference/eviction/)。

内置 Redis 使用 AOF `everysec` 和 PVC 保留缓存；它是单实例，不是高可用 Redis，故障或容量淘汰仍可能丢失映射。代理、Redis 同时失去状态或更换 seed 后，无显式 ID 的对话可能重新分配身份。24 小时是空闲过期上限，不是必定保留一天。成功收到客户端会话头时始终优先采用，不依赖这些映射。缓存只保存带密钥摘要、随机 root、到期时间，不保存请求/响应、思考正文或明文 API key。

Prometheus 按 Pod 抓取配置及查询示例见 [监控部署说明](../prometheus/README.md)。指标独立于 dashboard 开关，不跨 Pod 混用计数；前端资源已由镜像构建阶段嵌入 Go，无需部署 Node。
