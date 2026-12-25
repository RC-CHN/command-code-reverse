import type { Snapshot } from "../src/types";
export function snapshot(endpoint: "llm" | "jev" = "llm"): Snapshot {
  const totals = {
    requests: 1234,
    succeeded: 1200,
    failed: 30,
    canceled: 4,
    attempts: 1260,
    inFlight: 3,
    tokens: {
      input: 1852000,
      output: 284000,
      cached: 1400000,
      cacheWrite: 24000,
      reasoning: 56000,
    },
    usageReports: 1200,
    costUSD: 12.8425,
    costReports: 1180,
    latencyMs: 23456000,
  };
  return {
    instanceId: "fixture-instance-9c41",
    startedAt: "2026-12-25T00:00:00Z",
    now: new Date().toISOString(),
    endpoint,
    totals:
      endpoint === "jev"
        ? { ...totals, requests: 58, succeeded: 58, failed: 0, canceled: 0 }
        : totals,
    keys: [
      { ...totals, id: "key-1", requests: 400, failed: 20 },
      { ...totals, id: "key-2", requests: 834 },
    ],
    models: [
      { ...totals, model: "deepseek/v4.1-flash" },
      {
        ...totals,
        model: "gemini/pro",
        tokens: { ...totals.tokens, input: 620000, output: 78000 },
      },
    ],
    recent: [
      {
        id: "req-ok-001",
        startedAt: "2026-12-25T00:01:00Z",
        endpoint,
        model: "deepseek/v4.1-flash",
        stream: true,
        keyId: "key-2",
        attempts: [
          { keyId: "key-1", result: "failed" },
          { keyId: "key-2", result: "accepted" },
        ],
        omittedAttempts: 0,
        result: "ok",
        status: 200,
        latencyMs: 15780,
        usage: {
          input: 35000,
          output: 1200,
          cached: 27000,
          cacheWrite: 500,
          reasoning: 400,
        },
        costUSD: 0.015,
      },
      {
        id: "req-error-002",
        startedAt: "2026-12-25T00:00:30Z",
        endpoint,
        model: "gemini/pro",
        stream: true,
        keyId: "key-1",
        attempts: [{ keyId: "key-1", result: "accepted" }],
        omittedAttempts: 0,
        result: "upstream_connection_error",
        status: 200,
        latencyMs: 9850,
        usage: null,
        costUSD: null,
      },
    ],
    capacity: 100,
    routing: {
      next: "key-2",
      keys: [
        {
          id: "key-1",
          available: false,
          probing: false,
          reason: "rate_limited",
          retryAt: "2026-12-25T01:00:00Z",
        },
        { id: "key-2", available: true, probing: false },
      ],
    },
    authMode: "managed",
    version: "dev",
    metricsEnabled: true,
    runtime: {
      startedAt: "2026-12-25T00:00:00Z",
      uptimeSeconds: 5400,
      heapBytes: 24 * 1048576,
      runtimeBytes: 48 * 1048576,
      goroutines: 26,
      gcCycles: 8,
      goVersion: "go1.24.0",
    },
    sessionCache: {
      mode: "redis",
      state: "fallback",
      localEntries: 1024,
      capacity: 32768,
      ttlSeconds: 86400,
      redisFailures: 2,
      redisLastSuccess: 1798156800,
    },
  };
}
