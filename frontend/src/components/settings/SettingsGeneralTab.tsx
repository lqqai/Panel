import { Button, Card, Input, Label } from '@heroui/react'
import { Moon, Sun } from 'lucide-react'
import { AccentPreset } from '../../lib/accentTheme'
import { Lang, useI18n } from '../../lib/i18n'
import { LOCALE_LABELS } from '../../lib/locales/messages'
import { navigateTo } from '../../lib/nav'
import { useUiMode } from '../../lib/uiMode'
import { HeroCheckbox, HeroSelect, StatusDot } from '../UiPrimitives'
import { AccentColorPicker } from './AccentColorPicker'

export function SettingsGeneralTab({
  settings,
  setSettings,
  saveSettings,
  syncDockerMirrors,
  setSyncDockerMirrors,
  skin,
  onToggleSkin,
  accent = 'mono',
  customAccent = '#2563eb',
  onChangeAccent,
}: {
  settings: Record<string, string>
  setSettings: (next: Record<string, string>) => void
  saveSettings: (patch: Record<string, string>) => Promise<void>
  syncDockerMirrors: boolean
  setSyncDockerMirrors: (v: boolean) => void
  skin: 'white' | 'black'
  onToggleSkin?: (s: 'white' | 'black') => void
  accent?: AccentPreset
  customAccent?: string
  onChangeAccent?: (preset: AccentPreset, customHex?: string) => void
}) {
  const { lang, setLang, t } = useI18n()
  const { isSimple, setMode } = useUiMode()
  const isCN = settings.network_region === 'cn'

  const langOptions = (['zh', 'zh-TW', 'en', 'ja'] as Lang[]).map((code) => ({
    value: code,
    label: LOCALE_LABELS[code],
  }))

  return (
    <div className="w-full space-y-4 pb-6">
      {/* Appearance, Language & Mode Preferences */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3 shadow-xs">
        <div className="font-semibold text-[13px]">{t('外观与语言偏好', 'Appearance & Language')}</div>
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-3">
            <div className="min-w-0">
              <div className="text-[13px] font-medium">{t('外观主题', 'Theme')}</div>
              <div className="text-[11px] text-[var(--text-muted)] truncate">{t('浅白 / 深黑界面皮肤', 'Light / Dark skin')}</div>
            </div>
            <div className="inline-flex items-center p-0.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] shrink-0">
              <button
                type="button"
                onClick={() => onToggleSkin?.('white')}
                className={`h-7 px-2.5 rounded-lg text-[12px] font-medium inline-flex items-center gap-1 cursor-pointer transition-colors ${
                  skin === 'white' ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                }`}
              >
                <Sun className="w-3.5 h-3.5" />
                <span>{t('浅白', 'Light')}</span>
              </button>
              <button
                type="button"
                onClick={() => onToggleSkin?.('black')}
                className={`h-7 px-2.5 rounded-lg text-[12px] font-medium inline-flex items-center gap-1 cursor-pointer transition-colors ${
                  skin === 'black' ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                }`}
              >
                <Moon className="w-3.5 h-3.5" />
                <span>{t('深黑', 'Dark')}</span>
              </button>
            </div>
          </div>

          <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-3">
            <div className="min-w-0">
              <div className="text-[13px] font-medium">{t('界面语言', 'Language')}</div>
              <div className="text-[11px] text-[var(--text-muted)] truncate">{t('立即生效并记住选择', 'Persists in browser')}</div>
            </div>
            <div className="w-32 shrink-0">
              <HeroSelect size="sm" value={lang} onChange={(v) => setLang(v as Lang)} options={langOptions} />
            </div>
          </div>

          <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-3">
            <div className="min-w-0">
              <div className="text-[13px] font-medium">{t('交互模式', 'Interface Mode')}</div>
              <div className="text-[11px] text-[var(--text-muted)] truncate">
                {t('小白精简 / 极客全量', 'Simple / Geek view')}
              </div>
            </div>
            <div className="inline-flex items-center p-0.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] shrink-0">
              <button
                type="button"
                onClick={() => setMode('simple')}
                className={`h-7 px-2.5 rounded-lg text-[12px] font-medium cursor-pointer transition-colors ${
                  isSimple ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                }`}
              >
                {t('小白', 'Simple')}
              </button>
              <button
                type="button"
                onClick={() => setMode('geek')}
                className={`h-7 px-2.5 rounded-lg text-[12px] font-medium cursor-pointer transition-colors ${
                  !isSimple ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                }`}
              >
                {t('极客', 'Geek')}
              </button>
            </div>
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 py-3">
          <div className="min-w-0">
            <div className="text-[13px] font-medium">{t('主题色', 'Accent Color')}</div>
            <div className="text-[11px] text-[var(--text-muted)]">{t('默认经典黑白，支持预设或自定义配色', 'Monochrome by default; choose a preset or custom color')}</div>
          </div>
          <AccentColorPicker skin={skin} accent={accent} customAccent={customAccent} onChange={onChangeAccent} />
        </div>
      </Card>

      {/* Network Mirrors & Outbound Proxy */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-4 shadow-xs">
          <div>
            <div className="font-semibold text-[13px]">{t('上游网络镜像区域', 'Network Mirror Region')}</div>
            <div className="text-[12px] text-[var(--text-muted)] mt-1">
              {t(
                '切换后 Docker Hub、npm、PyPI 与 Go 安装器将自动使用对应加速源。',
                'Automatically switches Docker Hub, npm, PyPI, and Go mirrors for installers.',
              )}
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <Card
              onClick={() => void saveSettings({ network_region: 'global', sync_docker_mirrors: syncDockerMirrors ? 'true' : 'false' })}
              className={`p-3.5 text-left cursor-pointer border rounded-xl shadow-none transition-colors ${
                !isCN ? 'border-[var(--text)] bg-[var(--surface-2)]' : 'border-[var(--border)] bg-[var(--bg-elevated)]'
              }`}
            >
              <div className="font-semibold text-[13px] flex items-center justify-between gap-2">
                <span>{t('国外直连', 'Global Direct')}</span>
                <StatusDot ok={!isCN} />
              </div>
              <div className="mono text-[11px] text-[var(--text-muted)] mt-1">
                Docker Official · npmjs · PyPI · proxy.golang.org
              </div>
            </Card>
            <Card
              onClick={() => void saveSettings({ network_region: 'cn', sync_docker_mirrors: syncDockerMirrors ? 'true' : 'false' })}
              className={`p-3.5 text-left cursor-pointer border rounded-xl shadow-none transition-colors ${
                isCN ? 'border-[var(--text)] bg-[var(--surface-2)]' : 'border-[var(--border)] bg-[var(--bg-elevated)]'
              }`}
            >
              <div className="font-semibold text-[13px] flex items-center justify-between gap-2">
                <span>{t('国内加速', 'China Mirrors')}</span>
                <StatusDot ok={isCN} />
              </div>
              <div className="mono text-[11px] text-[var(--text-muted)] mt-1">
                npmmirror · Tsinghua PyPI · goproxy.cn · docker.1ms.run
              </div>
            </Card>
          </div>
          <HeroCheckbox
            checked={syncDockerMirrors}
            onChange={setSyncDockerMirrors}
            label={t('切换时同步写入 Docker daemon 镜像加速 (会覆盖自定义列表)', 'Sync Docker daemon mirrors on region switch')}
          />
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-4 shadow-xs">
          <div className="space-y-2">
            <Label className="block font-semibold text-[13px]">{t('出站 HTTP / SOCKS5 代理', 'Outbound HTTP / SOCKS5 Proxy')}</Label>
            <div className="text-[11.5px] text-[var(--text-muted)]">
              {t('用于 Telegram / OpenAI / OSV 等外部请求，留空则直连。', 'Used for Telegram, OpenAI, and OSV requests. Leave blank for direct access.')}
            </div>
            <div className="flex flex-col sm:flex-row gap-2">
              <Input
                className="mono h-8 w-full flex-1"
                placeholder={t('socks5://10.66.0.1:1080 或 http://127.0.0.1:7890', 'socks5://10.66.0.1:1080 or http://127.0.0.1:7890')}
                value={settings.outbound_proxy || ''}
                onChange={(e) => setSettings({ ...settings, outbound_proxy: e.target.value })}
              />
              <Button size="sm" variant="primary" className="shrink-0" onPress={() => void saveSettings({ outbound_proxy: settings.outbound_proxy || '' })}>
                {t('保存代理', 'Save Proxy')}
              </Button>
            </div>
          </div>

          <div className="border-t border-[var(--border)] pt-3.5 space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-semibold text-[12px]">{t('当前生效上游源', 'Active Upstreams')}</span>
              <Button size="sm" variant="outline" onPress={() => navigateTo('containers', undefined, { openDockerRegistries: true })}>
                {t('Docker 仓库与加速 →', 'Registries & Mirrors →')}
              </Button>
            </div>
            <div className="table-wrap border border-[var(--border)] rounded-xl overflow-hidden">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>{t('组件', 'Component')}</th>
                    <th>{t('当前上游', 'Upstream')}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td className="mono font-medium">Docker</td>
                    <td className="mono text-[var(--text-muted)]">{isCN ? 'https://docker.1ms.run' : 'https://registry-1.docker.io'}</td>
                  </tr>
                  <tr>
                    <td className="mono font-medium">npm</td>
                    <td className="mono text-[var(--text-muted)]">{isCN ? 'https://registry.npmmirror.com' : 'https://registry.npmjs.org'}</td>
                  </tr>
                  <tr>
                    <td className="mono font-medium">PyPI</td>
                    <td className="mono text-[var(--text-muted)]">{isCN ? 'https://pypi.tuna.tsinghua.edu.cn/simple' : 'https://pypi.org/simple'}</td>
                  </tr>
                  <tr>
                    <td className="mono font-medium">Go</td>
                    <td className="mono text-[var(--text-muted)]">{isCN ? 'https://goproxy.cn,direct' : 'https://proxy.golang.org,direct'}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </Card>
      </div>

      {/* Data Retention Policy (moved from Security Entrance) */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-4 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="font-semibold text-[13px]">{t('数据保留与提醒周期', 'Data Retention & Expiry Alerts')}</div>
            <div className="text-[12px] text-[var(--text-muted)] mt-0.5">
              {t('控制监控指标、审计日志、拨测历史的自动清理天数及节点到期预警提前量。', 'Controls automatic pruning windows for metrics, audits, monitors, and node expiry alerts.')}
            </div>
          </div>
          <Button
            size="sm"
            variant="primary"
            onPress={() =>
              void saveSettings({
                metrics_retention_days: settings.metrics_retention_days || '7',
                audit_retention_days: settings.audit_retention_days || '90',
                monitor_retention_days: settings.monitor_retention_days || '30',
                alert_node_expire_days: settings.alert_node_expire_days || '7',
              })
            }
          >
            {t('保存保留策略', 'Save Retention')}
          </Button>
        </div>
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('指标保留 (天)', 'Metrics (days)')}</Label>
            <Input
              type="number"
              min={1}
              max={3650}
              className="mono h-8 w-full"
              value={settings.metrics_retention_days || '7'}
              onChange={(e) => setSettings({ ...settings, metrics_retention_days: e.target.value })}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('审计保留 (天)', 'Audits (days)')}</Label>
            <Input
              type="number"
              min={1}
              max={3650}
              className="mono h-8 w-full"
              value={settings.audit_retention_days || '90'}
              onChange={(e) => setSettings({ ...settings, audit_retention_days: e.target.value })}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('拨测历史 (天)', 'Monitors (days)')}</Label>
            <Input
              type="number"
              min={1}
              max={3650}
              className="mono h-8 w-full"
              value={settings.monitor_retention_days || '30'}
              onChange={(e) => setSettings({ ...settings, monitor_retention_days: e.target.value })}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('节点到期提醒 (天)', 'Expiry Warn (d)')}</Label>
            <Input
              type="number"
              min={1}
              max={365}
              className="mono h-8 w-full"
              value={settings.alert_node_expire_days || '7'}
              onChange={(e) => setSettings({ ...settings, alert_node_expire_days: e.target.value })}
            />
          </div>
        </div>
      </Card>
    </div>
  )
}
