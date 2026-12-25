import { useCallback, useEffect } from "react";
import {
  Alert,
  Badge,
  Button,
  Card,
  Segmented,
  Skeleton,
  Space,
  Tag,
} from "antd";
import {
  ApiOutlined,
  BarChartOutlined,
  DashboardOutlined,
  DatabaseOutlined,
  LogoutOutlined,
  PauseOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  UnorderedListOutlined,
} from "@ant-design/icons";
import type { Session } from "./App";
import { date } from "./format";
import { useConsole } from "./hooks/useConsole";
import { Overview } from "./components/Overview";
import { Keys } from "./components/Keys";
import { Models } from "./components/Models";
import { Requests } from "./components/Requests";
import { Runtime } from "./components/Runtime";
const navigation = [
  { id: "overview", label: "运行概览", icon: <DashboardOutlined /> },
  { id: "keys", label: "Key 与路由", icon: <ApiOutlined /> },
  { id: "models", label: "模型消耗", icon: <BarChartOutlined /> },
  { id: "requests", label: "最近请求", icon: <UnorderedListOutlined /> },
  { id: "runtime", label: "实例状态", icon: <DatabaseOutlined /> },
];
export default function Console({
  session,
  onLogout,
}: {
  session: Session;
  onLogout: (error?: string) => void;
}) {
  const unauthorized = useCallback(
    () => onLogout("访问密钥无效，请重新登录。"),
    [onLogout],
  );
  const c = useConsole(session.client, session.initial, unauthorized);
  const d = c.data,
    ready = d.endpoint === c.endpoint;
  useEffect(() => () => session.client.abort(), [session.client]);
  return (
    <div className="console-shell">
      <aside className="sidebar">
        <a className="brand" href="#overview">
          <b>
            C<span>↗</span>
          </b>
          <span>
            Command Code<small>PROXY CONSOLE</small>
          </span>
        </a>
        <p className="nav-label">工作空间</p>
        <nav>
          {navigation.map((n) => (
            <a key={n.id} href={`#${n.id}`}>
              {n.icon}
              <span>{n.label}</span>
            </a>
          ))}
        </nav>
        <div className="sidebar-footer">
          <Badge
            status="success"
            text={<span className="sidebar-status">仅内存 · 无请求体留存</span>}
          />
          <p>
            {d.version || "dev"} · {d.instanceId.slice(0, 8)}
          </p>
          {session.protected && (
            <Button
              type="text"
              icon={<LogoutOutlined />}
              onClick={() => onLogout()}
            >
              退出面板
            </Button>
          )}
        </div>
      </aside>
      <main>
        <header className="topbar">
          <span className="breadcrumb">
            工作空间 <b>/</b> 实时统计
          </span>
          <Space wrap>
            <Badge
              status={c.error ? "error" : c.paused ? "warning" : "success"}
              text={
                c.error
                  ? "连接中断"
                  : c.paused
                    ? "已暂停"
                    : `更新于 ${new Date(d.now).toLocaleTimeString("zh-CN", { hour12: false })}`
              }
            />
            <Button
              aria-label="手动刷新"
              icon={<ReloadOutlined />}
              loading={c.loading}
              onClick={c.refresh}
            />
            <Button
              icon={c.paused ? <PlayCircleOutlined /> : <PauseOutlined />}
              onClick={() => c.setPaused(!c.paused)}
            >
              {c.paused ? "继续刷新" : "暂停刷新"}
            </Button>
            {session.protected && (
              <Button
                className="mobile-logout"
                aria-label="退出面板"
                icon={<LogoutOutlined />}
                onClick={() => onLogout()}
              />
            )}
          </Space>
        </header>
        <nav className="mobile-nav" aria-label="面板导航">
          {navigation.map((n) => (
            <a key={n.id} href={`#${n.id}`}>
              {n.icon}
              {n.label}
            </a>
          ))}
        </nav>
        {c.error && (
          <Alert
            type="error"
            showIcon
            title={c.error}
            description="显示上次成功获取的数据，将自动重试。"
          />
        )}
        {c.notice && <Alert type="info" showIcon title={c.notice} />}
        <div className="page-heading">
          <div>
            <div className="eyebrow">LIVE OBSERVABILITY</div>
            <h1>
              运行概览 <Tag color="green">LIVE</Tag>
            </h1>
            <p className="muted">
              本实例启动于 {date(d.startedAt)} · 重启后清零
            </p>
          </div>
          <Segmented
            aria-label="推理接口"
            options={[
              { label: "LLM", value: "llm" },
              { label: "Jev", value: "jev" },
            ]}
            value={c.endpoint}
            onChange={c.setEndpoint}
          />
        </div>
        {ready ? (
          <>
            <Overview data={d} samples={c.samples} />
            <Keys
              key={`keys-${d.instanceId}`}
              data={d}
              client={session.client}
              onUnauthorized={unauthorized}
            />
            <Models data={d} />
            <Requests key={`requests-${d.instanceId}-${d.endpoint}`} data={d} />
            <Runtime data={d} />
          </>
        ) : (
          <Card>
            <Skeleton active paragraph={{ rows: 8 }} />
          </Card>
        )}
        <footer>
          <span>Command Code Proxy</span>
          <span>每 5 秒刷新 · 页面隐藏时暂停 · 仅当前实例</span>
        </footer>
      </main>
    </div>
  );
}
