import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input, Label, Spinner } from '@heroui/react'
import { CheckCircle2, ClipboardPaste, Cloud, ExternalLink, Plus, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { EmptyBox, HeroSelect, HeroTabs, LoadingCard, Modal, useConfirmDialog } from '../UiPrimitives'
import { buildCloudflareTokenURL } from './cfHelpers'
import { CloudflareCachePanel } from './CloudflareCachePanel'
import { CloudflareDNSPanel } from './CloudflareDNSPanel'
import { CloudflareTunnelsPanel } from './CloudflareTunnelsPanel'
import { CloudflareWAFPanel } from './CloudflareWAFPanel'
import type { CFAccount, CFPermissionsInfo, CFZone } from './cfTypes'

type CFSub = 'tunnels' | 'dns' | 'cache' | 'waf'

export function CloudflareTab({
  toast,
  isViewer = false,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer?: boolean
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [sub, setSub] = useState<CFSub>('tunnels')
  const [accounts, setAccounts] = useState<CFAccount[]>([])
  const [accountId, setAccountId] = useState('')
  const [zones, setZones] = useState<CFZone[]>([])
  const [zoneId, setZoneId] = useState('')
  const [loadingAcc, setLoadingAcc] = useState(true)
  const [loadingZones, setLoadingZones] = useState(false)
  const [verifying, setVerifying] = useState(false)

  const [accModal, setAccModal] = useState(false)
  const [editAcc, setEditAcc] = useState<CFAccount | null>(null)
  const [aName, setAName] = useState('')
  const [aAccountID, setAAccountID] = useState('')
  const [aToken, setAToken] = useState('')
  const [savingAcc, setSavingAcc] = useState(false)

  const [permOpen, setPermOpen] = useState(false)
  const [permInfo, setPermInfo] = useState<CFPermissionsInfo | null>(null)

  const loadAccounts = useCallback(async (preferredId?: string) => {
    setLoadingAcc(true)
    try {
      const list = await api<CFAccount[]>('/api/v1/cloudflare/accounts', { nodeId: 'local', silentError: true })
      const arr = Array.isArray(list) ? list : []
      setAccounts(arr)
      setAccountId((prev) => {
        const want = preferredId || prev
        if (want && arr.some((a) => a.id === want)) return want
        return arr[0]?.id || ''
      })
    } catch {
      setAccounts([])
    } finally {
      setLoadingAcc(false)
    }
  }, [])

  const loadZones = useCallback(async (accId: string) => {
    if (!accId) {
      setZones([])
      setZoneId('')
      return
    }
    setLoadingZones(true)
    try {
      const list = await api<CFZone[]>(`/api/v1/cloudflare/accounts/${encodeURIComponent(accId)}/zones`, {
        nodeId: 'local',
        silentError: true,
      })
      const arr = Array.isArray(list) ? list : []
      setZones(arr)
      setZoneId((prev) => (prev && arr.some((z) => z.id === prev) ? prev : arr[0]?.id || ''))
    } catch {
      setZones([])
      setZoneId('')
    } finally {
      setLoadingZones(false)
    }
  }, [])

  useEffect(() => {
    void loadAccounts()
  }, [loadAccounts])

  useEffect(() => {
    void loadZones(accountId)
  }, [accountId, loadZones])

  const openPerm = async () => {
    setPermOpen(true)
    if (!permInfo) {
      try {
        const res = await api<CFPermissionsInfo>('/api/v1/cloudflare/permissions', { nodeId: 'local', silentError: true })
        setPermInfo(res)
      } catch {
        // ignore
      }
    }
  }

  const openAddAcc = () => {
    setEditAcc(null)
    setAName('')
    setAAccountID('')
    setAToken('')
    setAccModal(true)
  }

  const saveAccount = async () => {
    if (!aName.trim()) {
      toast(t('请输入账号备注名', 'Enter an account name'), true)
      return
    }
    if (!editAcc && !aToken.trim()) {
      toast(t('请输入 Cloudflare API Token', 'API Token is required'), true)
      return
    }
    setSavingAcc(true)
    try {
      const body: Record<string, string> = { name: aName.trim(), account_id: aAccountID.trim() }
      if (aToken.trim()) body.api_token = aToken.trim()
      const saved = await api<CFAccount>(
        editAcc ? `/api/v1/cloudflare/accounts/${encodeURIComponent(editAcc.id)}` : '/api/v1/cloudflare/accounts',
        { method: editAcc ? 'PUT' : 'POST', confirm: true, nodeId: 'local', body: JSON.stringify(body) },
      )
      toast(editAcc ? t('Cloudflare 账号已更新', 'Account updated') : t('Cloudflare 账号已保存并验证', 'Account verified and saved'))
      setAccModal(false)
      await loadAccounts(saved?.id)
    } catch {
      // handled
    } finally {
      setSavingAcc(false)
    }
  }

  const verifyCurrent = async () => {
    if (!accountId) return
    setVerifying(true)
    try {
      await api(`/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/verify`, {
        method: 'POST',
        confirm: true,
        nodeId: 'local',
      })
      toast(t('API Token 有效', 'API token is valid'))
    } catch {
      // handled
    } finally {
      setVerifying(false)
    }
  }

  const activeAcc = accounts.find((a) => a.id === accountId)
  const activeZone = zones.find((z) => z.id === zoneId)

  if (loadingAcc && accounts.length === 0) return <LoadingCard rows={4} />

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 panel-surface px-3 py-2.5 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <HeroSelect
            aria-label={t('Cloudflare 账号', 'Cloudflare account')}
            className="w-52"
            value={accountId}
            onChange={setAccountId}
            options={
              accounts.length === 0
                ? [{ value: '', label: t('未配置账号', 'No account') }]
                : accounts.map((a) => ({ value: a.id, label: `${a.name} (${a.token_hint})` }))
            }
          />
          {accountId && (
            <HeroSelect
              aria-label={t('Zone 域名', 'Zone')}
              className="w-48"
              value={zoneId}
              onChange={setZoneId}
              options={
                loadingZones
                  ? [{ value: '', label: t('加载 Zone…', 'Loading zones…') }]
                  : zones.length === 0
                    ? [{ value: '', label: t('无可用 Zone', 'No zones') }]
                    : zones.map((z) => ({ value: z.id, label: z.name }))
              }
            />
          )}
          {activeAcc && (
            <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新 Zone', 'Refresh zones')} onPress={() => void loadZones(activeAcc.id)}>
              <RefreshCw className={`w-3.5 h-3.5 ${loadingZones ? 'animate-spin' : ''}`} />
            </Button>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button size="sm" variant="outline" onPress={() => void openPerm()}>
            <ShieldCheck className="w-3.5 h-3.5 mr-1" />
            {t('权限说明', 'Permissions')}
          </Button>
          {!isViewer && activeAcc && (
            <>
              <Button size="sm" variant="outline" isDisabled={verifying} onPress={() => void verifyCurrent()}>
                <CheckCircle2 className="w-3.5 h-3.5 mr-1" />
                {t('验证', 'Verify')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  setEditAcc(activeAcc)
                  setAName(activeAcc.name)
                  setAAccountID(activeAcc.account_id)
                  setAToken('')
                  setAccModal(true)
                }}
              >
                {t('编辑', 'Edit')}
              </Button>
              <Button
                size="sm"
                variant="danger-soft"
                isIconOnly
                aria-label={t('删除账号', 'Delete account')}
                onPress={() =>
                  confirm({
                    title: t('删除 Cloudflare 账号', 'Delete Cloudflare Account'),
                    message: t('确定移除账号「{name}」？不会删除 Cloudflare 云端资源。', 'Remove account "{name}" from this panel? Cloud resources stay intact.', {
                      name: activeAcc.name,
                    }),
                    danger: true,
                    confirmText: t('删除', 'Delete'),
                    onConfirm: async () => {
                      await api(`/api/v1/cloudflare/accounts/${encodeURIComponent(activeAcc.id)}`, {
                        method: 'DELETE',
                        confirm: true,
                        nodeId: 'local',
                      })
                      toast(t('已删除账号', 'Account removed'))
                      await loadAccounts()
                    },
                  })
                }
              >
                <Trash2 className="w-3.5 h-3.5" />
              </Button>
            </>
          )}
          {!isViewer && (
            <Button size="sm" variant="primary" onPress={openAddAcc}>
              <Plus className="w-3.5 h-3.5 mr-1" />
              {t('添加账号', 'Add Account')}
            </Button>
          )}
        </div>
      </div>

      {!accountId ? (
        <EmptyBox
          icon={<Cloud className="w-5 h-5" />}
          title={t('尚未接入 Cloudflare 账号', 'No Cloudflare Account Connected')}
          description={t(
            '凭据通过主控 AES-256-GCM Vault 加密存储，不会回显。接入后可管理 Tunnel、DNS、缓存清除与 WAF 规则同步。',
            'Tokens are sealed with AES-256-GCM in the master Vault. Connect an account to manage Tunnels, DNS, cache purge, and WAF rule sync.',
          )}
          action={
            !isViewer ? (
              <div className="flex flex-wrap items-center justify-center gap-2">
                <Button
                  size="sm"
                  variant="primary"
                  onPress={() => {
                    window.open(buildCloudflareTokenURL('Panel'), '_blank', 'noopener,noreferrer')
                    openAddAcc()
                  }}
                >
                  <ExternalLink className="w-3.5 h-3.5 mr-1" />
                  {t('前往 Cloudflare 一键创建 Token', 'Create Token on Cloudflare')}
                </Button>
                <Button size="sm" variant="outline" onPress={openAddAcc}>
                  {t('已有 Token，直接添加', 'I Already Have a Token')}
                </Button>
              </div>
            ) : undefined
          }
        />
      ) : (
        <>
          <div className="shrink-0">
            <HeroTabs
              variant="secondary"
              value={sub}
              onChange={(k) => setSub(k as CFSub)}
              items={[
                { key: 'tunnels', label: 'Tunnels' },
                { key: 'dns', label: t('DNS 记录', 'DNS') },
                { key: 'cache', label: t('缓存清除', 'Cache Purge') },
                { key: 'waf', label: t('WAF 同步', 'WAF Sync') },
              ]}
            />
          </div>

          {sub === 'tunnels' && (
            <CloudflareTunnelsPanel accountId={accountId} isViewer={isViewer} toast={toast} confirm={confirm} />
          )}
          {sub !== 'tunnels' && !zoneId && (
            <EmptyBox
              icon={<Cloud className="w-5 h-5" />}
              title={t('未选择 Zone', 'No Zone Available')}
              description={t('请确认 API Token 拥有 Zone:Read 权限并已授权至少一个域名。', 'Ensure the API token has Zone:Read permission for at least one zone.')}
            />
          )}
          {sub === 'dns' && zoneId && (
            <CloudflareDNSPanel accountId={accountId} zoneId={zoneId} isViewer={isViewer} toast={toast} confirm={confirm} />
          )}
          {sub === 'cache' && zoneId && (
            <CloudflareCachePanel
              accountId={accountId}
              zoneId={zoneId}
              zoneName={activeZone?.name || ''}
              isViewer={isViewer}
              toast={toast}
              confirm={confirm}
            />
          )}
          {sub === 'waf' && zoneId && (
            <CloudflareWAFPanel accountId={accountId} zoneId={zoneId} isViewer={isViewer} toast={toast} confirm={confirm} />
          )}
        </>
      )}

      {accModal && (
        <Modal title={editAcc ? t('编辑 Cloudflare 账号', 'Edit Cloudflare Account') : t('添加 Cloudflare 账号', 'Add Cloudflare Account')} onClose={() => !savingAcc && setAccModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            {!editAcc && (
              <div className="panel-surface p-3 rounded-xl space-y-2 border border-[var(--border)]">
                <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
                  <span className="px-1.5 py-0.5 rounded bg-[var(--accent-soft)] text-[var(--accent-soft-fg)] font-medium">
                    1. {t('打开 CF（已预选权限）', 'Open CF (pre-selected)')}
                  </span>
                  <span>→</span>
                  <span className="px-1.5 py-0.5 rounded bg-[var(--accent-soft)] text-[var(--accent-soft-fg)] font-medium">
                    2. {t('登录创建并复制 Token', 'Create & copy token')}
                  </span>
                  <span>→</span>
                  <span className="px-1.5 py-0.5 rounded bg-[var(--accent-soft)] text-[var(--accent-soft-fg)] font-medium">
                    3. {t('粘贴到下方保存', 'Paste & save below')}
                  </span>
                </div>
                <Button
                  size="sm"
                  variant="outline"
                  className="w-full"
                  onPress={() => window.open(buildCloudflareTokenURL(aName.trim() || 'Panel'), '_blank', 'noopener,noreferrer')}
                >
                  <ExternalLink className="w-3.5 h-3.5 mr-1" />
                  {t('打开 Cloudflare 创建 Token（自动勾选权限）', 'Open Cloudflare Token Page (Pre-filled)')}
                </Button>
              </div>
            )}
            <div className="space-y-1">
              <Label>{t('备注名称', 'Account Label')}</Label>
              <Input value={aName} onChange={(e) => setAName(e.target.value)} placeholder="Personal CF" className="w-full" />
            </div>
            <div className="space-y-1">
              <Label>{t('Account ID（可选，自动识别单账号）', 'Account ID (optional, auto-detected if single)')}</Label>
              <Input value={aAccountID} onChange={(e) => setAAccountID(e.target.value)} placeholder="32-char hex ID" className="mono w-full" />
            </div>
            <div className="space-y-1">
              <Label>{editAcc ? t('新 API Token（留空保持不变）', 'New API Token (blank to keep current)') : 'API Token'}</Label>
              <div className="flex items-center gap-2">
                <Input
                  type="password"
                  autoComplete="new-password"
                  data-lpignore="true"
                  value={aToken}
                  onChange={(e) => setAToken(e.target.value)}
                  placeholder={editAcc ? editAcc.token_hint : 'cfut_...'}
                  className="mono w-full flex-1"
                />
                <Button
                  size="sm"
                  variant="outline"
                  className="shrink-0"
                  onPress={async () => {
                    try {
                      const text = (await navigator.clipboard.readText()).trim()
                      if (!text) {
                        toast(t('剪贴板为空，请先复制 Token', 'Clipboard is empty'), true)
                        return
                      }
                      setAToken(text)
                      toast(t('已从剪贴板粘贴 Token', 'Token pasted from clipboard'))
                    } catch {
                      toast(t('无法读取剪贴板，请直接按 Ctrl+V 粘贴', 'Clipboard unavailable; press Ctrl+V to paste'), true)
                    }
                  }}
                >
                  <ClipboardPaste className="w-3.5 h-3.5 mr-1" />
                  {t('粘贴', 'Paste')}
                </Button>
              </div>
            </div>
            <div className="flex items-center justify-between gap-2 pt-1">
              <button
                type="button"
                className="text-[11.5px] text-[var(--text-muted)] underline underline-offset-2"
                onClick={() => void openPerm()}
              >
                {t('查看所需最小权限', 'Required minimal permissions')}
              </button>
              <div className="flex items-center gap-2">
                <Button size="sm" variant="outline" isDisabled={savingAcc} onPress={() => setAccModal(false)}>{t('取消', 'Cancel')}</Button>
                <Button size="sm" variant="primary" isDisabled={savingAcc} onPress={() => void saveAccount()}>
                  {savingAcc && <Spinner size="sm" color="current" />}
                  {t('验证并保存', 'Verify & Save')}
                </Button>
              </div>
            </div>
          </div>
        </Modal>
      )}

      {permOpen && (
        <Modal title={t('Cloudflare API Token 最小权限建议', 'Recommended Minimal Token Permissions')} onClose={() => setPermOpen(false)} widthClass="max-w-lg">
          <div className="space-y-3 text-[12px]">
            <p className="text-[var(--text-muted)]">{permInfo?.token_type || t('请在 Cloudflare 创建一个自定义 API Token（勿使用 Global API Key）。', 'Create a custom API Token in Cloudflare (never use the Global API Key).')}</p>
            <div className="space-y-1.5">
              {(permInfo?.permissions || []).map((p) => (
                <div key={p.feature} className="panel-surface px-3 py-2 flex items-center justify-between gap-2">
                  <span className="mono text-[11.5px]">{p.scope}</span>
                  <Chip size="sm" variant="soft" color={p.required ? 'success' : 'default'} className="px-1.5 text-[10px]">
                    {p.required ? t('必需', 'Required') : t('可选', 'Optional')}
                  </Chip>
                </div>
              ))}
            </div>
            {permInfo?.resources && <p className="text-[11px] text-[var(--text-subtle)]">{permInfo.resources}</p>}
          </div>
        </Modal>
      )}

      {confirmDialog}
    </div>
  )
}
