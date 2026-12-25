import { describe, expect, it } from "vitest";
import { appendSample, filterRecords, money, percentile } from "./format";
import { snapshot } from "../e2e/fixtures";
describe("bounded dashboard views", () => {
  it("filters stream errors independently of HTTP 200, without mutating history", () => {
    const data = snapshot().recent;
    expect(
      filterRecords(data, "connection", "failed", "key-1").map((r) => r.id),
    ).toEqual(["req-error-002"]);
    expect(filterRecords(data, "req-ok", "ok", "key-2")).toHaveLength(1);
    expect(filterRecords(data, "", "failed", "key-2")).toHaveLength(0);
    expect(percentile(data, 0.95)).toBe(15780);
    expect(percentile([], 0.95)).toBeNull();
    expect(data[0].id).toBe("req-ok-001");
  });
  it("distinguishes missing costs from reported zero", () => {
    expect(money(null)).toBe("—");
    expect(money(0)).toBe("$0.0000");
    expect(money(0.0001)).toBe("$0.000100");
  });
  it("bounds activity by count and five-minute age and handles counter reset", () => {
    let samples: ReturnType<typeof appendSample> = [];
    for (let i = 0; i < 10000; i++)
      samples = appendSample(samples, new Date(i * 1000).toISOString(), i);
    expect(samples).toHaveLength(61);
    expect(samples.at(-1)?.rate).toBe(60);
    const before = samples;
    samples = appendSample(samples, new Date(9999 * 1000).toISOString(), 10000);
    expect(samples).toBe(before);
    samples = appendSample(samples, new Date(11000 * 1000).toISOString(), 0);
    expect(samples).toHaveLength(1);
    expect(samples[0].rate).toBe(0);
  });
});
