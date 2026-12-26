# Panel iOS App Packaging Scaffold (Capacitor)

该目录为 Panel 移动端提供独立 iOS 原生封装工程骨架，直接复用 `../internal/embedfs/dist` 前端构建产物，并通过 **Bearer Token 会话 + `X-Entrance-Code`** 跨源连接多台 Panel 主控。

## macOS 构建步骤
1. 在仓库根目录构建最新前端产物：
   ```bash
   cd frontend && pnpm build
   ```
2. 进入 `mobile-ios/` 安装依赖并初始化 Xcode 工程：
   ```bash
   cd mobile-ios
   npm install
   npx cap add ios
   npx cap sync ios
   npx cap open ios
   ```
3. 在 Xcode 中配置 Signing & Capabilities（Bundle ID: `ai.lqq.panel`），真机编译安装即可。

## 后端适配说明
- Panel 已放行 `capacitor://localhost` 与 `ionic://localhost` 的 CORS，并支持在「设置 → 通用 / `mobile_cors_origins`」追加自定义来源。
- 携带 `X-Panel-Client: mobile-app` 调用 `/api/v1/auth/login`、`/2fa/verify` 或 Passkey 登录接口时，会同时返回 `session_token`（移动端自动改用 `Authorization: Bearer <token>` 与 WebSocket `?token=`）。
- 若主控开启了安全入口（如 `/panel`），在移动端「切换主控服务器」表单填写入口码即可自动通过 `X-Entrance-Code` 校验。

## 自签证书 & WidgetKit 小组件
- **自签 HTTPS**：若主控使用自签证书，请先在 Panel 一键签发 Let's Encrypt 证书，或在 iPhone「设置 → 通用 → 关于本机 → 证书信任设置」中信任根证书（或在 AppDelegate 中按指纹做 Certificate Pinning）。
- **iOS WidgetKit / 快捷指令接口**：
  `GET /api/v1/mobile/widget-summary`（携带 `Authorization: Bearer <token>`）
  返回字段：
  ```json
  {
    "nodes_total": 4,
    "nodes_online": 4,
    "local_cpu_pct": 12.3,
    "local_mem_pct": 38.5,
    "local_disk_pct": 21.0,
    "alerts_24h": 0,
    "expiring_certs": 1,
    "version": "v1.0.11",
    "updated_at": 1798280000
  }
  ```
