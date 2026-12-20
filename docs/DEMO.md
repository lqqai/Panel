# 搭建公开只读 Demo 环境

Panel 支持通过内置的只读 `viewer` 角色快速搭建公开演示环境，用于文档展示、社区体验与截图录制。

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
    volumes:
      - ./demo-data:/opt/panel/data
```

## 安全说明

1. `PANEL_DEMO_MODE=1` 仅自动创建/重置 `demo` 账号为只读 `viewer` 角色，不会暴露管理员凭据。
2. 登录页会调用 `GET /api/v1/public/demo-info` 并显示「一键填入只读演示账号」按钮。
3. 切勿在生产主控节点开启 `PANEL_DEMO_MODE=1`。
4. 建议通过反向代理暴露演示站，并定期清理或重建容器数据目录。

## 自动录制演示截图

安装 Playwright 浏览器后，可运行以下命令自动截取核心页面 PNG（输出到 `frontend/test-results/`）：

```bash
cd frontend
pnpm exec playwright test e2e/capture-demo.spec.ts
```
