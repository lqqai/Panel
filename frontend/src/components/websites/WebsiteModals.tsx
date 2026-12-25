import { useEffect, useRef } from 'react'
import { Button, Input, Label, TextArea } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { CodeEditor } from '../CodeEditor'
import {
  ConfirmDialog,
  HeroCheckbox,
  HeroSelect,
  HeroSwitch,
  HeroTabs,
  Modal,
} from '../UiPrimitives'
import { DNS_PROVIDER_OPTIONS, getDNSCredentialTemplate } from './dnsTemplates'
import { prepareSiteProtectionSave } from '../waf/wafApi'
import { SiteIPListHint } from '../waf/SiteIPListHint'
import { SiteProtectionSection } from '../waf/SiteProtectionSection'
import type { WAFSiteConfig } from '../waf/wafTypes'

export interface WebsiteModalsProps {
  t: ReturnType<typeof useI18n>['t']
  toast: (m: string, err?: boolean) => void
  onReload: () => void
  certs: { id: string; primary_domain: string; source: string }[]
  nodes: { id: string; name: string }[]
  dnsAccounts: { id: string; name: string; provider: string }[]
  confSite: { id: string; name: string } | null
  setConfSite: (v: null) => void
  confPath: string
  confExtraPath: string
  confIncludeDir: string
  confTab: 'main' | 'extra'
  setConfTab: (v: 'main' | 'extra') => void
  confText: string
  setConfText: (v: string) => void
  confExtraText: string
  setConfExtraText: (v: string) => void
  snapsList: { id: string; content: string; created_at: number; created_by: string }[] | null
  setSnapsList: (v: { id: string; content: string; created_at: number; created_by: string }[] | null) => void
  sslSite: { id: string; name: string; conf_customized?: boolean } | null
  setSslSite: (v: null) => void
  sslCertId: string
  setSslCertId: (v: string) => void
  sslHTTPS: boolean
  setSslHTTPS: (v: boolean) => void
  sslForce: boolean
  setSslForce: (v: boolean) => void
  acmeModal: boolean
  setAcmeModal: (v: boolean) => void
  aDomains: string
  setADomains: (v: string) => void
  aChalType: 'http-01' | 'dns-01'
  setAChalType: (v: 'http-01' | 'dns-01') => void
  aNodeId: string
  setANodeId: (v: string) => void
  aDnsId: string
  setADnsId: (v: string) => void
  aEmail: string
  setAEmail: (v: string) => void
  aAutoRenew: boolean
  setAAutoRenew: (v: boolean) => void
  certModal: boolean
  setCertModal: (v: boolean) => void
  cDomain: string
  setCDomain: (v: string) => void
  cCertPEM: string
  setCCertPEM: (v: string) => void
  cKeyPEM: string
  setCKeyPEM: (v: string) => void
  dnsModal: boolean
  setDnsModal: (v: boolean) => void
  dName: string
  setDName: (v: string) => void
  dProvider: string
  setDProvider: (v: string) => void
  dCreds: string
  setDCreds: (v: string) => void
  delSite: { id: string; name: string } | null
  setDelSite: (v: null) => void
  uninstallEngineConfirm: boolean
  setUninstallEngineConfirm: (v: boolean) => void
  setInstalling: (v: boolean) => void
  secSite: { id: string; name: string; conf_customized?: boolean } | null
  setSecSite: (v: null) => void
  secCfg: {
    basic_auth_enabled: boolean
    basic_auth_user: string
    basic_auth_pass: string
    basic_auth_has_pass?: boolean
    ip_mode: 'off' | 'allow' | 'deny'
    ip_list: string[]
    redirect_enabled: boolean
    redirect_target: string
    redirect_code: number
    redirect_keep_uri: boolean
    hotlink_enabled: boolean
    hotlink_domains: string[]
    cache_enabled: boolean
    waf?: WAFSiteConfig
  }
  setSecCfg: (v: WebsiteModalsProps['secCfg']) => void
  secIPsText: string
  setSecIPsText: (v: string) => void
  secHotText: string
  setSecHotText: (v: string) => void
  recModal: boolean
  setRecModal: (v: boolean) => void
  selDnsId: string
  selDomain: string
  recType: string
  setRecType: (v: string) => void
  recName: string
  setRecName: (v: string) => void
  recVal: string
  setRecVal: (v: string) => void
  recTTL: string
  setRecTTL: (v: string) => void
  recProxied: boolean
  setRecProxied: (v: boolean) => void
  onReloadDnsRecords: (dnsId: string, domain: string) => Promise<void>
}

