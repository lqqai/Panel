import { useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import {
  Activity,
  Bot,
  CheckCircle2,
  ChevronRight,
  Cloud,
  ExternalLink,
  Eye,
  EyeOff,
  Pencil,
  Plus,
  RefreshCw,
  Server,
  ShieldAlert,
  Sparkles,
  Trash2,
  XCircle,
  Zap,
} from 'lucide-react'
import { api } from '../../lib/api'
import {
  AI_PROVIDER_PRESETS,
  AIPresetKey,
  CLOUDFLARE_FREE_MODELS,
  DEFAULT_CF_AI_MODEL,
  buildCloudflareAIBaseURL,
  extractCloudflareAccountID,
  isCloudflareAIBaseURL,
} from '../../lib/aiPresets'
import { useI18n } from '../../lib/i18n'
import { AiInspectCard } from './AiInspectCard'
import { HeroCheckbox, HeroSelect, HeroSwitch, Modal, StatusDot } from '../UiPrimitives'

export interface AIProviderItemRef {
  id: string
  name: string
  base_url: string
  api_key: string
  model: string
  is_default: boolean
  enabled?: boolean
}

interface TestState {
  status: 'idle' | 'testing' | 'ok' | 'error'
  latencyMs?: number
  count?: number
  message?: string
}

const PRESET_ORDER: AIPresetKey[] = ['cloudflare', 'openrouter', 'deepseek', 'custom']

function detectPreset(baseURL: string): AIPresetKey {
  if (isCloudflareAIBaseURL(baseURL)) return 'cloudflare'
  if (/openrouter\.ai/i.test(baseURL)) return 'openrouter'
  if (/deepseek\.com/i.test(baseURL)) return 'deepseek'
  return 'custom'
}

function formatProviderHost(baseURL: string): string {
  const clean = (baseURL || '').trim()
  if (isCloudflareAIBaseURL(clean)) {
    const id = extractCloudflareAccountID(clean)
    return id ? `Cloudflare Workers AI · ${id.slice(0, 8)}…` : 'Cloudflare Workers AI'
  }
  return clean
}

function presetIcon(key: AIPresetKey) {
  switch (key) {
    case 'cloudflare':
      return <Cloud className="w-5 h-5" />
    case 'openrouter':
      return <Zap className="w-5 h-5" />
    case 'deepseek':
      return <Sparkles className="w-5 h-5" />
    default:
      return <Server className="w-5 h-5" />
  }
}

function presetShortLabel(key: AIPresetKey, t: (zh: string, en?: string) => string): string {
  switch (key) {
    case 'cloudflare':
      return t('Cloudflare 免费 AI', 'Cloudflare Free AI')
    case 'openrouter':
      return 'OpenRouter'
    case 'deepseek':
      return 'DeepSeek'
    default:
      return t('自定义接口', 'Custom API')
  }
}

function presetDesc(key: AIPresetKey, t: (zh: string, en?: string) => string): string {
  switch (key) {
    case 'cloudflare':
      return t('每日 10,000 Neurons 免费额度，默认 GPT-OSS 20B', '10,000 free Neurons/day · defaults to GPT-OSS 20B')
    case 'openrouter':
      return t('聚合数百种免费与旗舰开源/闭源模型', 'Unified access to free & flagship models')
    case 'deepseek':
      return t('高性价比中文推理与代码能力', 'Fast, affordable Chinese & coding models')
    default:
      return t('兼容任意 OpenAI /v1 接口（Ollama / vLLM / 中转）', 'Any OpenAI-compatible /v1 endpoint')
  }
}

const ANTI_AUTOFILL = {
  autoComplete: 'off',
  'data-lpignore': 'true',
  'data-1p-ignore': 'true',
  spellCheck: false,
} as const

export function SettingsAiTab({
  settings,
  saveSettings,
  aiProviders,
  onReload,
  confirm,
  toast,
}: {
  settings: Record<string, string>
  saveSettings: (patch: Record<string, string>) => Promise<void>
  aiProviders: AIProviderItemRef[]
  onReload: () => void
  confirm: (opts: { title: string; message: string; danger?: boolean; onConfirm: () => void | Promise<void> }) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()

  const [cardTests, setCardTests] = useState<Record<string, TestState>>({})
  const [busyId, setBusyId] = useState('')

  // Modal state
  const [modalOpen, setModalOpen] = useState(false)
  const [editId, setEditId] = useState('')
  const [preset, setPreset] = useState<AIPresetKey>('cloudflare')
  const [cfAccountId, setCfAccountId] = useState('')
  const [name, setName] = useState(AI_PROVIDER_PRESETS.cloudflare.name)
  const [baseURL, setBaseURL] = useState(AI_PROVIDER_PRESETS.cloudflare.baseURL)
  const [apiKey, setApiKey] = useState('')
  const [showKey, setShowKey] = useState(false)
  const [model, setModel] = useState(DEFAULT_CF_AI_MODEL)
  const [customModelMode, setCustomModelMode] = useState(false)
  const [isDefault, setIsDefault] = useState(true)
  const [fetchedModels, setFetchedModels] = useState<string[]>([])
  const [fetchingModels, setFetchingModels] = useState(false)
  const [saving, setSaving] = useState(false)
  const [modalTest, setModalTest] = useState<TestState>({ status: 'idle' })

  const hasCloudflare = aiProviders.some((p) => isCloudflareAIBaseURL(p.base_url))

  const notifyUpdated = () => {
    window.dispatchEvent(new Event('panel:ai-providers-updated'))
    onReload()
  }

  const openCreateModal = (initialPreset: AIPresetKey = 'cloudflare') => {
    const cfg = AI_PROVIDER_PRESETS[initialPreset]
    setEditId('')
    setPreset(initialPreset)
    setCfAccountId('')
    setName(cfg.name)
    setBaseURL(initialPreset === 'cloudflare' ? buildCloudflareAIBaseURL('') : cfg.baseURL)
    setApiKey('')
    setShowKey(false)
    setModel(cfg.model)
    setCustomModelMode(false)
    setIsDefault(true)
    setFetchedModels([])
    setModalTest({ status: 'idle' })
    setModalOpen(true)
  }

  const openEditModal = (p: AIProviderItemRef) => {
    const detected = detectPreset(p.base_url)
    setEditId(p.id)
    setPreset(detected)
    setCfAccountId(detected === 'cloudflare' ? extractCloudflareAccountID(p.base_url) : '')
    setName(p.name)
    setBaseURL(p.base_url)
    setApiKey('')
    setShowKey(false)
    setModel(p.model)
    setCustomModelMode(
      detected === 'cloudflare' && !CLOUDFLARE_FREE_MODELS.some((m) => m.id === p.model),
    )
    setIsDefault(p.is_default)
    setFetchedModels([])
    setModalTest({ status: 'idle' })
    setModalOpen(true)
  }

  const switchPreset = (key: AIPresetKey) => {
    const cfg = AI_PROVIDER_PRESETS[key]
    setPreset(key)
    setName(cfg.name)
    setModel(cfg.model)
    setCustomModelMode(false)
    setFetchedModels([])
    setModalTest({ status: 'idle' })
    if (key === 'cloudflare') {
      setBaseURL(buildCloudflareAIBaseURL(cfAccountId))
    } else {
      setBaseURL(cfg.baseURL)
    }
  }

  const testProviderCard = async (p: AIProviderItemRef) => {
    setCardTests((prev) => ({ ...prev, [p.id]: { status: 'testing' } }))
    const started = performance.now()
    try {
      const list = await api<string[]>('/api/v1/ai/providers/models', {
        method: 'POST',
        silentError: true,
        body: JSON.stringify({
          provider_id: p.id,
          base_url: p.base_url,
        }),
      })
      const latencyMs = Math.max(1, Math.round(performance.now() - started))
      setCardTests((prev) => ({
        ...prev,
        [p.id]: { status: 'ok', latencyMs, count: (list || []).length },
      }))
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e)
      setCardTests((prev) => ({
        ...prev,
        [p.id]: { status: 'error', message: msg },
      }))
    }
  }

  const setAsDefault = async (p: AIProviderItemRef) => {
    setBusyId(p.id)
    try {
      await api('/api/v1/ai/providers', {
        method: 'POST',
        body: JSON.stringify({
          id: p.id,
          name: p.name,
          base_url: p.base_url,
          model: p.model,
          api_key: '',
          is_default: true,
          enabled: p.enabled !== false,
        }),
      })
      toast(t('已将「{name}」设为默认 AI', 'Set "{name}" as default AI', { name: p.name }))
      notifyUpdated()
    } finally {
      setBusyId('')
    }
  }

  const removeProvider = (p: AIProviderItemRef) => {
    confirm({
      title: t('删除 AI 模型源', 'Delete AI Provider'),
      message: t('确认删除模型配置「{name}」？', 'Delete AI provider "{name}"?', { name: p.name }),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/ai/providers/${p.id}`, { method: 'DELETE' })
        toast(t('已删除模型配置', 'AI provider deleted'))
        notifyUpdated()
      },
    })
  }

  const resolveEffectiveBaseURL = () => {
    if (preset === 'cloudflare' && baseURL.includes('{account_id}') && cfAccountId.trim()) {
      return buildCloudflareAIBaseURL(cfAccountId)
    }
    return baseURL.trim()
  }

  const fetchModalModels = async (mode: 'fetch' | 'test') => {
    const effectiveURL = resolveEffectiveBaseURL()
    if (!effectiveURL || effectiveURL.includes('{account_id}')) {
      const msg =
        preset === 'cloudflare'
          ? t('请先填写 Cloudflare Account ID', 'Please enter your Cloudflare Account ID')
          : t('请先填写接口地址 (Base URL)', 'Please enter Base URL first')
      setModalTest({ status: 'error', message: msg })
      toast(msg, true)
      return
    }
    if (mode === 'fetch') setFetchingModels(true)
    setModalTest({ status: 'testing' })
    const started = performance.now()
    try {
      const list = await api<string[]>('/api/v1/ai/providers/models', {
        method: 'POST',
        silentError: true,
        body: JSON.stringify({
          provider_id: editId || undefined,
          base_url: effectiveURL,
          api_key: apiKey.trim(),
        }),
      })
      const models = list || []
      const latencyMs = Math.max(1, Math.round(performance.now() - started))
      setFetchedModels(models)
      setModalTest({ status: 'ok', latencyMs, count: models.length })
      if (mode === 'fetch') {
        toast(t('成功获取 {n} 个可用模型', 'Fetched {n} models', { n: models.length }))
      }
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e)
      setModalTest({ status: 'error', message: msg })
      if (mode === 'fetch') {
        toast(msg, true)
      }
    } finally {
      if (mode === 'fetch') setFetchingModels(false)
    }
  }

  const handleSave = async () => {
    const effectiveURL = resolveEffectiveBaseURL()
    if (preset === 'cloudflare' && effectiveURL.includes('{account_id}')) {
      toast(t('请先填写 Cloudflare Account ID', 'Please enter your Cloudflare Account ID'), true)
      return
    }
    if (!effectiveURL) {
      toast(t('请填写接口地址 (Base URL)', 'Base URL is required'), true)
      return
    }
    const effectiveModel = model.trim()
    if (!effectiveModel) {
      toast(t('请选择或填写模型名称', 'Model ID is required'), true)
      return
    }
    setSaving(true)
    try {
      await api('/api/v1/ai/providers', {
        method: 'POST',
        body: JSON.stringify({
          id: editId || undefined,
          name: name.trim() || AI_PROVIDER_PRESETS[preset].name,
          base_url: effectiveURL,
          api_key: apiKey.trim(),
          model: effectiveModel,
          is_default: isDefault,
          enabled: true,
        }),
      })
      toast(
        isDefault
          ? t('AI 模型源已保存并设为默认', 'AI provider saved as default')
          : t('AI 模型源已加密保存', 'AI provider saved'),
      )
      setModalOpen(false)
      setApiKey('')
      setEditId('')
      notifyUpdated()
    } finally {
      setSaving(false)
    }
  }

  const cfSelectValue = customModelMode
    ? '__custom__'
    : CLOUDFLARE_FREE_MODELS.some((m) => m.id === model) || fetchedModels.includes(model)
      ? model
      : '__custom__'

  const renderInlineTest = (st?: TestState) => {
    if (!st || st.status === 'idle') return null
    if (st.status === 'testing') {
      return (
        <span className="inline-flex items-center gap-1.5 text-[11.5px] text-[var(--text-muted)]">
          <RefreshCw className="w-3 h-3 animate-spin" />
          {t('正在测试连接...', 'Testing connection...')}
        </span>
      )
    }
    if (st.status === 'ok') {
      return (
        <span className="inline-flex items-center gap-1.5 text-[11.5px] text-emerald-600 dark:text-emerald-400">
          <CheckCircle2 className="w-3.5 h-3.5 shrink-0" />
          {t('正常', 'OK')} · {st.latencyMs}ms
          {typeof st.count === 'number' && st.count > 0 && (
            <span className="text-[var(--text-subtle)]">
              ({t('{n} 个模型', '{n} models', { n: st.count })})
            </span>
          )}
        </span>
      )
    }
    return (
      <span className="inline-flex items-center gap-1.5 text-[11.5px] text-red-600 dark:text-red-400 break-words">
        <XCircle className="w-3.5 h-3.5 shrink-0" />
        <span className="truncate max-w-[260px]">{st.message || t('连接失败', 'Connection failed')}</span>
      </span>
    )
  }

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-6 pb-4">
      {/* Section 1: My AI Providers */}
      <section className="space-y-3.5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Bot className="w-4 h-4 text-[var(--text)]" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h2 className="text-[15px] font-semibold tracking-tight">{t('我的 AI 模型源', 'My AI Providers')}</h2>
                <Chip size="sm" variant="soft" className="mono text-[11px] h-5">
                  {aiProviders.length}
                </Chip>
              </div>
              <p className="text-[12px] text-[var(--text-subtle)]">
                {t('API Key 全程 AES 加密存储，可在任意页面悬浮窗切换使用。', 'Keys are encrypted at rest and switchable from the AI drawer.')}
              </p>
            </div>
          </div>
          <Button size="sm" variant="primary" onPress={() => openCreateModal('cloudflare')}>
            <Plus className="w-4 h-4" />
            {t('添加模型源', 'Add Provider')}
          </Button>
        </div>

        {aiProviders.length === 0 ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
            {PRESET_ORDER.map((key) => {
              const isRecommended = key === 'cloudflare'
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => openCreateModal(key)}
                  className={`group text-left rounded-2xl border p-4 transition-all cursor-pointer bg-[var(--bg-elevated)] hover:bg-[var(--surface-hover)] hover:border-[var(--border-strong)] ${
                    isRecommended ? 'border-[var(--text)]/30 shadow-sm' : 'border-[var(--border)]'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2 mb-3">
                    <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center text-[var(--text)]">
                      {presetIcon(key)}
                    </div>
                    {isRecommended && (
                      <Chip size="sm" variant="soft" color="success" className="text-[10.5px] px-2">
                        {t('推荐 · 免费', 'Recommended')}
                      </Chip>
                    )}
                  </div>
                  <div className="text-[14px] font-semibold tracking-tight flex items-center justify-between gap-1">
                    <span>{presetShortLabel(key, t)}</span>
                    <ChevronRight className="w-4 h-4 text-[var(--text-subtle)] group-hover:translate-x-0.5 transition-transform" />
                  </div>
                  <p className="mt-1.5 text-[12px] text-[var(--text-muted)] leading-relaxed">
                    {presetDesc(key, t)}
                  </p>
                </button>
              )
            })}
          </div>
        ) : (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
            {aiProviders.map((p) => {
              const isTesting = cardTests[p.id]?.status === 'testing'
              return (
                <Card
                  key={p.id}
                  className={`bg-[var(--bg-elevated)] border rounded-2xl p-4 sm:p-5 gap-3.5 shadow-xs transition-colors ${
                    p.is_default ? 'border-emerald-500/40' : 'border-[var(--border)]'
                  }`}
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusDot ok={p.is_default} />
                        <span className="text-[14.5px] font-semibold tracking-tight truncate">{p.name}</span>
                        {p.is_default && (
                          <Chip size="sm" variant="soft" color="success" className="text-[11px] h-5 px-2">
                            {t('默认使用中', 'Default')}
                          </Chip>
                        )}
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <Chip size="sm" variant="soft" className="mono text-[11px] h-5 px-2">
                          {p.model}
                        </Chip>
                        <span className="mono text-[11.5px] text-[var(--text-subtle)] truncate max-w-full">
                          {formatProviderHost(p.base_url)}
                        </span>
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant="ghost"
                      isIconOnly
                      aria-label={t('删除', 'Delete')}
                      onPress={() => removeProvider(p)}
                      className="shrink-0 text-[var(--text-subtle)] hover:text-red-500"
                    >
                      <Trash2 className="w-4 h-4" />
                    </Button>
                  </div>

                  {cardTests[p.id] && cardTests[p.id].status !== 'idle' && (
                    <div className="px-3 py-2 rounded-xl bg-[var(--surface-2)]/70 border border-[var(--border)]">
                      {renderInlineTest(cardTests[p.id])}
                    </div>
                  )}

                  <div className="flex flex-wrap items-center gap-2 pt-1 border-t border-[var(--border)]/70">
                    {!p.is_default && (
                      <Button
                        size="sm"
                        variant="primary"
                        isDisabled={busyId === p.id}
                        onPress={() => setAsDefault(p)}
                      >
                        {t('设为默认', 'Set Default')}
                      </Button>
                    )}
                    <Button
                      size="sm"
                      variant="outline"
                      isDisabled={isTesting}
                      onPress={() => testProviderCard(p)}
                    >
                      <Activity className="w-3.5 h-3.5" />
                      {t('测试连接', 'Test')}
                    </Button>
                    <Button size="sm" variant="outline" onPress={() => openEditModal(p)}>
                      <Pencil className="w-3.5 h-3.5" />
                      {t('编辑', 'Edit')}
                    </Button>
                  </div>
                </Card>
              )
            })}

            {!hasCloudflare && (
              <button
                type="button"
                onClick={() => openCreateModal('cloudflare')}
                className="group flex items-center gap-3.5 rounded-2xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)]/60 hover:bg-[var(--surface-hover)] p-5 text-left transition-colors cursor-pointer"
              >
                <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                  <Cloud className="w-5 h-5 text-[var(--text)]" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[13.5px] font-semibold">{t('+ 添加 Cloudflare 免费 AI', '+ Add Cloudflare Free AI')}</span>
                    <Chip size="sm" variant="soft" color="success" className="text-[10.5px] h-5 px-1.5">
                      {t('每日免费额度', 'Free Tier')}
                    </Chip>
                  </div>
                  <p className="text-[12px] text-[var(--text-subtle)] mt-0.5">
                    {t('无需绑卡，填 Account ID 与 Token 即可作为备用免费源', 'No card required — great as a backup free provider')}
                  </p>
                </div>
                <ChevronRight className="w-4 h-4 text-[var(--text-subtle)] group-hover:translate-x-0.5 transition-transform shrink-0" />
              </button>
            )}
          </div>
        )}
      </section>

      {/* Section 2: Automation & Safety Policies */}
      <section className="space-y-3.5">
        <div className="flex items-center gap-2.5">
          <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
            <ShieldAlert className="w-4 h-4 text-[var(--text)]" />
          </div>
          <div>
            <h2 className="text-[15px] font-semibold tracking-tight">{t('自动化与安全策略', 'Automation & Safety')}</h2>
            <p className="text-[12px] text-[var(--text-subtle)]">
              {t('控制 AI 自动分析告警、高危命令权限与定期巡检简报。', 'Control alert root-cause analysis, command safety, and scheduled reports.')}
            </p>
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
          <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 gap-4 shadow-xs">
            <div className="flex items-start justify-between gap-3">
              <div className="space-y-0.5">
                <div className="text-[13px] font-medium">{t('告警触发后自动 AI 根因分析', 'Auto-analyze alerts with AI')}</div>
                <div className="text-[12px] text-[var(--text-subtle)] leading-relaxed">
                  {t('异步分析并追加推送，内置去重与每小时 12 次限流', 'Async with dedupe & 12/hr rate limit')}
                </div>
              </div>
              <HeroSwitch
                checked={settings.ai_alert_analysis === 'true'}
                onChange={(v) => saveSettings({ ai_alert_analysis: v ? 'true' : 'false' })}
              />
            </div>

            <div className="border-t border-[var(--border)] pt-4 flex items-start justify-between gap-3">
              <div className="space-y-0.5">
                <div className="text-[13px] font-medium">{t('允许 AI 助手执行高危命令', 'Allow dangerous AI commands')}</div>
                <div className="text-[12px] text-[var(--text-subtle)] leading-relaxed">
                  {t(
                    '默认关闭；开启后仍需输入目标节点名二次确认并记录审计',
                    'Off by default; still requires node-name confirmation & audit log',
                  )}
                </div>
              </div>
              <HeroSwitch
                checked={settings.ai_allow_dangerous_exec === 'true'}
                onChange={(v) => saveSettings({ ai_allow_dangerous_exec: v ? 'true' : 'false' })}
              />
            </div>
          </Card>

          <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 gap-3 shadow-xs">
            <AiInspectCard settings={settings} onSaveSettings={saveSettings} toast={toast} />
          </Card>
        </div>
      </section>

      {/* Add / Edit Modal */}
      {modalOpen && (
        <Modal
          title={editId ? t('编辑 AI 模型源', 'Edit AI Provider') : t('添加 AI 模型源', 'Add AI Provider')}
          onClose={() => setModalOpen(false)}
          widthClass="max-w-xl"
        >
          <div className="space-y-4">
            {/* Preset switcher */}
            <div className="flex flex-wrap gap-1.5">
              {PRESET_ORDER.map((key) => (
                <Button
                  key={key}
                  size="sm"
                  variant={preset === key ? 'primary' : 'outline'}
                  onPress={() => switchPreset(key)}
                >
                  {presetShortLabel(key, t)}
                </Button>
              ))}
            </div>

            {/* Cloudflare specific fields */}
            {preset === 'cloudflare' && (
              <>
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/70 px-3.5 py-2.5 text-[12px] text-[var(--text-muted)] leading-relaxed flex flex-wrap items-center justify-between gap-2">
                  <span>
                    {t(
                      '每日 10,000 Neurons 免费额度（无需绑卡），填入 Account ID 与 Workers AI API Token 即可。',
                      '10,000 free Neurons/day. Enter your Account ID and a Workers AI API Token.',
                    )}
                  </span>
                  <a
                    href="https://dash.cloudflare.com/?to=/:account/ai/workers-ai"
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 font-medium text-[var(--text)] hover:underline shrink-0"
                  >
                    {t('前往获取', 'Open Dashboard')}
                    <ExternalLink className="w-3 h-3" />
                  </a>
                </div>

                <div className="space-y-1.5">
                  <Label htmlFor="ai-cf-account-id" className="text-[12.5px] font-medium block">
                    Cloudflare Account ID
                  </Label>
                  <Input
                    id="ai-cf-account-id"
                    className="mono h-9 w-full"
                    placeholder={t('例如 32 位十六进制字符串（控制台右侧栏）', '32-char ID from Cloudflare sidebar')}
                    value={cfAccountId}
                    onChange={(e) => {
                      const id = e.target.value.trim()
                      setCfAccountId(id)
                      setBaseURL(buildCloudflareAIBaseURL(id))
                    }}
                    {...ANTI_AUTOFILL}
                  />
                </div>
              </>
            )}

            {/* Custom endpoint fields (shown directly for custom) */}
            {preset === 'custom' && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label htmlFor="ai-custom-name" className="text-[12.5px] font-medium block">
                    {t('显示名称', 'Display Name')}
                  </Label>
                  <Input
                    id="ai-custom-name"
                    className="h-9 w-full"
                    placeholder={t('例如 我的中转站', 'e.g. My LLM Proxy')}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    {...ANTI_AUTOFILL}
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="ai-custom-url" className="text-[12.5px] font-medium block">
                    {t('接口地址 (Base URL)', 'Base URL')}
                  </Label>
                  <Input
                    id="ai-custom-url"
                    className="mono h-9 w-full"
                    placeholder="https://llm.lqq.ai/v1"
                    value={baseURL}
                    onChange={(e) => {
                      const v = e.target.value
                      setBaseURL(v)
                      if (isCloudflareAIBaseURL(v)) {
                        setCfAccountId(extractCloudflareAccountID(v))
                      }
                    }}
                    {...ANTI_AUTOFILL}
                  />
                </div>
              </div>
            )}

            {/* API Key / Token */}
            <div className="space-y-1.5">
              <Label htmlFor="ai-api-key" className="text-[12.5px] font-medium block">
                {preset === 'cloudflare'
                  ? 'API Token'
                  : preset === 'custom'
                    ? t('API Key（可选）', 'API Key (Optional)')
                    : 'API Key'}
              </Label>
              <div className="flex items-center gap-2">
                <Input
                  id="ai-api-key"
                  type={showKey ? 'text' : 'password'}
                  className="mono h-9 flex-1"
                  placeholder={
                    editId
                      ? t('留空保持原有密钥不变', 'Leave blank to keep existing key')
                      : preset === 'cloudflare'
                        ? t('粘贴 Workers AI API Token', 'Paste Workers AI API Token')
                        : 'sk-...'
                  }
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  autoComplete="new-password"
                  data-lpignore="true"
                  data-1p-ignore="true"
                  spellCheck={false}
                />
                <Button
                  size="sm"
                  variant="outline"
                  isIconOnly
                  aria-label={showKey ? t('隐藏密钥', 'Hide key') : t('显示密钥', 'Show key')}
                  onPress={() => setShowKey((v) => !v)}
                  className="h-9 w-9 min-w-9 shrink-0"
                >
                  {showKey ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                </Button>
              </div>
            </div>

            {/* Unified model selector */}
            {preset === 'cloudflare' ? (
              <div className="space-y-2">
                <Label htmlFor="ai-cf-model-select" className="text-[12.5px] font-medium block">
                  {t('选择模型', 'Model')}
                </Label>
                <div className="flex gap-2">
                  <HeroSelect
                    ariaLabel={t('选择 Cloudflare 免费模型', 'Select Cloudflare Free Model')}
                    className="flex-1"
                    value={cfSelectValue}
                    onChange={(v) => {
                      if (v === '__custom__') {
                        setCustomModelMode(true)
                      } else {
                        setCustomModelMode(false)
                        setModel(v)
                      }
                    }}
                    options={[
                      ...CLOUDFLARE_FREE_MODELS.map((m) => ({
                        value: m.id,
                        label: `${m.label} · ${t(m.descZh, m.descEn)}`,
                      })),
                      ...fetchedModels
                        .filter((id) => !CLOUDFLARE_FREE_MODELS.some((m) => m.id === id))
                        .map((id) => ({ value: id, label: id })),
                      { value: '__custom__', label: t('手动输入模型 ID...', 'Enter custom model ID...') },
                    ]}
                  />
                  <Button
                    size="sm"
                    variant="outline"
                    isDisabled={fetchingModels}
                    onPress={() => fetchModalModels('fetch')}
                    className="h-9 shrink-0"
                  >
                    <RefreshCw className={`w-3.5 h-3.5 ${fetchingModels ? 'animate-spin' : ''}`} />
                    {t('拉取列表', 'Fetch')}
                  </Button>
                </div>
                {customModelMode && (
                  <Input
                    id="ai-cf-model-custom"
                    className="mono h-9 w-full"
                    placeholder={t('例如 @cf/openai/gpt-oss-20b', 'e.g. @cf/openai/gpt-oss-20b')}
                    value={model}
                    onChange={(e) => setModel(e.target.value)}
                    {...ANTI_AUTOFILL}
                  />
                )}
              </div>
            ) : (
              <div className="space-y-2">
                <Label htmlFor="ai-model-id" className="text-[12.5px] font-medium block">
                  {t('模型名称', 'Model ID')}
                </Label>
                <div className="flex gap-2">
                  <Input
                    id="ai-model-id"
                    className="mono h-9 flex-1"
                    placeholder={AI_PROVIDER_PRESETS[preset].model}
                    value={model}
                    onChange={(e) => setModel(e.target.value)}
                    {...ANTI_AUTOFILL}
                  />
                  <Button
                    size="sm"
                    variant="outline"
                    isDisabled={fetchingModels}
                    onPress={() => fetchModalModels('fetch')}
                    className="h-9 shrink-0"
                  >
                    <RefreshCw className={`w-3.5 h-3.5 ${fetchingModels ? 'animate-spin' : ''}`} />
                    {t('拉取模型', 'Fetch')}
                  </Button>
                </div>
                {fetchedModels.length > 0 && (
                  <div className="flex flex-wrap gap-1.5 max-h-28 overflow-y-auto pt-1">
                    {fetchedModels.slice(0, 30).map((m) => (
                      <button
                        key={m}
                        type="button"
                        className="cursor-pointer"
                        onClick={() => setModel(m)}
                      >
                        <Chip
                          size="sm"
                          variant={model === m ? 'primary' : 'soft'}
                          className="mono text-[11px]"
                        >
                          {m}
                        </Chip>
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}

            {/* Collapsed advanced options for presets */}
            {preset !== 'custom' && (
              <details className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 px-3.5 py-2.5">
                <summary className="cursor-pointer text-[12px] font-medium text-[var(--text-muted)] select-none">
                  {t('高级选项（显示名称 / 自定义接口地址）', 'Advanced (Display Name / Custom Base URL)')}
                </summary>
                <div className="mt-3 space-y-3">
                  <div className="space-y-1.5">
                    <Label htmlFor="ai-adv-name" className="text-[12px] text-[var(--text-muted)] font-medium block">
                      {t('显示名称', 'Display Name')}
                    </Label>
                    <Input
                      id="ai-adv-name"
                      className="h-9 w-full"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      {...ANTI_AUTOFILL}
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="ai-adv-url" className="text-[12px] text-[var(--text-muted)] font-medium block">
                      {t('自定义接口地址 (Base URL)', 'Custom Base URL')}
                    </Label>
                    <Input
                      id="ai-adv-url"
                      className="mono h-9 w-full"
                      value={baseURL}
                      onChange={(e) => {
                        const v = e.target.value
                        setBaseURL(v)
                        if (isCloudflareAIBaseURL(v)) {
                          setCfAccountId(extractCloudflareAccountID(v))
                        }
                      }}
                      {...ANTI_AUTOFILL}
                    />
                  </div>
                </div>
              </details>
            )}

            {/* Test result banner */}
            {modalTest.status !== 'idle' && (
              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/70 px-3.5 py-2">
                {renderInlineTest(modalTest)}
              </div>
            )}

            {/* Modal footer */}
            <div className="pt-3 border-t border-[var(--border)] flex flex-wrap items-center justify-between gap-3">
              <Button
                size="sm"
                variant="outline"
                isDisabled={modalTest.status === 'testing'}
                onPress={() => fetchModalModels('test')}
              >
                <Activity className="w-3.5 h-3.5" />
                {t('测试连接', 'Test Connection')}
              </Button>

              <div className="flex flex-wrap items-center gap-3">
                <HeroCheckbox
                  checked={isDefault}
                  onChange={setIsDefault}
                  label={t('设为默认', 'Set as default')}
                />
                <Button size="sm" variant="outline" onPress={() => setModalOpen(false)}>
                  {t('取消', 'Cancel')}
                </Button>
                <Button size="sm" variant="primary" isDisabled={saving} onPress={handleSave}>
                  {saving ? t('保存中...', 'Saving...') : t('保存', 'Save')}
                </Button>
              </div>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
