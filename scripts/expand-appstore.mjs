#!/usr/bin/env node
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..')
const APPS_DIR = path.join(ROOT, 'appstore', 'apps')
const ICONS_DIR = path.join(ROOT, 'frontend', 'public', 'app-icons')

const NEW_APPS = [
  ['ollama', 'Ollama', 'AI / 大模型', '本地部署运行开源大语言模型（Llama/Qwen/DeepSeek）。', 'https://ollama.com', '0.6', 'ollama/ollama:0.6', '11434', '11434', '/root/.ollama', '#111827', 'OL', ''],
  ['open-webui', 'Open WebUI', 'AI / 大模型', '类似 ChatGPT 的本地大模型 Web 对话界面，兼容 Ollama 与 OpenAI API。', 'https://openwebui.com', '0.5', 'ghcr.io/open-webui/open-webui:v0.5.20', '3000', '8080', '/app/backend/data', '#0f172a', 'OW', ''],
  ['qdrant', 'Qdrant', 'AI / 大模型', '高性能 Rust 向量搜索引擎，适合 RAG 与语义检索。', 'https://qdrant.tech', '1.13', 'qdrant/qdrant:v1.13.4', '6333', '6333', '/qdrant/storage', '#dc2626', 'QD', ''],
  ['dify-web', 'Dify', 'AI / 大模型', '开源 LLM 应用开发平台与工作流编排器。', 'https://dify.ai', '1.0', 'langgenius/dify-web:1.0.0', '3005', '3000', '/app/data', '#2563eb', 'DF', 'postgresql'],
  ['traefik', 'Traefik', 'Web / 网关', '云原生自动反向代理与 HTTPS 路由器。', 'https://traefik.io', '3.3', 'traefik:v3.3', '8088', '80', '/etc/traefik', '#0891b2', 'TR', ''],
  ['grafana', 'Grafana', '监控 / 可观测', '专业时序监控仪表盘与告警可视化平台。', 'https://grafana.com', '11.5', 'grafana/grafana:11.5.2', '3001', '3000', '/var/lib/grafana', '#ea580c', 'GF', ''],
  ['prometheus', 'Prometheus', '监控 / 可观测', '开源时序数据库与指标采集监控系统。', 'https://prometheus.io', '3.2', 'prom/prometheus:v3.2.1', '9090', '9090', '/prometheus', '#e11d48', 'PM', ''],
  ['loki', 'Loki', '监控 / 可观测', 'Grafana 出品的轻量日志聚合引擎。', 'https://grafana.com/oss/loki', '3.4', 'grafana/loki:3.4.2', '3100', '3100', '/loki', '#d97706', 'LK', ''],
  ['umami', 'Umami', '监控 / 可观测', '轻量隐私友好的自托管网站访问统计分析。', 'https://umami.is', '2.16', 'ghcr.io/umami-software/umami:postgresql-v2.16.0', '3002', '3000', '/app/data', '#18181b', 'UM', 'postgresql'],
  ['plausible', 'Plausible', '监控 / 可观测', '无 Cookie 的开源网站分析平台。', 'https://plausible.io', '2.1', 'ghcr.io/plausible/community-edition:v2.1.4', '8008', '8000', '/var/lib/plausible', '#4f46e5', 'PL', 'postgresql'],
  ['headscale', 'Headscale', '网络 / 穿透', '开源自托管 Tailscale 控制平面服务器。', 'https://headscale.net', '0.25', 'headscale/headscale:0.25.1', '8085', '8080', '/var/lib/headscale', '#334155', 'HS', ''],
  ['wg-easy', 'wg-easy', '网络 / 穿透', '带极简 Web 管理界面与二维码的 WireGuard 容器。', 'https://github.com/wg-easy/wg-easy', '14', 'ghcr.io/wg-easy/wg-easy:14', '51821', '51821', '/etc/wireguard', '#991b1b', 'WG', ''],
  ['rustdesk-server', 'RustDesk Server', '网络 / 穿透', '开源自托管远程桌面中继/ID 服务器（hbbs/hbbr）。', 'https://rustdesk.com', '1.1', 'rustdesk/rustdesk-server:1.1.14', '21116', '21116', '/root', '#0284c7', 'RD', ''],
  ['code-server', 'code-server', '开发 / CI', '在浏览器中运行 VS Code 远程开发环境。', 'https://coder.com', '4.97', 'codercom/code-server:4.97.2', '8444', '8080', '/home/coder/project', '#0ea5e9', 'VS', ''],
  ['jenkins', 'Jenkins', '开发 / CI', '经典的自动化构建与 CI/CD 流水线平台。', 'https://www.jenkins.io', '2.492', 'jenkins/jenkins:2.492.2-lts-alpine', '8086', '8080', '/var/jenkins_home', '#b91c1c', 'JK', ''],
  ['drone', 'Drone CI', '开发 / CI', '容器原生的轻量级持续集成与发布系统。', 'https://www.drone.io', '2.24', 'drone/drone:2.24', '8087', '80', '/data', '#1e293b', 'DR', ''],
  ['gitlab-runner', 'GitLab Runner', '开发 / CI', '用于执行 GitLab CI/CD Job 的官方 Runner 容器。', 'https://docs.gitlab.com/runner', '17.9', 'gitlab/gitlab-runner:v17.9.0', '8093', '8093', '/etc/gitlab-runner', '#ea580c', 'GR', ''],
  ['sonarqube', 'SonarQube', '开发 / CI', '代码质量、静态分析与安全漏洞扫描平台。', 'https://www.sonarsource.com', '25.2', 'sonarqube:25.2.0.102705-community', '9001', '9000', '/opt/sonarqube/data', '#0369a1', 'SQ', 'postgresql'],
  ['filebrowser', 'FileBrowser', '存储 / 网盘', '轻巧单二进制 Web 文件浏览器与分享工具。', 'https://filebrowser.org', '2.32', 'filebrowser/filebrowser:v2.32.0', '8082', '80', '/srv', '#0284c7', 'FB', ''],
  ['copyparty', 'copyparty', '存储 / 网盘', '极致轻量的全功能文件服务器（断点续传/WebDAV/检索）。', 'https://github.com/9001/copyparty', '1.16', 'copyparty/ac:1.16.12', '3923', '3923', '/w', '#16a34a', 'CP', ''],
  ['seafile', 'Seafile', '存储 / 网盘', '高性能开源企业/个人私有云盘与同步服务。', 'https://www.seafile.com', '11.0', 'seafileltd/seafile-mc:11.0-latest', '8083', '80', '/shared', '#f97316', 'SF', 'mysql'],
  ['owncloud', 'ownCloud', '存储 / 网盘', '老牌自托管云存储与协作平台。', 'https://owncloud.com', '10.15', 'owncloud/server:10.15', '8084', '8080', '/mnt/data', '#1e3a8a', 'OC', 'mysql'],
  ['garage', 'Garage', '存储 / 网盘', 'Rust 编写的轻量级 S3 兼容分布式对象存储。', 'https://garagehq.deuxfleurs.fr', '1.0', 'dxflrs/garage:v1.0.1', '3900', '3900', '/var/lib/garage/data', '#78350f', 'GA', ''],
  ['stirling-pdf', 'Stirling-PDF', '效率 / 工具', '本地部署的全能 PDF 合并/拆分/OCR/转换工具箱。', 'https://stirlingpdf.com', '0.43', 'stirlingtools/stirling-pdf:0.43.1', '8089', '8080', '/configs', '#dc2626', 'SP', ''],
  ['it-tools', 'IT-Tools', '效率 / 工具', '面向开发者与运维人员的 80+ 实用在线小工具合集。', 'https://it-tools.tech', '2024.10', 'corentinth/it-tools:2024.10.22-7ca5933', '8090', '80', '/tmp', '#15803d', 'IT', ''],
  ['homepage', 'Homepage', '效率 / 工具', '高度可定制、颜值出众的自托管导航仪表盘。', 'https://gethomepage.dev', '0.10', 'ghcr.io/gethomepage/homepage:v0.10.9', '3003', '3000', '/app/config', '#0f766e', 'HP', ''],
  ['homarr', 'Homarr', '效率 / 工具', '拖拽式家庭实验室与服务状态导航面板。', 'https://homarr.dev', '1.11', 'ghcr.io/homarr-labs/homarr:v1.11.0', '7575', '7575', '/appdata', '#c026d3', 'HM', ''],
  ['wallos', 'Wallos', '效率 / 工具', '开源个人订阅账单与续费周期追踪管理器。', 'https://wallosapp.com', '2.44', 'bellamy/wallos:2.44.1', '8282', '80', '/var/www/html/db', '#2563eb', 'WA', ''],
  ['actual-budget', 'Actual Budget', '效率 / 工具', '本地优先的开源个人记账与预算管理应用。', 'https://actualbudget.org', '25.3', 'actualbudget/actual-server:25.3.1', '5006', '5006', '/data', '#7c3aed', 'AB', ''],
  ['firefly-iii', 'Firefly III', '效率 / 工具', '功能完备的开源个人财务管理系统。', 'https://www.firefly-iii.org', '6.2', 'fireflyiii/core:version-6.2.9', '8091', '8080', '/var/www/html/storage/upload', '#ea580c', 'FF', 'mysql'],
  ['ghost', 'Ghost', '建站 / CMS', '现代化的开源专业博客与会员订阅发布平台。', 'https://ghost.org', '5.110', 'ghost:5.110-alpine', '2368', '2368', '/var/lib/ghost/content', '#18181b', 'GH', 'mysql'],
  ['typecho', 'Typecho', '建站 / CMS', '轻量快速的开源中文博客建站系统。', 'https://typecho.org', '1.2', 'joyqi/typecho:1.2.1-php8.2-apache', '8092', '80', '/app/usr', '#4b5563', 'TC', 'mysql'],
  ['pocketbase', 'PocketBase', '数据库', '单文件开源后端（SQLite + 实时订阅 + 鉴权 + 管理后台）。', 'https://pocketbase.io', '0.25', 'ghcr.io/muchobien/pocketbase:0.25.9', '8094', '8090', '/pb_data', '#0f172a', 'PB', ''],
  ['meilisearch', 'Meilisearch', '数据库', '极速开箱即用的开源全文搜索引擎。', 'https://www.meilisearch.com', '1.13', 'getmeili/meilisearch:v1.13', '7700', '7700', '/meili_data', '#ec4899', 'MS', ''],
  ['rabbitmq', 'RabbitMQ', '数据库', '广泛使用的开源消息队列中间件（含管理面板）。', 'https://www.rabbitmq.com', '4.0', 'rabbitmq:4.0-management-alpine', '15672', '15672', '/var/lib/rabbitmq', '#f97316', 'MQ', ''],
  ['emqx', 'EMQX', '数据库', '大规模分布式 MQTT 物联网消息服务器。', 'https://www.emqx.io', '5.8', 'emqx/emqx:5.8.5', '18083', '18083', '/opt/emqx/data', '#16a34a', 'EQ', ''],
  ['mongodb', 'MongoDB', '数据库', '流行的文档型 NoSQL 数据库引擎。', 'https://www.mongodb.com', '8.0', 'mongo:8.0', '27017', '27017', '/data/db', '#15803d', 'MG', ''],
  ['clickhouse', 'ClickHouse', '数据库', '高性能列式分析型 OLAP 数据库。', 'https://clickhouse.com', '25.2', 'clickhouse/clickhouse-server:25.2-alpine', '8123', '8123', '/var/lib/clickhouse', '#ca8a04', 'CH', ''],
  ['kavita', 'Kavita', '影音 / 下载', '开源自托管电子书与漫画阅读服务器。', 'https://www.kavitareader.com', '0.8', 'jvmilazz0/kavita:0.8.5', '5000', '5000', '/kavita/config', '#059669', 'KV', ''],
  ['audiobookshelf', 'Audiobookshelf', '影音 / 下载', '自托管有声书与播客媒体服务器。', 'https://www.audiobookshelf.org', '2.19', 'ghcr.io/advplyr/audiobookshelf:2.19.5', '13378', '80', '/config', '#7c2d12', 'AU', ''],
]

