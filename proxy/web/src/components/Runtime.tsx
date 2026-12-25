import { Badge, Button, Card, Descriptions, Progress, Space, Tag } from "antd";
import { ExportOutlined } from "@ant-design/icons";
import { bytes, date, elapsed, num } from "../format";
import type { Snapshot } from "../types";
const states: Record<string, string> = {
  local: "本地 LRU",
  checking: "等待 Redis 验证",
  connected: "Redis 共享正常",
  fallback: "Redis 不可用 · 本地降级",
  off: "会话缓存关闭",
  unknown: "状态未知",
};
export function Runtime({ data }: { data: Snapshot }) {
  const r = data.runtime,
    c = data.sessionCache;
  return (
    <section id="runtime">
      <div className="section-heading">
        <div>
          <h2>实例与会话缓存</h2>
          <p className="muted">
            只读本地状态，面板刷新和指标抓取不触发上游或 Redis 查询。
          </p>
        </div>
        <Tag>{data.version || "dev"}</Tag>
      </div>
      <div className="runtime-grid">
        <Card title="运行状态" extra={<Tag>{elapsed(r.uptimeSeconds)}</Tag>}>
          <div className="resource-grid">
            <div>
              <b>{bytes(r.heapBytes)}</b>
              <span>Go 堆对象</span>
            </div>
            <div>
              <b>{bytes(r.runtimeBytes)}</b>
              <span>Go runtime 映射</span>
            </div>
            <div>
              <b>{num(r.goroutines)}</b>
              <span>Goroutines</span>
            </div>
            <div>
              <b>{num(r.gcCycles)}</b>
              <span>GC 次数</span>
            </div>
          </div>
          <Descriptions
            column={1}
            size="small"
            items={[
              { key: "start", label: "启动时间", children: date(r.startedAt) },
              {
                key: "id",
                label: "实例",
                children: <span className="mono break">{data.instanceId}</span>,
              },
              { key: "go", label: "运行时", children: r.goVersion },
            ]}
          />
          <p className="fine">
            Go 内存不等于进程 RSS 或容器内存；统计仅属于当前实例，重启清零。
          </p>
        </Card>
        <Card
          title="会话识别缓存"
          extra={
            <Badge
              status={
                c.state === "fallback"
                  ? "warning"
                  : c.state === "checking"
                    ? "processing"
                    : "success"
              }
              text={states[c.state] || c.state}
            />
          }
        >
          <div className="cache-usage">
            <Progress
              type="dashboard"
              size={108}
              percent={
                c.capacity
                  ? Math.min(100, (c.localEntries / c.capacity) * 100)
                  : 0
              }
              format={() =>
                c.capacity
                  ? `${((c.localEntries / c.capacity) * 100).toFixed(1)}%`
                  : "关闭"
              }
            />
            <div>
              <strong>
                {num(c.localEntries)} <small>/ {num(c.capacity)}</small>
              </strong>
              <span>本地驻留条目</span>
              <p className="fine">
                空闲 TTL {c.ttlSeconds ? elapsed(c.ttlSeconds) : "—"}
              </p>
            </div>
          </div>
          {c.mode === "redis" && (
            <Descriptions
              column={1}
              size="small"
              items={[
                {
                  key: "success",
                  label: "最近成功访问 Redis",
                  children: c.redisLastSuccess
                    ? date(new Date(c.redisLastSuccess * 1000).toISOString())
                    : "尚未验证",
                },
                {
                  key: "errors",
                  label: "Redis 操作失败",
                  children: num(c.redisFailures),
                },
              ]}
            />
          )}
          <p className="fine">
            条目是会话摘要映射，可能包含待惰性清理项和 Redis
            镜像；不是会话人数，也不是 Redis 全局条目数。客户端显式会话 ID
            优先。
          </p>
        </Card>
      </div>
      <Card className="metrics-card">
        <Space wrap size="large">
          <div>
            <h3>Prometheus</h3>
            <span className="muted">
              请求与 Token · 延迟直方图 · key 可用性 · 缓存状态 · Go 内存
            </span>
          </div>
          <Button
            href={data.metricsEnabled ? "../metrics" : undefined}
            disabled={!data.metricsEnabled}
            target="_blank"
            rel="noopener noreferrer"
            icon={<ExportOutlined />}
          >
            {data.metricsEnabled ? "查看 /metrics" : "指标端点未启用"}
          </Button>
        </Space>
        <p className="fine">
          P95 等长期指标由 Prometheus 聚合；抓取不保存请求正文。多 Pod
          应分别抓取，保留实例标签。
        </p>
      </Card>
    </section>
  );
}
