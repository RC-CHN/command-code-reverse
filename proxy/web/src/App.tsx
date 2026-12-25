import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import { Alert, Button, Card, Form, Input, Spin } from "antd";
import { APIError, Client, errorMessage } from "./api";
import type { Snapshot } from "./types";
export interface Session {
  client: Client;
  initial: Snapshot;
  protected: boolean;
}
const Console = lazy(() => import("./Console"));
export default function App() {
  const [session, setSession] = useState<Session | null>(null),
    [phase, setPhase] = useState<"loading" | "login" | "error">("loading");
  const [error, setError] = useState(""),
    [attempt, setAttempt] = useState(0),
    [loggingIn, setLoggingIn] = useState(false);
  const [form] = Form.useForm<{ key: string }>();
  useEffect(() => {
    let active = true;
    const client = new Client();
    void (async () => {
      try {
        const config = await client.get<{ authRequired: boolean }>("config");
        if (!active) return;
        if (config.authRequired) {
          setPhase("login");
          return;
        }
        const initial = await client.get<Snapshot>("stats?endpoint=llm");
        if (active) setSession({ client, initial, protected: false });
      } catch (e) {
        if (active) {
          setError(errorMessage(e));
          setPhase(
            e instanceof APIError && e.status === 401 ? "login" : "error",
          );
        }
      }
    })();
    return () => {
      active = false;
      client.abort();
    };
  }, [attempt]);
  const logout = useCallback((message = "") => {
    setSession(null);
    setPhase("login");
    setError(message);
  }, []);
  async function login(values: { key: string }) {
    setLoggingIn(true);
    setError("");
    form.resetFields();
    const client = new Client(values.key);
    try {
      const initial = await client.get<Snapshot>("stats?endpoint=llm");
      setSession({ client, initial, protected: true });
    } catch (e) {
      client.abort();
      setError(errorMessage(e));
    } finally {
      setLoggingIn(false);
    }
  }
  if (session)
    return (
      <Suspense
        fallback={
          <div className="login-shell">
            <Spin size="large" />
          </div>
        }
      >
        <Console session={session} onLogout={logout} />
      </Suspense>
    );
  return (
    <div className="login-shell">
      <Card className="login-card">
        <div className="login-mark">C↗</div>
        <div className="eyebrow">COMMAND CODE / CONSOLE</div>
        <h1>{phase === "login" ? "看见每一次调用。" : "正在打开运行面板。"}</h1>
        <p className="muted">请求、消耗与账号状态，集中在一个视图。</p>
        {phase === "loading" && (
          <Spin tip="正在连接">
            <div className="loading-space" />
          </Spin>
        )}
        {!!error && <Alert type="error" title={error} showIcon />}
        {phase === "error" && (
          <Button
            type="primary"
            block
            onClick={() => {
              setPhase("loading");
              setError("");
              setAttempt((v) => v + 1);
            }}
          >
            重新连接
          </Button>
        )}
        {phase === "login" && (
          <Form
            form={form}
            layout="vertical"
            onFinish={(values) => void login(values)}
          >
            <Form.Item
              label="面板访问密钥"
              name="key"
              rules={[{ required: true, message: "请输入访问密钥" }]}
            >
              <Input.Password
                autoComplete="off"
                placeholder="DASHBOARD_API_KEY"
                autoFocus
              />
            </Form.Item>
            <Button type="primary" htmlType="submit" block loading={loggingIn}>
              进入运行面板
            </Button>
            <p className="fine">
              密钥仅保留在当前页面内存中，刷新后需重新输入。
            </p>
          </Form>
        )}
      </Card>
    </div>
  );
}
