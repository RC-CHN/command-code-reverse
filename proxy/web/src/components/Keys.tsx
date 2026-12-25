import { useEffect, useRef, useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Card,
  Descriptions,
  Progress,
  Space,
  Tag,
} from "antd";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { APIError, Client, errorMessage } from "../api";
import { date, money, num } from "../format";
import type { AccountUsage, Snapshot, WindowUsage } from "../types";
const reasons: Record<string, string> = {
  insufficient_credits: "余额不足",
  rate_limited: "上游限流",
  auth_rejected: "凭据被拒绝",
};
function WindowMeter({ label, usage }: { label: string; usage: WindowUsage }) {
  return (
    <div className="window-meter">
      <div>
        <b>{label}</b>
        <span>
          {money(usage.used)} / {money(usage.cap)}
        </span>
      </div>
      {usage.cap != null && usage.cap > 0 && usage.used != null && (
        <Progress
          percent={Math.min(100, Math.max(0, (usage.used / usage.cap) * 100))}
          showInfo={false}
          status={usage.exceeded ? "exception" : "normal"}
        />
      )}
      <div className="fine">重置时间：{date(usage.resetAt)}</div>
    </div>
  );
}
function Usage({ value }: { value: AccountUsage }) {
  const c = value.credits,
    s = value.subscription,
    a = value.summary;
  const balance =
    c &&
    [c.monthlyCredits, c.purchasedCredits, c.freeCredits].every(
      (v) => v != null,
    )
      ? c.monthlyCredits! + c.purchasedCredits! + c.freeCredits!
      : null;
  return (
    <div className="usage-detail">
      <div className="balance">
        <span>上游账号余额 · USD</span>
        <strong>{money(balance)}</strong>
      </div>
      <Descriptions
        column={1}
        size="small"
        items={[
          ...(c
            ? [
                {
                  key: "credits",
                  label: "月度 / 购买 / 免费",
                  children: [
                    c.monthlyCredits,
                    c.purchasedCredits,
                    c.freeCredits,
                  ]
                    .map(money)
                    .join(" / "),
                },
              ]
            : []),
          ...(s
            ? [
                {
                  key: "plan",
                  label: "套餐 / 状态",
                  children: `${s.planId || "未提供"} / ${s.status || "未提供"}`,
                },
                {
                  key: "renew",
                  label: s.cancelAtPeriodEnd ? "本期结束" : "本期续订",
                  children: date(s.currentPeriodEnd),
                },
              ]
            : []),
          ...(a
            ? [
                {
                  key: "cost",
                  label:
                    a.periodBasis === "billing-period"
                      ? "账期请求 / 费用"
                      : "上游汇总请求 / 费用",
                  children: `${num(a.totalCount)} / ${money(a.totalCost)}`,
                },
                {
                  key: "tokens",
                  label: "上游输入 / 输出",
                  children: `${num(a.totalTokensIn)} / ${num(a.totalTokensOut)}`,
                },
                {
                  key: "result",
                  label: "上游成功 / 失败",
                  children: `${num(a.completedCount)} / ${num(a.failedCount)}`,
                },
              ]
            : []),
        ]}
      />
      {value.windowLimits?.limited && (
        <>
          {value.windowLimits.fiveHour && (
            <WindowMeter
              label="5 小时额度"
              usage={value.windowLimits.fiveHour}
            />
          )}{" "}
          {value.windowLimits.weekly && (
            <WindowMeter label="每周额度" usage={value.windowLimits.weekly} />
          )}
        </>
      )}
      {value.orgLimits?.map((l, i) => (
        <WindowMeter
          key={i}
          label={l.modelLabel || l.model || "组织额度"}
          usage={{
            used: l.spent,
            cap: l.limit,
            resetAt: l.resetAt,
            exceeded: l.exceeded,
          }}
        />
      ))}
      {!!value.errors?.length && (
        <Alert
          type="warning"
          title="部分数据不可用"
          description={value.errors
            .map((e) => e.section + (e.status ? ` (${e.status})` : ""))
            .join("、")}
          showIcon
        />
      )}
      <p className="fine">上游账号口径 · 更新于 {date(value.fetchedAt)}</p>
    </div>
  );
}
export function Keys({
  data,
  client,
  onUnauthorized,
}: {
  data: Snapshot;
  client: Client;
  onUnauthorized: () => void;
}) {
  const [usage, setUsage] = useState<
    Record<string, { data?: AccountUsage; error?: string; busy?: boolean }>
  >({});
  const [error, setError] = useState("");
  const active = useRef(true),
    controllers = useRef(new Map<string, AbortController>());
  useEffect(() => {
    active.current = true;
    const pending = controllers.current;
    return () => {
      active.current = false;
      for (const c of pending.values()) c.abort();
      pending.clear();
    };
  }, []);
  async function load(id: string) {
    if (controllers.current.has(id)) return;
    if (controllers.current.size >= 2) {
      setError("正在查询两个账号，请稍后再试。");
      return;
    }
    const c = new AbortController();
    controllers.current.set(id, c);
    setError("");
    setUsage((prev) => ({
      ...prev,
      [id]: { ...prev[id], busy: true, error: undefined },
    }));
    try {
      const result = await client.get<AccountUsage>(
        `keys/${encodeURIComponent(id)}/usage`,
        c.signal,
      );
      if (active.current)
        setUsage((prev) => ({ ...prev, [id]: { data: result } }));
    } catch (e) {
      if (!active.current) return;
      if (e instanceof APIError && e.status === 401) onUnauthorized();
      else setUsage((prev) => ({ ...prev, [id]: { error: errorMessage(e) } }));
    } finally {
      controllers.current.delete(id);
    }
  }
  const available = data.routing.keys.filter((k) => k.available).length;
  const keyChart = data.keys
    .filter((k) => k.requests > 0)
    .sort((a, b) => b.requests - a.requests)
    .slice(0, 8);
  return (
    <section id="keys">
      <div className="section-heading">
        <div>
          <h2>Key 与路由</h2>
          <p className="muted">
            {data.endpoint === "llm" ? "LLM" : "Jev"} 独立熔断 ·
            按配置顺序选择首个可选 key
          </p>
        </div>
        <Tag color="green">
          {available} / {data.routing.keys.length} 本地可选
        </Tag>
      </div>
      <Card className="route-card">
        <Space wrap size="large">
          <Badge
            status={
              data.routing.next || data.authMode === "passthrough"
                ? "success"
                : "warning"
            }
          />
          <span>下一次预计路由</span>
          <strong className="mono">
            {data.authMode === "passthrough"
              ? "下游指定"
              : data.routing.next || "暂无可选 key"}
          </strong>
          <span className="muted">
            预览不占用 key，并发或上游拒绝时以实际记录为准。
          </span>
        </Space>
      </Card>
      {error && (
        <Alert
          type="info"
          title={error}
          closable
          onClose={() => setError("")}
        />
      )}
      {data.authMode === "passthrough" ? (
        <Alert
          type="info"
          showIcon
          title="透传模式"
          description="使用下游传入的 key，不保留凭据、不查询余额；请求归入 passthrough。"
        />
      ) : (
        <div className="keys-grid">
          {data.routing.keys.map((k) => {
            const a = data.keys.find((a) => a.id === k.id),
              u = usage[k.id];
            return (
              <Card
                key={k.id}
                className={k.id === data.routing.next ? "next-key" : ""}
                title={
                  <Space>
                    <span className="mono">{k.id}</span>
                    {k.id === data.routing.next && (
                      <Tag color="green">下一路由</Tag>
                    )}
                  </Space>
                }
                extra={
                  <Tag
                    color={
                      k.probing
                        ? "processing"
                        : k.available
                          ? "success"
                          : "warning"
                    }
                  >
                    {k.probing
                      ? "恢复探测中"
                      : k.available
                        ? "本地可选"
                        : "冷却中"}
                  </Tag>
                }
              >
                <div className="key-state">
                  {k.reason ? reasons[k.reason] || k.reason : "未触发本地熔断"}
                  {k.retryAt && <> · 冷却至 {date(k.retryAt)}</>}
                  <span>{num(a?.inFlight || 0)} 个请求进行中</span>
                </div>
                <div className="key-stats">
                  <div>
                    <b>
                      {num(a?.requests || 0)} / {num(a?.attempts || 0)}
                    </b>
                    <span>完成 / 尝试</span>
                  </div>
                  <div>
                    <b>
                      {num(a?.failed || 0)} / {num(a?.canceled || 0)}
                    </b>
                    <span>失败 / 取消</span>
                  </div>
                  <div>
                    <b>
                      {num((a?.tokens.input || 0) + (a?.tokens.output || 0))}
                    </b>
                    <span>本轮 Token</span>
                  </div>
                  <div>
                    <b>{money(a?.costReports ? a.costUSD : null)}</b>
                    <span>已报告费用</span>
                  </div>
                </div>
                <Button block loading={u?.busy} onClick={() => void load(k.id)}>
                  {u?.data ? "刷新上游额度" : "查询上游额度"}
                </Button>
                {u?.error && <Alert type="error" showIcon title={u.error} />}{" "}
                {u?.data && <Usage value={u.data} />}
              </Card>
            );
          })}
        </div>
      )}
      {keyChart.length > 0 && (
        <Card title="各 key 完成请求" extra={<Tag>前 8 个 · 启动累计</Tag>}>
          <div
            className="key-chart"
            role="img"
            aria-label="各 key 完成请求数量条形图"
          >
            <ResponsiveContainer>
              <BarChart data={keyChart}>
                <CartesianGrid strokeDasharray="3 5" vertical={false} />
                <XAxis dataKey="id" tickLine={false} axisLine={false} />
                <YAxis
                  allowDecimals={false}
                  width={40}
                  axisLine={false}
                  tickLine={false}
                />
                <Tooltip formatter={(v) => num(Number(v))} />
                <Bar
                  name="完成请求"
                  dataKey="requests"
                  fill="#13856e"
                  radius={[5, 5, 0, 0]}
                  maxBarSize={48}
                  isAnimationActive={false}
                />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </Card>
      )}
      <p className="fine">
        可选状态不是余额证明。额度按需查询，服务端缓存 60 秒，最多并行查询 2
        个账号。不同 key 可能属于同一账号，余额不可直接相加。
      </p>
    </section>
  );
}
