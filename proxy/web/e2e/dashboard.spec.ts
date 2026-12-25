import { expect, test } from "@playwright/test";
import { snapshot } from "./fixtures";

test("real Go server serves bundled app, optional auth and Prometheus", async ({
  page,
  request,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.addInitScript(() => {
    (window as unknown as { csp: string[] }).csp = [];
    document.addEventListener("securitypolicyviolation", (e) =>
      (window as unknown as { csp: string[] }).csp.push(e.violatedDirective),
    );
  });
  await page.goto("/dashboard/");
  await expect(page.getByRole("heading", { name: "运行概览" })).toBeVisible();
  await expect(page.getByLabel("面板访问密钥")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "退出面板" })).toHaveCount(0);
  await expect(page.getByText("本地 LRU", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("link", { name: "查看 /metrics" }),
  ).toHaveAttribute("href", "../metrics");
  expect(
    (await request.post("/v1/chat/completions", { data: {} })).status(),
  ).toBe(401);
  const metrics = await request.get("/metrics");
  expect(metrics.status()).toBe(200);
  expect(await metrics.text()).toContain(
    "commandcode_proxy_inference_duration_seconds_bucket",
  );
  expect(errors).toEqual([]);
  expect(
    await page.evaluate(() => (window as unknown as { csp: string[] }).csp),
  ).toEqual([]);
});

test("charts, filters, request detail, key quota, polling and responsive layout", async ({
  page,
}, info) => {
  let polls = 0,
    usageCalls = 0;
  const headers: string[] = [];
  await page.route("**/dashboard/api/stats?*", async (route) => {
    polls++;
    headers.push(route.request().headers().authorization || "");
    const scope = new URL(route.request().url()).searchParams.get("endpoint");
    await route.fulfill({ json: snapshot(scope === "jev" ? "jev" : "llm") });
  });
  await page.route("**/dashboard/api/keys/*/usage", async (route) => {
    usageCalls++;
    headers.push(route.request().headers().authorization || "");
    await route.fulfill({
      json: {
        fetchedAt: new Date().toISOString(),
        credits: { monthlyCredits: 9, purchasedCredits: 2, freeCredits: 1 },
        subscription: { planId: "Pro", status: "active" },
        windowLimits: {
          limited: true,
          fiveHour: { used: 2, cap: 10, resetAt: "2026-12-26T00:00:00Z" },
        },
      },
    });
  });
  await page.goto("/dashboard/");
  await expect(
    page.getByText("Redis 不可用 · 本地降级", { exact: true }),
  ).toBeVisible();
  await expect(page.locator(".recharts-wrapper")).toHaveCount(4);
  await page.getByRole("button", { name: "查询上游额度" }).first().click();
  await expect(page.getByText("$12.0000", { exact: true })).toBeVisible();
  expect(usageCalls).toBe(1);
  await page.getByRole("button", { name: "查看请求 req-ok-001" }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await expect(
    page.getByRole("dialog").getByText("27,000 / 500", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "关闭", exact: true }).click();
  await page
    .getByRole("textbox", { name: "搜索请求" })
    .fill("upstream_connection_error");
  await expect(
    page.getByRole("button", { name: "查看请求 req-ok-001" }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "查看请求 req-error-002" }),
  ).toBeVisible();
  await page.getByRole("textbox", { name: "搜索请求" }).clear();
  await page.getByRole("button", { name: "暂停刷新" }).click();
  await expect(page.getByText("已暂停", { exact: true })).toBeVisible();
  // Allow an already dispatched request to settle, then ensure the next interval does not poll.
  await page.waitForTimeout(300);
  const count = polls;
  await page.waitForTimeout(5200);
  expect(polls).toBe(count);
  await page.getByRole("button", { name: "手动刷新" }).click();
  await expect.poll(() => polls).toBeGreaterThan(count);
  await page.getByText("Jev", { exact: true }).click();
  await expect
    .poll(async () => page.locator(".metric-grid").innerText())
    .toContain("58");
  await page.getByText("LLM", { exact: true }).click();
  await expect
    .poll(async () => page.locator(".metric-grid").innerText())
    .toContain("1,234");
  await page.getByRole("button", { name: "继续刷新" }).click();
  const resumed = polls;
  await expect.poll(() => polls, { timeout: 7000 }).toBeGreaterThan(resumed);
  expect(headers.every((h) => !h)).toBe(true);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.screenshot({ path: info.outputPath("overview.png") });
  await page.screenshot({
    path: info.outputPath("dashboard.png"),
    fullPage: true,
  });
});

