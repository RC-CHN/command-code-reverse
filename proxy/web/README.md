# Dashboard frontend

React + TypeScript + Vite，组件使用 Ant Design，图表使用 Recharts。
页面按概览、key/额度、模型、请求详情、运行/会话缓存拆分，API 类型集中于 `src/types.ts`。
密钥只在 `Client` 实例内存中使用，不写浏览器存储；只读同源 API，无 CDN。

需要 Node.js 24、npm 和 Go 1.24。

```sh
npm ci
npm run dev
```

另启动代理（`DASHBOARD_ENABLED=true`），访问 `http://localhost:5173/dashboard/`。
Vite 将 `/dashboard/api` 和 `/metrics` 代理到 `127.0.0.1:3050`；需要其他端口时改开发配置。
不要将服务端密钥写进 Vite 环境变量或源码。

```sh
npm run typecheck
npm run lint
npm run format:check
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

浏览器测试启动本地 Go 服务，使用虚拟凭据、关闭遥测、固定 CLI 版本，上游地址指向本地未监听端口；
真实 Go 路由/鉴权/嵌入资源/CSP 与浏览器模拟统计、额度和异常数据配合验证，不发送真实上游请求。
桌面和手机视口都验证图表、筛选、详情、轮询、认证、实例切换与缓存清理。

构建输出至 `../internal/server/dashboard/dist`，先清空旧产物，供 Go embed 嵌入。
**必须先构建前端，再编译/测试 Go**；仓库根的开发说明、`proxy/Makefile`、Docker 和 CI 均按此顺序执行。
源码和 `package-lock.json` 入库；依赖、构建目录、测试报告/截图/trace、Vite 缓存不入库。
运行时只需 Go 二进制，无 Node 服务。组件库运行时样式需要 CSP `style-src 'unsafe-inline'`；脚本仍仅允许同源外部资源，不允许内联脚本或 eval。

带内容哈希的 JS/CSS 在构建完成后预压缩，服务端协商 gzip，并允许浏览器长期缓存；页面和数据 API 始终 no-store。
`go.mod` 只用于划定前端目录边界，避免 npm 依赖中的 Go 示例进入上层 `go test ./...`。