fs.mkdirSync(APPS_DIR, { recursive: true })
fs.mkdirSync(ICONS_DIR, { recursive: true })

for (const [slug, name, category, desc, homepage, version, image, hostPort, containerPort, vol, color, abbr, requiresDB] of NEW_APPS) {
  const dir = path.join(APPS_DIR, slug)
  fs.mkdirSync(dir, { recursive: true })
  const compose = `services:\n  ${slug}:\n    image: ${image}\n    restart: unless-stopped\n    ports:\n      - "\${APP_PORT:-${hostPort}}:${containerPort}"\n    volumes:\n      - ./data:${vol}\n`
  const appJson = {
    slug,
    name,
    category,
    description: desc,
    icon: `/app-icons/${slug}.svg`,
    homepage,
    tags: [slug, category.split('/')[0].trim().toLowerCase()],
    version,
    fields: [
      { key: 'APP_PORT', label_zh: '访问端口', label_en: 'Web Port', type: 'port', default: hostPort, required: true },
    ],
    backup_paths: ['./data'],
    post_install: '可在网站模块绑定反向代理域名并一键开启 HTTPS。',
    upgrade_strategy: 'recreate',
  }
  if (requiresDB) appJson.requires_db = requiresDB
  fs.writeFileSync(path.join(dir, 'app.json'), JSON.stringify(appJson, null, 2) + '\n')
  fs.writeFileSync(path.join(dir, 'docker-compose.yml'), compose)
  const svgPath = path.join(ICONS_DIR, `${slug}.svg`)
  if (!fs.existsSync(svgPath)) {
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="${color}"/><text x="50%" y="54%" dominant-baseline="middle" text-anchor="middle" fill="#fff" font-family="ui-sans-serif,system-ui,sans-serif" font-size="22" font-weight="700">${abbr}</text></svg>\n`
    fs.writeFileSync(svgPath, svg)
  }
}

// Rebuild index.json & builtin_index.json from appstore/apps/*
const slugs = fs.readdirSync(APPS_DIR).filter((d) => fs.statSync(path.join(APPS_DIR, d)).isDirectory()).sort()
const templates = []
for (const slug of slugs) {
  const metaPath = path.join(APPS_DIR, slug, 'app.json')
  const compPath = path.join(APPS_DIR, slug, 'docker-compose.yml')
  if (!fs.existsSync(metaPath) || !fs.existsSync(compPath)) continue
  const meta = JSON.parse(fs.readFileSync(metaPath, 'utf8'))
  meta.compose_yaml = fs.readFileSync(compPath, 'utf8')
  templates.push(meta)
}
const indexDoc = JSON.stringify({ schema_version: 1, updated_at: new Date().toISOString().slice(0, 10), templates }, null, 2) + '\n'
fs.writeFileSync(path.join(ROOT, 'appstore', 'index.json'), indexDoc)
fs.writeFileSync(path.join(ROOT, 'internal', 'server', 'appstore', 'builtin_index.json'), indexDoc)
console.log(`Synced ${templates.length} app store templates.`)