export function WebsiteModals(p: WebsiteModalsProps) {
  const { t, toast, onReload } = p
  const wafOrig = useRef<WAFSiteConfig | undefined>(undefined)
  useEffect(() => {
    wafOrig.current = p.secCfg.waf
    // snapshot the loaded waf config whenever a different site's security modal opens
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.secSite?.id])
  return (
    <>
      {p.confSite && (
        <Modal title={`${t('站点配置', 'Site Config')} · ${p.confSite.name} (${p.confPath})`} onClose={() => p.setConfSite(null)} widthClass="max-w-4xl">
          <div className="space-y-3">
            <div className="flex flex-wrap justify-between items-center gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <HeroTabs
                  variant="secondary"
                  value={p.confTab}
                  onChange={(k) => p.setConfTab(k as 'main' | 'extra')}
                  items={[
                    { key: 'main', label: t('主子配置 (.conf)', 'Main Sub-Config (.conf)') },
                    { key: 'extra', label: t('附加子配置 (.extra.conf)', 'Extra Sub-Config (.extra.conf)') },
                  ]}
                />
                <Button
                  size="sm"
                  variant="outline"
                  onPress={async () => {
                    const targetP = p.confTab === 'extra' ? p.confExtraPath : p.confPath
                    const snaps = await api<{ id: string; content: string; created_at: number; created_by: string }[]>(
                      `/api/v1/snapshots?path=${encodeURIComponent(targetP)}`,
                    )
                    p.setSnapsList(snaps || [])
                  }}
                >
                  {t('历史快照 (5)', 'Snapshots (5)')}
                </Button>
              </div>
              <span className="text-[11px] text-[var(--text-muted)]">
                {p.confTab === 'extra'
                  ? t('通过 include 引入，重签证书或改防护不会覆盖此子配置', 'Included inside server {}; preserved across SSL/security updates')
                  : t('保存前自动校验 nginx -t，报错自动回滚', 'Auto runs nginx -t before saving; rolls back on error')}
              </span>
            </div>
            {p.confIncludeDir && (
              <div className="mono text-[10px] text-[var(--text-subtle)]">
                {p.confTab === 'extra' ? `${p.confExtraPath} ← include` : `${p.confPath} ← ${p.confIncludeDir}`}
              </div>
            )}
            {p.confTab === 'main' ? (
              <CodeEditor
                ariaLabel="Nginx Main Config"
                language="nginx"
                value={p.confText}
                onChange={p.setConfText}
                minHeightClass="min-h-[360px]"
                maxHeightClass="max-h-[54vh]"
              />
            ) : (
              <CodeEditor
                ariaLabel="Nginx Extra Config"
                language="nginx"
                value={p.confExtraText}
                onChange={p.setConfExtraText}
                placeholder="# 写入 location / custom 指令，并在主子配置中通过 include 引入"
                minHeightClass="min-h-[360px]"
                maxHeightClass="max-h-[54vh]"
              />
            )}
            {p.snapsList && (
              <div className="panel-surface p-2.5 space-y-1.5 max-h-40 overflow-y-auto">
                {p.snapsList.length === 0 && <div className="text-[11px] text-[var(--text-subtle)]">{t('暂无历史快照', 'No snapshots')}</div>}
                {p.snapsList.map((sp) => (
                  <div key={sp.id} className="flex items-center justify-between mono text-[11px]">
                    <span>{fmtTime(sp.created_at)} · {sp.created_by}</span>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={() => {
                        if (p.confTab === 'extra') p.setConfExtraText(sp.content)
                        else p.setConfText(sp.content)
                        p.setSnapsList(null)
                        toast(t('已载入快照内容，点击保存应用', 'Snapshot loaded; click Save to apply'))
                      }}
                    >
                      {t('载入', 'Load')}
                    </Button>
                  </div>
                ))}
              </div>
            )}
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setConfSite(null)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api(`/api/v1/websites/${p.confSite!.id}/conf`, {
                    method: 'PUT',
                    body: JSON.stringify({ content: p.confText, extra_content: p.confExtraText }),
                  })
                  toast(t('站点配置已通过校验并重载', 'Config validated and reloaded'))
                  p.setConfSite(null)
                  onReload()
                }}
              >
                {t('校验并保存重载', 'Validate & Reload')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.sslSite && (
        <Modal title={`${t('SSL 证书绑定', 'Bind SSL Cert')} · ${p.sslSite.name}`} onClose={() => p.setSslSite(null)} widthClass="max-w-md">
          <div className="space-y-3">
            {p.sslSite.conf_customized && (
              <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-[11px]">
                {t('该站点主 .conf 已被手动修改，保存将重新渲染主配置（自动留存最近 5 版快照）。', 'This main .conf was manually edited. Saving re-renders it (with snapshot backup).')}
              </div>
            )}
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('选择已申请/上传的证书', 'Select Certificate')}</Label>
              <HeroSelect
                value={p.sslCertId || '__none__'}
                onChange={(v) => p.setSslCertId(v === '__none__' ? '' : v)}
                options={[
                  { value: '__none__', label: t('-- 停用 HTTPS --', '-- Disable HTTPS --') },
                  ...p.certs.map((c) => ({ value: c.id, label: `${c.primary_domain} (${c.source})` })),
                ]}
              />
            </div>
            <HeroCheckbox checked={p.sslHTTPS} onChange={p.setSslHTTPS} label={t('启用 HTTPS 监听 (443 SSL + HTTP/2)', 'Enable HTTPS (443 SSL + HTTP/2)')} />
            <HeroCheckbox checked={p.sslForce} onChange={p.setSslForce} label={t('强制 HTTPS (HTTP 301 重定向)', 'Force HTTPS (HTTP 301 redirect)')} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setSslSite(null)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api(`/api/v1/websites/${p.sslSite!.id}/ssl`, {
                    method: 'POST',
                    body: JSON.stringify({ cert_id: p.sslCertId, https_enabled: p.sslHTTPS, force_https: p.sslForce }),
                  })
                  toast(t('站点 HTTPS 证书配置已应用', 'SSL configuration applied'))
                  p.setSslSite(null)
                  onReload()
                }}
              >
                {t('应用配置', 'Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.acmeModal && (
        <Modal title={t("ACME 自动申请 Let's Encrypt 证书", "Issue Let's Encrypt Certificate (ACME)")} onClose={() => p.setAcmeModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('域名列表 (逗号分隔，支持泛域名需选 DNS-01)', 'Domains (comma-separated; DNS-01 required for wildcards)')}</Label>
              <Input className="mono h-8 w-full" placeholder="example.com, *.example.com" value={p.aDomains} onChange={(e) => p.setADomains(e.target.value)} />
            </div>
            <HeroTabs
              value={p.aChalType}
              onChange={(k) => p.setAChalType(k as 'http-01' | 'dns-01')}
              items={[
                { key: 'http-01', label: t('HTTP-01 (Web 根目录)', 'HTTP-01 (Webroot)') },
                { key: 'dns-01', label: t('DNS-01 (API 验证)', 'DNS-01 (DNS API)') },
              ]}
            />
            {p.aChalType === 'http-01' && (
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('HTTP-01 验证节点', 'Verification Node')}</Label>
                <HeroSelect
                  value={p.aNodeId || 'local'}
                  onChange={p.setANodeId}
                  options={[
                    { value: 'local', label: t('主控本机 (local)', 'Master Local (local)') },
                    ...p.nodes.filter((n) => n.id !== 'local').map((n) => ({ value: n.id, label: `${n.name} (${n.id})` })),
                  ]}
                />
              </div>
            )}
            {p.aChalType === 'dns-01' && (
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('选择 DNS API 凭据', 'Select DNS Credential')}</Label>
                <HeroSelect
                  value={p.aDnsId || '__none__'}
                  onChange={(v) => p.setADnsId(v === '__none__' ? '' : v)}
                  options={[
                    { value: '__none__', label: t('请选择...', 'Select...') },
                    ...p.dnsAccounts.map((d) => ({ value: d.id, label: `${d.name} (${d.provider})` })),
                  ]}
                />
              </div>
            )}
            <Input className="mono h-8 w-full" placeholder={t('联系邮箱 (可选)', 'Contact email (optional)')} value={p.aEmail} onChange={(e) => p.setAEmail(e.target.value)} />
            <HeroCheckbox checked={p.aAutoRenew} onChange={p.setAAutoRenew} label={t('到期前 7 天自动续签并重载 Nginx/OpenResty', 'Auto-renew 7 days before expiry & reload')} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setAcmeModal(false)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const domains = p.aDomains.split(',').map((s) => s.trim()).filter(Boolean)
                  await api('/api/v1/certs/issue', {
                    method: 'POST',
                    body: JSON.stringify({
                      domains,
                      challenge_type: p.aChalType,
                      node_id: p.aChalType === 'http-01' ? (p.aNodeId || 'local') : 'local',
                      dns_account_id: p.aDnsId,
                      email: p.aEmail.trim(),
                      auto_renew: p.aAutoRenew,
                    }),
                  })
                  toast(t('已发起 ACME 签发任务，请查看右侧任务抽屉实时进度', 'ACME issuance started; check Tasks drawer'))
                  p.setAcmeModal(false)
                }}
              >
                {t('立即签发证书', 'Issue Now')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.certModal && (
        <Modal title={t('上传手动证书 (PEM)', 'Upload Manual Certificate (PEM)')} onClose={() => p.setCertModal(false)} widthClass="max-w-2xl">
          <div className="space-y-3">
            <Input className="mono h-8 w-full" placeholder={t('主域名 e.g. *.example.com', 'Primary domain e.g. *.example.com')} value={p.cDomain} onChange={(e) => p.setCDomain(e.target.value)} />
            <TextArea spellCheck={false} className="mono w-full min-h-[170px] text-[12px] leading-relaxed resize-y" placeholder="-----BEGIN CERTIFICATE-----" value={p.cCertPEM} onChange={(e) => p.setCCertPEM(e.target.value)} />
            <TextArea spellCheck={false} className="mono w-full min-h-[170px] text-[12px] leading-relaxed resize-y" placeholder="-----BEGIN PRIVATE KEY-----" value={p.cKeyPEM} onChange={(e) => p.setCKeyPEM(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setCertModal(false)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/certs/upload', {
                    method: 'POST',
                    body: JSON.stringify({ primary_domain: p.cDomain.trim(), cert_pem: p.cCertPEM, key_pem: p.cKeyPEM }),
                  })
                  toast(t('证书已加密存入 Vault', 'Certificate encrypted & stored in Vault'))
                  p.setCertModal(false)
                  onReload()
                }}
              >
                {t('保存证书', 'Save Cert')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.dnsModal && (
        <Modal title={t('添加 DNS API 凭据', 'Add DNS API Credential')} onClose={() => p.setDnsModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <Input className="h-8 w-full" placeholder={t('名称 e.g. 主域名 CF', 'Label e.g. Main CF')} value={p.dName} onChange={(e) => p.setDName(e.target.value)} />
            <HeroSelect
              value={p.dProvider}
              onChange={(v) => { p.setDProvider(v); p.setDCreds(getDNSCredentialTemplate(v)) }}
              options={DNS_PROVIDER_OPTIONS.map((o) => ({ value: o.value, label: t(o.label) }))}
            />
            <TextArea spellCheck={false} className="mono w-full min-h-[170px] text-[12px] leading-relaxed resize-y" value={p.dCreds} onChange={(e) => p.setDCreds(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setDnsModal(false)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/dns/accounts', {
                    method: 'POST',
                    body: JSON.stringify({ name: p.dName.trim(), provider: p.dProvider, credentials: p.dCreds }),
                  })
                  toast(t('DNS 凭据已加密保存', 'DNS credential saved'))
                  p.setDnsModal(false)
                  onReload()
                }}
              >
                {t('保存')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      <ConfirmDialog
        open={!!p.delSite}
        danger
        title={t('删除站点', 'Delete Site')}
        message={t('确认删除站点 "{name}" 及其 Nginx 配置文件？', 'Delete site "{name}" and its config file?', { name: p.delSite?.name || '' })}
        onCancel={() => p.setDelSite(null)}
        onConfirm={async () => {
          if (!p.delSite) return
          await api(`/api/v1/websites/${p.delSite.id}`, { method: 'DELETE', confirm: true })
          toast(t('已删除站点', 'Site deleted'))
          p.setDelSite(null)
          onReload()
        }}
      />

      <ConfirmDialog
        open={p.uninstallEngineConfirm}
        danger
        title={t('卸载 Web 引擎', 'Uninstall Web Engine')}
        message={t('确认卸载当前 Nginx / OpenResty Web 引擎？现有网站配置文件与目录将保留。', 'Uninstall current Web engine? Existing site configs and directories remain intact.')}
        onCancel={() => p.setUninstallEngineConfirm(false)}
        onConfirm={async () => {
          p.setUninstallEngineConfirm(false)
          p.setInstalling(true)
          try {
            await api('/api/v1/websites/engine/uninstall', { method: 'POST', confirm: true })
            toast(t('已提交卸载 Web 引擎任务，请等待右侧任务完成', 'Engine uninstall task submitted'))
          } catch {
            p.setInstalling(false)
          }
        }}
      />

      {p.secSite && (
        <Modal title={`${t('站点防护与常用规则', 'Site Guard & Rules')} · ${p.secSite.name}`} onClose={() => p.setSecSite(null)} widthClass="max-w-2xl">
          <div className="space-y-4">
            {p.secSite.conf_customized && (
              <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-[11px]">
                {t('该站点主 .conf 已被手动修改，保存将重新渲染主配置（自动留存最近 5 版快照）。', 'This main .conf was manually edited. Saving re-renders it (with snapshot backup).')}
              </div>
            )}
            <div className="panel-surface p-3 space-y-2.5">
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-semibold">{t('Basic Auth 访问密码保护', 'Basic Auth Protection')}</span>
                <HeroSwitch checked={p.secCfg.basic_auth_enabled} onChange={(c) => p.setSecCfg({ ...p.secCfg, basic_auth_enabled: c })} />
              </div>
              {p.secCfg.basic_auth_enabled && (
                <div className="grid grid-cols-2 gap-2">
                  <Input className="mono h-8" placeholder="Username" value={p.secCfg.basic_auth_user} onChange={(e) => p.setSecCfg({ ...p.secCfg, basic_auth_user: e.target.value })} />
                  <Input type="password" className="mono h-8" placeholder={p.secCfg.basic_auth_has_pass ? t('留空保持原密码', 'Keep existing password') : t('访问密码', 'Password')} value={p.secCfg.basic_auth_pass} onChange={(e) => p.setSecCfg({ ...p.secCfg, basic_auth_pass: e.target.value })} />
                </div>
              )}
            </div>
            <div className="panel-surface p-3 space-y-2">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[12px] font-semibold">{t('IP 访问控制', 'IP Access Control')}</span>
                <HeroSelect
                  size="sm"
                  className="w-40"
                  value={p.secCfg.ip_mode}
                  onChange={(v) => p.setSecCfg({ ...p.secCfg, ip_mode: v as 'off' | 'allow' | 'deny' })}
                  options={[
                    { value: 'off', label: t('关闭', 'Off') },
                    { value: 'allow', label: t('仅允许白名单', 'Allowlist Only') },
                    { value: 'deny', label: t('拦截黑名单', 'Denylist') },
                  ]}
                />
              </div>
              {p.secCfg.ip_mode !== 'off' && (
                <TextArea aria-label="IP List" className="mono w-full min-h-[70px] text-[12px]" placeholder="1.2.3.4&#10;10.66.0.0/24" value={p.secIPsText} onChange={(e) => p.setSecIPsText(e.target.value)} />
              )}
              <SiteIPListHint mode={p.secCfg.ip_mode} text={p.secIPsText} />
            </div>
            <SiteProtectionSection
              value={p.secCfg.waf}
              onChange={(waf) => p.setSecCfg({ ...p.secCfg, waf })}
              ipMode={p.secCfg.ip_mode}
              ipText={p.secIPsText}
            />
            <div className="panel-surface p-3 space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-semibold">{t('301 / 302 域名重定向', '301 / 302 Redirect')}</span>
                <HeroSwitch checked={p.secCfg.redirect_enabled} onChange={(c) => p.setSecCfg({ ...p.secCfg, redirect_enabled: c })} />
              </div>
              {p.secCfg.redirect_enabled && (
                <div className="grid grid-cols-3 gap-2">
                  <HeroSelect
                    size="sm"
                    value={String(p.secCfg.redirect_code || 301)}
                    onChange={(v) => p.setSecCfg({ ...p.secCfg, redirect_code: Number(v) })}
                    options={[
                      { value: '301', label: t('301 永久', '301 Permanent') },
                      { value: '302', label: t('302 临时', '302 Temporary') },
                    ]}
                  />
                  <Input className="mono h-8 col-span-2" placeholder="https://target.example.com" value={p.secCfg.redirect_target} onChange={(e) => p.setSecCfg({ ...p.secCfg, redirect_target: e.target.value })} />
                </div>
              )}
            </div>
            <div className="panel-surface p-3 space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-semibold">{t('静态资源防盗链 (valid_referers)', 'Hotlink Protection')}</span>
                <HeroSwitch checked={p.secCfg.hotlink_enabled} onChange={(c) => p.setSecCfg({ ...p.secCfg, hotlink_enabled: c })} />
              </div>
              {p.secCfg.hotlink_enabled && (
                <Input className="mono h-8 w-full" placeholder={t('额外放行域名 (逗号分隔)', 'Extra allowed referers')} value={p.secHotText} onChange={(e) => p.setSecHotText(e.target.value)} />
              )}
              <div className="flex items-center justify-between pt-1 border-t border-[var(--border)]">
                <span className="text-[12px] font-medium">{t('静态文件浏览器缓存 (7d)', 'Static Asset Cache (7d)')}</span>
                <HeroSwitch checked={p.secCfg.cache_enabled} onChange={(c) => p.setSecCfg({ ...p.secCfg, cache_enabled: c })} />
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setSecSite(null)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const prep = await prepareSiteProtectionSave(t, {
                    ipMode: p.secCfg.ip_mode,
                    ipText: p.secIPsText,
                    waf: p.secCfg.waf,
                    originalWaf: wafOrig.current,
                  })
                  if (!prep.ok) {
                    toast(prep.message, true)
                    return
                  }
                  const payload = {
                    ...p.secCfg,
                    waf: prep.waf,
                    ip_list: p.secIPsText.split(/[\n,]+/).map((s) => s.trim()).filter(Boolean),
                    hotlink_domains: p.secHotText.split(/[\n,]+/).map((s) => s.trim()).filter(Boolean),
                  }
                  await api(`/api/v1/websites/${p.secSite!.id}/security`, { method: 'PUT', body: JSON.stringify(payload) })
                  toast(t('站点防护规则已应用并重载', 'Site guard rules applied'))
                  p.setSecSite(null)
                  onReload()
                }}
              >
                {t('保存并生效', 'Save & Reload')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.recModal && (
        <Modal title={`${t('新增 DNS 解析记录', 'Add DNS Record')} · ${p.selDomain}`} onClose={() => p.setRecModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <HeroSelect
              value={p.recType}
              onChange={p.setRecType}
              options={[
                { value: 'A', label: 'A (IPv4)' },
                { value: 'AAAA', label: 'AAAA (IPv6)' },
                { value: 'CNAME', label: 'CNAME' },
                { value: 'TXT', label: 'TXT' },
                { value: 'MX', label: 'MX' },
              ]}
            />
            <Input className="mono h-8 w-full" placeholder={t('主机记录 e.g. @ 或 sub', 'Name (@ or subdomain)')} value={p.recName} onChange={(e) => p.setRecName(e.target.value)} />
            <Input className="mono h-8 w-full" placeholder={t('记录值 e.g. 203.0.113.10', 'Value')} value={p.recVal} onChange={(e) => p.setRecVal(e.target.value)} />
            <Input type="number" className="mono h-8 w-full" placeholder="TTL (600)" value={p.recTTL} onChange={(e) => p.setRecTTL(e.target.value)} />
            <HeroSwitch checked={p.recProxied} onChange={p.setRecProxied} label={t('Cloudflare CDN 代理 (小黄云)', 'Cloudflare Proxied')} />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              onPress={async () => {
                await api(`/api/v1/dns/accounts/${p.selDnsId}/records`, {
                  method: 'POST',
                  body: JSON.stringify({
                    domain: p.selDomain,
                    type: p.recType,
                    name: p.recName.trim(),
                    value: p.recVal.trim(),
                    ttl: Number(p.recTTL) || 600,
                    proxied: p.recProxied,
                  }),
                })
                toast(t('解析记录已添加', 'DNS record added'))
                p.setRecModal(false)
                p.setRecVal('')
                await p.onReloadDnsRecords(p.selDnsId, p.selDomain)
              }}
            >
              {t('保存记录', 'Save Record')}
            </Button>
          </div>
        </Modal>
      )}
    </>
  )
}
