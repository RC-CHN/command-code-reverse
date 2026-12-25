export class APIError extends Error {
  constructor(public status: number) {
    super(
      status === 401
        ? "访问密钥无效，请重新登录。"
        : `暂时无法获取数据（HTTP ${status}）。`,
    );
  }
}
export class Client {
  private controllers = new Set<AbortController>();
  constructor(private key = "") {}
  async get<T>(path: string, signal?: AbortSignal): Promise<T> {
    const controller = new AbortController();
    this.controllers.add(controller);
    const timeout = setTimeout(() => controller.abort(), 18000);
    try {
      const response = await fetch(new URL(`api/${path}`, document.baseURI), {
        headers: this.key ? { Authorization: `Bearer ${this.key}` } : {},
        signal: signal
          ? AbortSignal.any([signal, controller.signal])
          : controller.signal,
        cache: "no-store",
        credentials: "omit",
      });
      if (!response.ok) throw new APIError(response.status);
      return (await response.json()) as T;
    } finally {
      clearTimeout(timeout);
      this.controllers.delete(controller);
    }
  }
  abort() {
    for (const c of this.controllers) c.abort();
    this.controllers.clear();
  }
}
export const errorMessage = (e: unknown) =>
  e instanceof Error && e.name === "AbortError"
    ? "连接超时，请重试。"
    : e instanceof Error
      ? e.message
      : "连接中断，请稍后重试。";
