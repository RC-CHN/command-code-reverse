import { Card, Col, Empty, Row, Statistic, Tag } from "antd";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { Snapshot } from "../types";
import { duration, money, num, type ActivitySample } from "../format";
const colors = ["#13856e", "#df665a", "#c39445"];
export function Overview({
  data,
  samples,
}: {
  data: Snapshot;
  samples: ActivitySample[];
}) {
  const a = data.totals;
  const outcomes = [
    { name: "成功", value: a.succeeded },
    { name: "失败", value: a.failed },
    { name: "取消", value: a.canceled },
  ];
  return (
    <section id="overview">
      <div className="metric-grid">
        <Card>
          <div className="eyebrow">完成请求</div>
          <Statistic value={a.requests} />
          <div className="metric-foot">
            进行中 <b>{num(a.inFlight)}</b> · 上游尝试 {num(a.attempts)}
          </div>
        </Card>
        <Card>
          <div className="eyebrow">总 TOKEN</div>
          <Statistic value={a.tokens.input + a.tokens.output} />
          <div className="metric-foot">
            输入 {num(a.tokens.input)} / 输出 {num(a.tokens.output)}
          </div>
        </Card>
        <Card className="cost-card">
          <div className="eyebrow">已报告费用 · USD</div>
          <Statistic value={money(a.costReports ? a.costUSD : null)} />
          <div className="metric-foot">
            {num(a.costReports)} / {num(a.requests)} 次请求报告费用
          </div>
        </Card>
        <Card>
          <div className="eyebrow">平均全程耗时</div>
          <Statistic
            value={a.requests ? duration(a.latencyMs / a.requests) : "—"}
          />
          <div className="metric-foot">含拒绝、取消及流内错误</div>
        </Card>
      </div>
      <Row gutter={[20, 20]}>
        <Col xs={24} xl={16}>
          <Card title="请求活动" extra={<Tag>页面采样 · 最近 5 分钟</Tag>}>
            <div className="chart-caption">
              <strong>{(samples.at(-1)?.rate || 0).toFixed(1)}</strong>
              <span>完成请求 / 分钟</span>
            </div>
            <div
              className="chart"
              role="img"
              aria-label="页面打开后最近五分钟的请求速率面积图"
            >
              <ResponsiveContainer>
                <AreaChart
                  data={samples}
                  margin={{ left: 0, right: 10, top: 10, bottom: 0 }}
                >
                  <defs>
                    <linearGradient
                      id="activity-fill"
                      x1="0"
                      y1="0"
                      x2="0"
                      y2="1"
                    >
                      <stop
                        offset="0%"
                        stopColor="#13856e"
                        stopOpacity={0.25}
                      />
                      <stop
                        offset="100%"
                        stopColor="#13856e"
                        stopOpacity={0.01}
                      />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 5" vertical={false} />
                  <XAxis
                    dataKey="time"
                    type="number"
                    domain={[
                      new Date(data.now).valueOf() - 300000,
                      new Date(data.now).valueOf(),
                    ]}
                    allowDataOverflow
                    tickFormatter={(t) =>
                      new Date(t).toLocaleTimeString("zh-CN", {
                        hour: "2-digit",
                        minute: "2-digit",
                      })
                    }
                    tickLine={false}
                    axisLine={false}
                  />
                  <YAxis width={40} tickLine={false} axisLine={false} />
                  <Tooltip
                    labelFormatter={(t) =>
                      new Date(Number(t)).toLocaleTimeString("zh-CN")
                    }
                    formatter={(v) => [Number(v).toFixed(1), "请求 / 分钟"]}
                  />
                  <Area
                    name="请求 / 分钟"
                    dataKey="rate"
                    stroke="#13856e"
                    strokeWidth={2}
                    fill="url(#activity-fill)"
                    isAnimationActive={false}
                  />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          </Card>
        </Col>
        <Col xs={24} xl={8}>
          <Card title="请求结果" extra={<Tag>启动累计</Tag>}>
            <div
              className="donut"
              role="img"
              aria-label={`成功 ${a.succeeded}，失败 ${a.failed}，取消 ${a.canceled}`}
            >
              {a.requests ? (
                <>
                  <ResponsiveContainer>
                    <PieChart>
                      <Pie
                        data={outcomes}
                        dataKey="value"
                        innerRadius="68%"
                        outerRadius="90%"
                        paddingAngle={3}
                        isAnimationActive={false}
                      >
                        {outcomes.map((v, i) => (
                          <Cell key={v.name} fill={colors[i]} />
                        ))}
                      </Pie>
                      <Tooltip formatter={(v) => num(Number(v))} />
                    </PieChart>
                  </ResponsiveContainer>
                  <div className="donut-center">
                    <strong>
                      {((a.succeeded / a.requests) * 100).toFixed(1)}%
                    </strong>
                    <span>成功率</span>
                  </div>
                </>
              ) : (
                <Empty
                  image={Empty.PRESENTED_IMAGE_SIMPLE}
                  description="等待首次请求"
                />
              )}
            </div>
            <div className="legend">
              {outcomes.map((v, i) => (
                <span key={v.name}>
                  <i style={{ background: colors[i] }} />
                  {v.name} <b>{num(v.value)}</b>
                </span>
              ))}
            </div>
          </Card>
        </Col>
      </Row>
      <div className="token-strip">
        {[
          ["缓存读取", num(a.tokens.cached)],
          ["缓存写入", num(a.tokens.cacheWrite)],
          ["思考 Token", num(a.tokens.reasoning)],
          ["用量报告覆盖", `${num(a.usageReports)} / ${num(a.requests)}`],
        ].map(([label, value]) => (
          <div key={label}>
            <span>{label}</span>
            <strong>{value}</strong>
          </div>
        ))}
      </div>
      <p className="fine">
        Token
        与费用来自成功完成响应的已报告用量；失败或中断仍可能产生上游扣费。缓存和思考是明细，不重复加入总
        Token。未报告显示为「—」，不视为免费。
      </p>
    </section>
  );
}
