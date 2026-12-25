import { useState } from 'react'
import { Button, Chip, Input, Label } from '@heroui/react'
import { Copy } from 'lucide-react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, Modal } from '../UiPrimitives'
import {
  isK3sVersion,
  preferenceOptions,
  runtimeDisplayName,
  runtimeReasonText,
  swarmStateText,
  toneChipColor,
} from './orchestratorHelpers'
import type { RuntimeEntry, RuntimeInfo, RuntimePreference, Tone } from './orchestratorTypes'

type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1 py-1.5 text-[12.5px]">
      <span className="text-[var(--text-muted)] shrink-0">{label}</span>
      <span className="min-w-0 text-right break-all">{children}</span>
    </div>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 px-3.5 py-3">
      <h3 className="text-[11px] font-medium tracking-wide text-[var(--text-subtle)] mb-1.5">{title}</h3>
      {children}
    </section>
  )
}

function StateChip({ tone, children }: { tone: Tone; children: React.ReactNode }) {
  return (
    <Chip size="sm" variant="soft" color={toneChipColor(tone)} className="px-2">
      {children}
    </Chip>
  )
}

function featureLabels(rt: RuntimeEntry, t: ReturnType<typeof useI18n>['t']): string[] {
  const f = rt.features
  const out: string[] = []
  if (f.containers) out.push(t('容器', 'Containers'))
  if (f.images) out.push(t('镜像', 'Images'))
  if (f.volumes) out.push(t('卷', 'Volumes'))
  if (f.networks) out.push(t('网络', 'Networks'))
  if (f.compose) out.push('Compose')
  if (f.swarm) out.push('Swarm')
  if (f.pods) out.push('Pods')
  if (f.generate_systemd) out.push(t('生成 systemd 单元', 'generate systemd'))
  if (f.quadlet) out.push('Quadlet')
  return out
}

