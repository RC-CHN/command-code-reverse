export type Endpoint = "llm" | "jev";
export interface Tokens {
  input: number;
  output: number;
  cached: number;
  cacheWrite: number;
  reasoning: number;
}
export interface Aggregate {
  requests: number;
  succeeded: number;
  failed: number;
  canceled: number;
  attempts: number;
  inFlight: number;
  tokens: Tokens;
  usageReports: number;
  costUSD: number;
  costReports: number;
  latencyMs: number;
}
export interface RecordEntry {
  id: string;
  startedAt: string;
  endpoint: Endpoint;
  model: string;
  stream: boolean;
  keyId: string;
  attempts: { keyId: string; result: string }[];
  omittedAttempts: number;
  result: string;
  status: number;
  latencyMs: number;
  usage: Tokens | null;
  costUSD: number | null;
}
export interface RouteKey {
  id: string;
  available: boolean;
  probing: boolean;
  retryAt?: string;
  reason?: string;
}
export interface CacheStatus {
  mode: string;
  state: string;
  localEntries: number;
  capacity: number;
  ttlSeconds: number;
  redisFailures: number;
  redisLastSuccess: number;
}
export interface Snapshot {
  instanceId: string;
  startedAt: string;
  now: string;
  endpoint: Endpoint;
  totals: Aggregate;
  keys: (Aggregate & { id: string })[];
  models: (Aggregate & { model: string })[];
  recent: RecordEntry[];
  capacity: number;
  routing: { next: string; keys: RouteKey[] };
  authMode: string;
  version: string;
  metricsEnabled: boolean;
  runtime: {
    startedAt: string;
    uptimeSeconds: number;
    heapBytes: number;
    runtimeBytes: number;
    goroutines: number;
    gcCycles: number;
    goVersion: string;
  };
  sessionCache: CacheStatus;
}
export interface WindowUsage {
  used?: number;
  cap?: number;
  resetAt?: string;
  exceeded?: boolean;
}
export interface AccountUsage {
  fetchedAt: string;
  credits?: {
    monthlyCredits?: number;
    purchasedCredits?: number;
    freeCredits?: number;
  };
  subscription?: {
    planId?: string;
    status?: string;
    cancelAtPeriodEnd?: boolean;
    currentPeriodEnd?: string;
  };
  summary?: {
    periodBasis?: string;
    totalCount?: number;
    totalCost?: number;
    totalTokensIn?: number;
    totalTokensOut?: number;
    completedCount?: number;
    failedCount?: number;
  };
  windowLimits?: {
    limited?: boolean;
    fiveHour?: WindowUsage;
    weekly?: WindowUsage;
  };
  orgLimits?: {
    modelLabel?: string;
    model?: string;
    spent?: number;
    limit?: number;
    resetAt?: string;
    exceeded?: boolean;
  }[];
  errors?: { section: string; status?: number }[];
}
