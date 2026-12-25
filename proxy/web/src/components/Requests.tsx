import { useMemo, useState } from "react";
import {
  Button,
  Card,
  Descriptions,
  Drawer,
  Input,
  Select,
  Space,
  Table,
  Tag,
  Timeline,
  Typography,
} from "antd";
import { SearchOutlined } from "@ant-design/icons";
import type { RecordEntry, Snapshot } from "../types";
import {
  date,
  duration,
  filterRecords,
  money,
  num,
  outcome,
  percentile,
  resultName,
} from "../format";
function Result({ record }: { record: RecordEntry }) {
  return (
    <Tag
      color={
        outcome(record) === "ok"
          ? "success"
          : outcome(record) === "canceled"
            ? "warning"
            : "error"
      }
    >
      {resultName(record)}
    </Tag>
  );
}
export function Requests({ data }: { data: Snapshot }) {
  const [query, setQuery] = useState(""),
    [result, setResult] = useState(""),
    [key, setKey] = useState("");
  const [selected, setSelected] = useState<RecordEntry | null>(null);
  const filtered = useMemo(
    () => filterRecords(data.recent, query, result, key),
    [data.recent, query, result, key],
  );
  const p95 = percentile(data.recent, 0.95),
    p50 = percentile(data.recent, 0.5);
  return (
    <section id="requests">
      <Card title="最近请求" extra={<Tag>不存请求体</Tag>}>
        <div className="request-summary">
          <span className="muted">
            LLM / Jev 共用最近 {data.capacity} 条队列，旧记录自动覆盖。
          </span>
          <Space wrap>
            <Tag>当前队列 P50 · {p50 == null ? "—" : duration(p50)}</Tag>
            <Tag>P95 · {p95 == null ? "—" : duration(p95)}</Tag>
          </Space>
        </div>
        <div className="filters">
          <Input
            aria-label="搜索请求"
            prefix={<SearchOutlined />}
            placeholder="搜索模型、请求 ID、错误或 key"
            allowClear
            maxLength={160}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <Select
            aria-label="筛选结果"
            value={result}
            onChange={setResult}
            options={[
              { value: "", label: "全部结果" },
              { value: "ok", label: "完成" },
              { value: "failed", label: "失败" },
              { value: "canceled", label: "取消" },
            ]}
          />
          <Select
            aria-label="筛选 key"
            value={key}
            onChange={setKey}
            options={[
              { value: "", label: "全部 key" },
              ...data.keys.map((k) => ({ value: k.id, label: k.id })),
            ]}
          />
          <span className="fine">
            {filtered.length} / {data.recent.length} 条
          </span>
        </div>
        <Table
          rowKey="id"
          size="middle"
          dataSource={filtered}
          scroll={{ x: 1000 }}
          pagination={{
            pageSize: 10,
            hideOnSinglePage: true,
            showSizeChanger: false,
          }}
          locale={{
            emptyText: data.recent.length
              ? "没有匹配的请求"
              : "等待请求完成；不记录对话内容",
          }}
          columns={[
            {
              title: "时间 / 请求",
              width: 160,
              render: (_, r) => (
                <>
                  <Button
                    type="link"
                    className="request-link"
                    onClick={() => setSelected(r)}
                    aria-label={`查看请求 ${r.id}`}
                  >
                    {new Date(r.startedAt).toLocaleTimeString("zh-CN", {
                      hour12: false,
                    })}
                  </Button>
                  <div className="mono fine">{r.id.slice(-8)}</div>
                </>
              ),
            },
            {
              title: "模型",
              width: 210,
              render: (_, r) => (
                <>
                  <span className="mono break">{r.model || "未解析模型"}</span>
                  <div className="fine">{r.stream ? "流式" : "非流式"}</div>
                </>
              ),
            },
            {
              title: "实际 key",
              render: (_, r) => (
                <>
                  {r.keyId || "未发往上游"}
                  <div className="fine">
                    {r.attempts.length + r.omittedAttempts} 次尝试
                  </div>
                </>
              ),
            },
            {
              title: "结果",
              width: 210,
              render: (_, r) => (
                <>
                  <Result record={r} />
                  <div className="fine">HTTP {r.status}</div>
                </>
              ),
            },
            {
              title: "耗时",
              sorter: (a, b) => a.latencyMs - b.latencyMs,
              render: (_, r) => duration(r.latencyMs),
            },
            {
              title: "输入 / 输出",
              render: (_, r) =>
                r.usage
                  ? `${num(r.usage.input)} / ${num(r.usage.output)}`
                  : "未报告",
            },
            { title: "费用", render: (_, r) => money(r.costUSD) },
          ]}
        />
        <p className="fine">
          点击请求时间查看尝试顺序及用量明细。HTTP 200
          仍可能发生流内错误，以「结果」为准；分位数只代表当前接口保留的队列。
        </p>
      </Card>
      <Drawer
        title="请求详情"
        open={!!selected}
        onClose={() => setSelected(null)}
        size="large"
        className="request-drawer"
      >
        {selected && (
          <>
            <Typography.Paragraph
              className="mono"
              copyable={{ text: selected.id }}
            >
              {selected.id}
            </Typography.Paragraph>
            <Descriptions
              column={1}
              bordered
              size="small"
              items={[
                {
                  key: "time",
                  label: "开始时间",
                  children: date(selected.startedAt),
                },
                {
                  key: "model",
                  label: "模型 / 模式",
                  children: (
                    <span className="break">
                      {selected.model || "未解析"} ·{" "}
                      {selected.stream ? "流式" : "非流式"}
                    </span>
                  ),
                },
                {
                  key: "result",
                  label: "结果 / HTTP",
                  children: (
                    <>
                      <Result record={selected} />
                      HTTP {selected.status}
                    </>
                  ),
                },
                {
                  key: "latency",
                  label: "全程耗时",
                  children: duration(selected.latencyMs),
                },
                {
                  key: "cost",
                  label: "上游报告费用",
                  children: money(selected.costUSD),
                },
                {
                  key: "tokens",
                  label: "输入 / 输出",
                  children: selected.usage
                    ? `${num(selected.usage.input)} / ${num(selected.usage.output)}`
                    : "未报告",
                },
                {
                  key: "cache",
                  label: "缓存读 / 写",
                  children: selected.usage
                    ? `${num(selected.usage.cached)} / ${num(selected.usage.cacheWrite)}`
                    : "未报告",
                },
                {
                  key: "reasoning",
                  label: "思考 Token",
                  children: num(selected.usage?.reasoning),
                },
              ]}
            />
            <h3>上游尝试顺序</h3>
            <Timeline
              items={selected.attempts.map((a, i) => ({
                key: i,
                color: a.result === "failed" ? "red" : "green",
                title: a.keyId,
                content:
                  a.result === "failed"
                    ? "本次尝试失败，继续轮换"
                    : "已选中（本次请求的最终结果见上方）",
              }))}
            />
            {!selected.attempts.length && (
              <p className="muted">未选中上游 key。</p>
            )}
            {selected.omittedAttempts > 0 && (
              <p>
                另有 {selected.omittedAttempts} 次尝试未保存明细；最后选中{" "}
                {selected.keyId}。
              </p>
            )}
          </>
        )}
      </Drawer>
    </section>
  );
}
