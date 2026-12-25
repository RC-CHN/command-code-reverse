import { defineConfig } from "@playwright/test";
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  workers: 2,
  use: {
    baseURL: "http://127.0.0.1:3057",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    {
      name: "desktop",
      use: { browserName: "chromium", viewport: { width: 1440, height: 1000 } },
    },
    {
      name: "mobile",
      use: {
        browserName: "chromium",
        viewport: { width: 390, height: 844 },
        isMobile: true,
        hasTouch: true,
      },
    },
  ],
  webServer: {
    command: "go run ./cmd/commandcode-proxy",
    cwd: "..",
    url: "http://127.0.0.1:3057/healthz",
    reuseExistingServer: false,
    timeout: 120000,
    env: {
      HOST: "127.0.0.1",
      PORT: "3057",
      COMMAND_CODE_API_KEY: "test-only-upstream",
      PROXY_API_KEY: "test-only-inference",
      AUTH_MODE: "managed",
      DASHBOARD_ENABLED: "true",
      DASHBOARD_API_KEY: "",
      METRICS_ENABLED: "true",
      FINGERPRINT_ENABLED: "false",
      COMMAND_CODE_API_BASE: "http://127.0.0.1:9",
      COMMAND_CODE_VERSION_PIN: "1.100.3",
      SESSION_CACHE_BACKEND: "memory",
      SESSION_REDIS_URL: "",
      SESSION_SEED: "test-only-session",
    },
  },
});