test("explicit key login, expiry and no browser credential persistence", async ({
  page,
}) => {
  let expired = false;
  await page.route("**/dashboard/api/config", (route) =>
    route.fulfill({ json: { authRequired: true } }),
  );
  await page.route("**/dashboard/api/stats?*", (route) =>
    route.request().headers().authorization === "Bearer dashboard-test-key" &&
    !expired
      ? route.fulfill({ json: snapshot() })
      : route.fulfill({ status: 401, json: { error: { message: "denied" } } }),
  );
  await page.goto("/dashboard/");
  await page.getByLabel("面板访问密钥").fill("wrong");
  await page.getByRole("button", { name: "进入运行面板" }).click();
  await expect(
    page.getByText("访问密钥无效，请重新登录。", { exact: true }),
  ).toBeVisible();
  await page.getByLabel("面板访问密钥").fill("dashboard-test-key");
  await page.getByRole("button", { name: "进入运行面板" }).click();
  await expect(page.getByRole("heading", { name: "运行概览" })).toBeVisible();
  expect(
    await page.evaluate(() => [
      localStorage.length,
      sessionStorage.length,
      document.cookie,
    ]),
  ).toEqual([0, 0, ""]);
  expired = true;
  await page.getByRole("button", { name: "手动刷新" }).click();
  await expect(page.getByLabel("面板访问密钥")).toBeVisible();
  await expect(
    page.getByText("访问密钥无效，请重新登录。", { exact: true }),
  ).toBeVisible();
});

test("bootstrap failure retries, stale response recovers and instance changes clear quota", async ({
  page,
}) => {
  let configFails = true,
    statsFails = false,
    instance = "first";
  await page.route("**/dashboard/api/config", (route) =>
    configFails
      ? route.fulfill({ status: 503, json: {} })
      : route.fulfill({ json: { authRequired: false } }),
  );
  await page.route("**/dashboard/api/stats?*", (route) =>
    statsFails
      ? route.fulfill({ status: 502, json: {} })
      : route.fulfill({ json: { ...snapshot(), instanceId: instance } }),
  );
  await page.route("**/dashboard/api/keys/*/usage", (route) =>
    route.fulfill({
      json: {
        fetchedAt: new Date().toISOString(),
        credits: { monthlyCredits: 8, purchasedCredits: 0, freeCredits: 0 },
      },
    }),
  );
  await page.goto("/dashboard/");
  await expect(page.getByRole("button", { name: "重新连接" })).toBeVisible();
  configFails = false;
  await page.getByRole("button", { name: "重新连接" }).click();
  await expect(page.getByRole("heading", { name: "运行概览" })).toBeVisible();
  await page.getByRole("button", { name: "查询上游额度" }).first().click();
  await expect(page.getByText("$8.0000", { exact: true })).toBeVisible();
  statsFails = true;
  await page.getByRole("button", { name: "手动刷新" }).click();
  await expect(page.getByText("连接中断", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "运行概览" })).toBeVisible();
  statsFails = false;
  instance = "second";
  await page.getByRole("button", { name: "手动刷新" }).click();
  await expect(
    page.getByText("实例已切换，统计与额度缓存已重置。本面板不跨 Pod 聚合。", {
      exact: true,
    }),
  ).toBeVisible();
  await expect(page.getByText("$8.0000", { exact: true })).toHaveCount(0);
});
