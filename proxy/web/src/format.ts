import type { RecordEntry } from "./types";
const formatter = new Intl.NumberFormat("zh-CN");
export const num = (n?: number | null) =>
  n == null ? "—" : formatter.format(n);
export const money = (n?: number | null) =>
  n == null ? "—" : "$" + n.toFixed(n !== 0 && Math.abs(n) < 0.01 ? 6 : 4);
export const duration = (ms: number) =>
  ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(2)} s`;
export const date = (s?: string) =>
  s ? new Date(s).toLocaleString("zh-CN", { hour12: false }) : "未提供";
export const bytes = (n: number) => `${(n / 1048576).toFixed(1)} MiB`;
export const elapsed = (s: number) =>
  s >= 86400
    ? `${(s / 86400).toFixed(1)} 天`
    : s >= 3600
      ? `${(s / 3600).toFixed(1)} 小时`
      : `${Math.max(0, Math.floor(s / 60))} 分钟`;
export const outcome = (r: RecordEntry) =>
  r.result === "ok" ? "ok" : r.result === "canceled" ? "canceled" : "failed";
export const resultName = (r: RecordEntry) =>
  r.result === "ok" ? "完成" : r.result === "canceled" ? "已取消" : r.result;
export function percentile(records: RecordEntry[], p: number): number | null {
  if (!records.length) return null;
  const sorted = records.map((r) => r.latencyMs).sort((a, b) => a - b);
  return sorted[Math.max(0, Math.ceil(sorted.length * p) - 1)];
}
export function filterRecords(
  records: RecordEntry[],
  query: string,
  result: string,
  key: string,
) {
  const q = query.trim().toLocaleLowerCase();
  return records.filter(
    (r) =>
      (!result || outcome(r) === result) &&
      (!key || r.keyId === key) &&
      (!q ||
        [r.id, r.model, r.result, ...r.attempts.map((a) => a.keyId)].some((v) =>
          v.toLocaleLowerCase().includes(q),
        )),
  );
}
export interface ActivitySample {
  time: number;
  count: number;
  rate: number;
}
export function appendSample(
  previous: ActivitySample[],
  now: string,
  count: number,
): ActivitySample[] {
  const time = new Date(now).valueOf(),
    last = previous.at(-1);
  if (last && time <= last.time) return previous;
  const rate =
    last && count >= last.count
      ? ((count - last.count) * 60000) / (time - last.time)
      : 0;
  return [
    ...previous.filter((s) => s.time >= time - 300000),
    { time, count, rate },
  ].slice(-61);
}
