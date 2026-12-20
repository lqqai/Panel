# 搭建公开只读 Demo 环境

Panel 支持通过 `PANEL_DEMO_MODE=1` 启动严格隔离的公开只读演示环境，用于文档展示、社区体验与截图录制。

- 官方在线演示：[http://94.16.105.240](http://94.16.105.240)（账号 `demo` / 密码 `DemoPanel123!`）

## Docker Compose 一键启动（示例）

```yaml
services:
  panel-demo:
    image: panel-server:latest
    restart: unless-stopped
    ports:
      - "127.0.0.1:18888:18888"
    environment:
      PANEL_DATA_DIR: /opt/panel/data
      PANEL_DEMO_MODE: "1"
      PANEL_DEMO_PASS: "DemoPanel123!"
      PANEL_ALLOW_HTTP: "1"
      PANEL_WEB_HOST: "127.0.0.1"
      PANEL_API_HOST: "127.0.0.1"
    volumes:
      - ./demo-data:/opt/panel/data
```

## 纵深防渗透保护机制

当设置 `PANEL_DEMO_MODE=1` 时，服务端会强制启用以下沙箱边界（见 `internal/server/api/demo_guard.go`）：

1. **专属账号登录**：仅允许 `demo` 只读账号登录，拒绝 `admin` 或其他账号（返回 HTTP `403`）；启动时不生成 `init_admin.txt`，且自动清空 `demo` 的 2FA 防止被恶意锁死。
2. **全局只读守卫**：除 `POST /api/v1/auth/login` 与 `POST /api/v1/auth/logout` 外，拦截全部 `POST` / `PUT` / `PATCH` / `DELETE` 请求（包括改密、2FA、会话管理、命令执行、AI 对话、Webhook 等）。
3. **敏感读与 WebSocket 隔离**：拦截 `/api/v1/files`、`/api/v1/databases/sqlite`、`/api/v1/settings`、`/api/v1/audits`、`/api/v1/journal`、`/api/v1/agent`、`/api/v1/auth/sessions`、`/api/v1/ssh`、`/api/v1/certs`、`/api/v1/backups` 等敏感读取，以及除 `/ws/v1/metrics/live` 外的全部 WebSocket 路径。
4. **默认仅绑定回环**：`PANEL_API_HOST` 在 `PANEL_DEMO_MODE=1` 下默认绑定 `127.0.0.1`，不向公网暴露 Agent Hub `:19999`。
5. **推荐宿主机隔离**：使用非 root 系统用户（如 `paneldemo`）配合 `systemd` 沙箱（`NoNewPrivileges`、`ProtectSystem=strict`、`PrivateTmp`、`CapabilityBoundingSet=`、`MemoryMax=512M`），前置 Nginx 开启 `limit_req` / `limit_conn` 限流并显式拒绝 `/api/v1/agent/` 与非监控 `/ws/`；切勿在生产主控节点开启 `PANEL_DEMO_MODE=1`。

## 自动录制演示截图

安装 Playwright 浏览器后，可运行以下命令截取核心页面 PNG（输出到 `docs/assets/`）：

```bash
cd frontend
CAPTURE_DEMO=1 DEMO_URL=http://94.16.105.240 pnpm exec playwright test e2e/capture-demo.spec.ts
```