export function RuntimeDetailsModal({
  info,
  isViewer,
  onClose,
  onChanged,
  toast,
  confirm,
}: {
  info: RuntimeInfo
  isViewer: boolean
  onClose: () => void
  onChanged: () => void
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  const [pref, setPref] = useState<RuntimePreference>(info.preference)
  const [saving, setSaving] = useState(false)
  const [k3sVersion, setK3sVersion] = useState('')

  const savePref = async () => {
    setSaving(true)
    try {
      await api('/api/v1/runtime/preference', { method: 'PUT', body: JSON.stringify({ runtime: pref }) })
      toast(t('已保存当前节点的默认运行时', 'Default runtime saved for this node'))
      onChanged()
    } catch {
      // api() already surfaced the error
    } finally {
      setSaving(false)
    }
  }

  const installK3s = () => {
    if (!isK3sVersion(k3sVersion)) {
      toast(t('版本格式应类似 v1.30.4+k3s1', 'Version should look like v1.30.4+k3s1'), true)
      return
    }
    confirm({
      title: t('安装 K3s', 'Install K3s'),
      message: t(
        '将在当前节点下载并执行 K3s 官方安装脚本（国内区域使用 INSTALL_K3S_MIRROR=cn 镜像），并注册 systemd 服务。',
        'Downloads and runs the official K3s install script on this node (INSTALL_K3S_MIRROR=cn in the China region) and registers a systemd service.',
      ),
      confirmText: t('开始安装', 'Install'),
      onConfirm: async () => {
        try {
          await api('/api/v1/k3s/install', { method: 'POST', confirm: true, body: JSON.stringify({ version: k3sVersion.trim() }) })
          toast(t('已提交 K3s 安装任务，可在任务面板查看日志', 'K3s install task started — follow it in the Tasks drawer'))
        } catch {
          // api() already surfaced the error
        }
      },
    })
  }

  const dirty = pref !== info.preference
  const swarmTone: Tone = info.swarm.state === 'active' ? 'ok' : info.swarm.state === 'unavailable' || info.swarm.state === 'unsupported' ? 'muted' : 'warn'
  const k3sTone: Tone = !info.k3s.installed ? 'muted' : info.k3s.reachable ? 'ok' : 'warn'
  const swarmReason = runtimeReasonText(info.swarm.reason_code, t)
  const k3sReason = runtimeReasonText(info.k3s.reason_code, t)

  return (
    <Modal title={t('容器运行时', 'Container Runtime')} onClose={onClose} widthClass="max-w-2xl">
      <div className="space-y-3">
        <Section title={t('当前节点默认运行时', 'Default runtime for this node')}>
          <div className="flex flex-wrap items-end gap-2 pt-1">
            <HeroSelect
              size="sm"
              className="w-56"
              value={pref}
              onChange={(v) => setPref(v as RuntimePreference)}
              options={preferenceOptions(info, t)}
              ariaLabel={t('默认运行时', 'Default runtime')}
            />
            {!isViewer && (
              <Button size="sm" variant="primary" isDisabled={!dirty || saving} onPress={() => void savePref()}>
                {t('保存', 'Save')}
              </Button>
            )}
          </div>
          <p className="text-[11.5px] text-[var(--text-muted)] mt-2 leading-relaxed">
            {t('仅作用于当前所选节点；每个节点各自保存，可单独覆写。', 'Applies to the selected node only; each node stores its own override.')}{' '}
            {t('当前生效：', 'Active: ')}
            <b className="font-medium">{runtimeDisplayName(info.active)}</b>
            {info.fallback && (
              <span className="text-[var(--danger-text)]">
                {' · '}
                {t('所选运行时不可用，已回退', 'preferred runtime unavailable, fell back')}
              </span>
            )}
          </p>
        </Section>

        {info.runtimes.map((rt) => {
          const feats = featureLabels(rt, t)
          return (
            <Section key={rt.name} title={runtimeDisplayName(rt.name)}>
              <Row label={t('状态', 'Status')}>
                <StateChip tone={rt.available ? 'ok' : rt.installed ? 'warn' : 'muted'}>
                  {rt.available ? t('可用', 'Available') : rt.installed ? t('已安装，未就绪', 'Installed, not ready') : t('未检测到', 'Not detected')}
                </StateChip>
              </Row>
              {rt.version && <Row label={t('版本', 'Version')}><span className="mono tabular-nums">{rt.version}{rt.api_version ? ` · API ${rt.api_version}` : ''}</span></Row>}
              {rt.socket && <Row label="Socket"><span className="mono">{rt.socket}</span></Row>}
              {rt.available && rt.name === 'podman' && (
                <Row label={t('模式', 'Mode')}>{rt.rootless ? 'rootless' : 'rootful'}</Row>
              )}
              {rt.compose && <Row label="Compose"><span className="mono">{rt.compose}</span></Row>}
              {rt.reason_code && !rt.available && <Row label={t('原因', 'Reason')}>{runtimeReasonText(rt.reason_code, t) || rt.reason_code}</Row>}
              {feats.length > 0 && (
                <div className="flex flex-wrap gap-1.5 pt-2">
                  {feats.map((f) => (
                    <Chip key={f} size="sm" variant="soft" className="text-[10.5px] px-1.5">{f}</Chip>
                  ))}
                </div>
              )}
              {rt.name === 'podman' && rt.available && !rt.features.pods && (
                <p className="text-[11.5px] text-[var(--text-muted)] pt-2">{t('未找到 podman 命令行：Pod、systemd 生成与 Quadlet 不可用。', 'podman CLI not found: Pods, systemd generation and Quadlet are unavailable.')}</p>
              )}
            </Section>
          )
        })}

        <Section title="Docker Swarm">
          <Row label={t('状态', 'Status')}>
            <StateChip tone={swarmTone}>{swarmStateText(info.swarm.state, t)}</StateChip>
          </Row>
          {info.swarm.state === 'active' && (
            <>
              <Row label={t('角色', 'Role')}>{info.swarm.is_manager ? 'manager' : 'worker'}</Row>
              <Row label={t('节点', 'Nodes')}><span className="tabular-nums">{info.swarm.nodes} / {info.swarm.managers} manager</span></Row>
              {info.swarm.node_addr && <Row label={t('地址', 'Address')}><span className="mono">{info.swarm.node_addr}</span></Row>}
            </>
          )}
          {swarmReason && info.swarm.state !== 'active' && <p className="text-[11.5px] text-[var(--text-muted)] pt-1">{swarmReason}</p>}
          {info.swarm.error && <p className="text-[11.5px] text-[var(--danger-text)] pt-1 break-words">{info.swarm.error}</p>}
          {info.swarm.state === 'inactive' && info.swarm.hints && info.swarm.hints.length > 0 && (
            <div className="pt-2 space-y-1.5">
              <p className="text-[11.5px] text-[var(--text-muted)]">
                {t('面板不会自动创建或加入集群，如需启用请在节点终端自行执行：', 'The panel never inits or joins a swarm for you. Run on the node if needed:')}
              </p>
              {info.swarm.hints.map((cmd) => (
                <div key={cmd} className="flex items-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] px-2.5 py-1.5">
                  <code className="mono text-[11.5px] flex-1 min-w-0 break-all">{cmd}</code>
                  <Button size="sm" variant="outline" isIconOnly aria-label={t('复制', 'Copy')} onPress={() => void copyText(cmd)}>
                    <Copy className="w-3 h-3" />
                  </Button>
                </div>
              ))}
            </div>
          )}
        </Section>

        <Section title="K3s">
          <Row label={t('状态', 'Status')}>
            <StateChip tone={k3sTone}>
              {!info.k3s.supported ? t('不支持', 'Unsupported') : !info.k3s.installed ? t('未安装', 'Not installed') : info.k3s.reachable ? t('运行中', 'Ready') : t('已安装，API 未就绪', 'Installed, API not ready')}
            </StateChip>
          </Row>
          {info.k3s.version && <Row label={t('版本', 'Version')}><span className="mono">{info.k3s.version}</span></Row>}
          {info.k3s.installed && info.k3s.role && <Row label={t('角色', 'Role')}>{info.k3s.role}</Row>}
          {info.k3s.cli && <Row label="CLI"><span className="mono">{info.k3s.cli}</span></Row>}
          {info.k3s.service_state && <Row label="systemd"><span className="mono">{info.k3s.service_state}</span></Row>}
          {k3sReason && info.k3s.installed && <p className="text-[11.5px] text-[var(--text-muted)] pt-1">{k3sReason}</p>}
          {!info.k3s.supported && <p className="text-[11.5px] text-[var(--text-muted)] pt-1">{t('K3s 仅支持 Linux 节点。', 'K3s is supported on Linux nodes only.')}</p>}
          {info.k3s.supported && !info.k3s.installed && !isViewer && (
            <div className="flex flex-wrap items-end gap-2 pt-2">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('版本（可选）', 'Version (optional)')}</Label>
                <Input className="mono h-8 w-48" placeholder="v1.30.4+k3s1" value={k3sVersion} onChange={(e) => setK3sVersion(e.target.value)} />
              </div>
              <Button size="sm" variant="primary" onPress={installK3s}>
                {t('一键安装 K3s', 'Install K3s')}
              </Button>
            </div>
          )}
        </Section>
      </div>
    </Modal>
  )
}
