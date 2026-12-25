import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ConfigProvider } from "antd";
import zhCN from "antd/locale/zh_CN";
import App from "./App";
import "./style.css";
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: "#13856e",
          colorInfo: "#13856e",
          colorSuccess: "#13856e",
          colorBgLayout: "#f4f6f5",
          colorText: "#173831",
          colorTextSecondary: "#71827c",
          borderRadius: 10,
          fontFamily:
            'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif',
        },
        components: {
          Card: { headerFontSize: 15 },
          Table: { headerBg: "#f7f9f8" },
        },
      }}
    >
      <App />
    </ConfigProvider>
  </StrictMode>,
);
