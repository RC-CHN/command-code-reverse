import { Card, Empty, Table, Tag } from "antd";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { Snapshot } from "../types";
import { duration, money, num } from "../format";
export function Models({ data }: { data: Snapshot }) {
  const top = [...data.models]
    .sort(
      (a, b) =>
        b.tokens.input + b.tokens.output - (a.tokens.input + a.tokens.output),
    )
    .slice(0, 8);
  return (
    <section id="models">
      <Card
        title="模型消耗"
        extra={<Tag>{data.models.length} 个分组 · 启动累计</Tag>}
      >
        <p className="muted">
          用量最多的 8 个模型。输入与输出堆叠展示；完整明细见下表。
        </p>
        {top.length ? (
          <div
            className="model-chart"
            role="img"
            aria-label="模型输入和输出 Token 用量对比条形图"
          >
            <ResponsiveContainer>
              <BarChart
                data={top}
                layout="vertical"
                margin={{ left: 0, right: 20 }}
              >
                <CartesianGrid horizontal={false} strokeDasharray="3 5" />
                <XAxis
                  type="number"
                  tickFormatter={(v) => num(v)}
                  axisLine={false}
                  tickLine={false}
                />
                <YAxis
                  type="category"
                  dataKey="model"
                  width={110}
                  tickFormatter={(v) =>
                    String(v).length > 17 ? String(v).slice(0, 16) + "…" : v
                  }
                  tick={{ fontSize: 11 }}
                  axisLine={false}
                  tickLine={false}
                />
                <Tooltip formatter={(v) => num(Number(v))} />
                <Legend />
                <Bar
                  name="输入 Token"
                  dataKey="tokens.input"
                  stackId="tokens"
                  fill="#13856e"
                  isAnimationActive={false}
                />
                <Bar
                  name="输出 Token"
                  dataKey="tokens.output"
                  stackId="tokens"
                  fill="#8bbeb0"
                  radius={[0, 4, 4, 0]}
                  isAnimationActive={false}
                />
              </BarChart>
            </ResponsiveContainer>
          </div>
        ) : (
          <Empty
            description="首次请求完成后显示消耗"
            image={Empty.PRESENTED_IMAGE_SIMPLE}
          />
        )}
        <Table
          rowKey="model"
          dataSource={data.models}
          size="middle"
          scroll={{ x: 1050 }}
          pagination={{
            pageSize: 10,
            hideOnSinglePage: true,
            showSizeChanger: false,
          }}
          columns={[
            {
              title: "模型",
              dataIndex: "model",
              width: 210,
              render: (v: string) => (
                <span className="mono break">{v || "未解析模型"}</span>
              ),
            },
            {
              title: "请求 / 成功",
              sorter: (a, b) => a.requests - b.requests,
              render: (_, m) => `${num(m.requests)} / ${num(m.succeeded)}`,
            },
            {
              title: "输入 / 输出",
              sorter: (a, b) =>
                a.tokens.input +
                a.tokens.output -
                (b.tokens.input + b.tokens.output),
              render: (_, m) =>
                `${num(m.tokens.input)} / ${num(m.tokens.output)}`,
            },
            {
              title: "缓存读 / 写",
              render: (_, m) =>
                `${num(m.tokens.cached)} / ${num(m.tokens.cacheWrite)}`,
            },
            { title: "思考", render: (_, m) => num(m.tokens.reasoning) },
            {
              title: "平均耗时",
              render: (_, m) => duration(m.latencyMs / m.requests),
            },
            {
              title: "已报告费用",
              sorter: (a, b) => a.costUSD - b.costUSD,
              render: (_, m) => (
                <>
                  {money(m.costReports ? m.costUSD : null)}
                  <div className="fine">{num(m.costReports)} 次报告</div>
                </>
              ),
            },
          ]}
        />
      </Card>
    </section>
  );
}
