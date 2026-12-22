import { Button, Chip, Input } from '@heroui/react'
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
import { HeroSelect, HeroSwitch, StatusDot, ViewportCard } from '../UiPrimitives'

export interface AIProviderItemRef {
  id: string
  name: string
  base_url: string
  api_key: string
  model: string
  is_default: boolean
  enabled?: boolean
}

export function SettingsAiTab({
  settings,
  saveSettings,
  aiProviders,
  aiEditId,
  setAiEditId,
  aiPreset,
  setAiPreset,
  aiCfAccountId,
  setAiCfAccountId,
  aiName,
  setAiName,
  aiBaseURL,
  setAiBaseURL,
  aiKey,
  setAiKey,
  aiModel,
  setAiModel,
  aiModelsList,
  setAiModelsList,
  onReload,
  confirm,
  toast,
}: {
  settings: Record<string, string>
  saveSettings: (patch: Record<string, string>) => Promise<void>
  aiProviders: AIProviderItemRef[]
  aiEditId: string
  setAiEditId: (v: string) => void
  aiPreset: AIPresetKey
  setAiPreset: (v: AIPresetKey) => void
  aiCfAccountId: string
  setAiCfAccountId: (v: string) => void
  aiName: string
  setAiName: (v: string) => void
  aiBaseURL: string
  setAiBaseURL: (v: string) => void
  aiKey: string
  setAiKey: (v: string) => void
  aiModel: string
  setAiModel: (v: string) => void
  aiModelsList: string[]
  setAiModelsList: (v: string[]) => void
  onReload: () => void
  confirm: (opts: { title: string; message: string; danger?: boolean; onConfirm: () => void | Promise<void> }) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()

  return (
    <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
      <ViewportCard
        className="min-h-[280px] lg:min-h-0"
        bodyClassName="p-4 sm:p-5 space-y-3"
        header={
          <div className="flex items-center justify-between gap-2 w-full">
            <span className="font-semibold text-[12px]">
              {aiEditId
                ? t('编辑 AI 接入源', 'Edit AI Provider')
                : t('添加 / 更新 AI 接入源（默认 Cloudflare 免费 AI）', 'Add / Update AI Provider (Default: Cloudflare Free AI)')}
            </span>
            {aiEditId && (
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  setAiEditId('')
                  setAiPreset('cloudflare')
                  setAiCfAccountId('')
                  setAiName(AI_PROVIDER_PRESETS.cloudflare.name)
                  setAiBaseURL(AI_PROVIDER_PRESETS.cloudflare.baseURL)
                  setAiModel(DEFAULT_CF_AI_MODEL)
                  setAiKey('')
                }}
              >
                {t('取消编辑', 'Cancel')}
              </Button>
            )}
          </div>
        }
      >
        <div className="flex flex-wrap gap-1.5">
          {(['cloudflare', 'openrouter', 'deepseek', 'custom'] as AIPresetKey[]).map((key) => {
            const preset = AI_PROVIDER_PRESETS[key]
            const active = aiPreset === key
            return (
              <Button
                key={key}
                size="sm"
                variant={active ? 'primary' : 'outline'}
                onPress={() => {
                  setAiPreset(key)
                  setAiName(preset.name)
                  setAiModel(preset.model)
                  setAiModelsList([])
                  if (key === 'cloudflare') {
                    setAiBaseURL(buildCloudflareAIBaseURL(aiCfAccountId))
                  } else {
                    setAiBaseURL(preset.baseURL)
                  }
                }}
              >
                {t(preset.labelZh, preset.labelEn)}
              </Button>
            )
          })}
        </div>
        {aiPreset === 'cloudflare' && (
          <div className="panel-surface p-2.5 text-[11px] text-[var(--text-muted)] leading-relaxed">
            {t(
              'Cloudflare Workers AI 每日提供 10,000 Neurons 免费额度（无需绑卡），默认使用 @cf/openai/gpt-oss-20b，可自由选择任意免费开源模型。填入 Account ID 与带 Workers AI Read/Edit 权限的 API Token 即可使用。',
              'Cloudflare Workers AI includes 10,000 free Neurons/day. Defaults to @cf/openai/gpt-oss-20b and lets you switch any free open-weight model freely.',
            )}
          </div>
        )}
        <Input className="h-8 w-full" placeholder={t('名称 e.g. Cloudflare Workers AI', 'Name e.g. Cloudflare Workers AI')} value={aiName} onChange={(e) => setAiName(e.target.value)} />
        {aiPreset === 'cloudflare' && (
          <Input
            className="mono h-8 w-full"
            placeholder={t('Cloudflare Account ID（控制台右侧栏获取）', 'Cloudflare Account ID')}
            value={aiCfAccountId}
            onChange={(e) => {
              const id = e.target.value.trim()
              setAiCfAccountId(id)
              setAiBaseURL(buildCloudflareAIBaseURL(id))
            }}
          />
        )}
        <Input
          className="mono h-8 w-full"
          placeholder="Base URL e.g. https://api.cloudflare.com/client/v4/accounts/{account_id}/ai/v1"
          value={aiBaseURL}
          onChange={(e) => {
            const v = e.target.value
            setAiBaseURL(v)
            if (isCloudflareAIBaseURL(v)) {
              setAiCfAccountId(extractCloudflareAccountID(v))
            }
          }}
        />
        <Input
          type="password"
          className="mono h-8 w-full"
          placeholder={
            aiEditId
              ? t('留空保持原 API Key / Token 不变', 'Leave blank to keep existing API Token')
              : aiPreset === 'cloudflare'
                ? 'Cloudflare Workers AI API Token'
                : 'API Key'
          }
          value={aiKey}
          onChange={(e) => setAiKey(e.target.value)}
        />
        {(aiPreset === 'cloudflare' || isCloudflareAIBaseURL(aiBaseURL)) && (
          <HeroSelect
            ariaLabel={t('选择 Cloudflare 免费模型', 'Select Cloudflare Free Model')}
            value={
              CLOUDFLARE_FREE_MODELS.some((m) => m.id === aiModel) || aiModelsList.includes(aiModel)
                ? aiModel
                : '__custom__'
            }
            onChange={(v) => {
              if (v !== '__custom__') setAiModel(v)
            }}
            options={[
              ...CLOUDFLARE_FREE_MODELS.map((m) => ({
                value: m.id,
                label: `${m.label} (${m.id}) · ${t(m.descZh, m.descEn)}`,
              })),
              ...aiModelsList
                .filter((id) => !CLOUDFLARE_FREE_MODELS.some((m) => m.id === id))
                .map((id) => ({ value: id, label: id })),
              ...(!CLOUDFLARE_FREE_MODELS.some((m) => m.id === aiModel) && !aiModelsList.includes(aiModel)
                ? [{ value: '__custom__', label: `${t('自定义模型', 'Custom')}: ${aiModel || '-'}` }]
                : []),
            ]}
          />
        )}
        <div className="flex gap-2">
          <Input className="mono h-8 flex-1" placeholder={t('模型 ID e.g. @cf/openai/gpt-oss-20b', 'Model ID e.g. @cf/openai/gpt-oss-20b')} value={aiModel} onChange={(e) => setAiModel(e.target.value)} />
          <Button
            size="sm"
            variant="outline"
            onPress={async () => {
              const res = await api<string[]>('/api/v1/ai/providers/models', {
                method: 'POST',
                body: JSON.stringify({
                  provider_id: aiEditId || undefined,
                  base_url: aiBaseURL.trim(),
                  api_key: aiKey.trim(),
                }),
              })
              setAiModelsList(res || [])
              toast(t('成功获取 {n} 个可用模型', 'Fetched {n} models', { n: (res || []).length }))
            }}
          >
            {aiPreset === 'cloudflare' || isCloudflareAIBaseURL(aiBaseURL)
              ? t('拉取免费模型', 'Fetch CF Models')
              : t('拉取 /models', 'Fetch /models')}
          </Button>
        </div>
        {aiModelsList.length > 0 && (
          <div className="flex flex-wrap gap-1.5 max-h-28 overflow-y-auto">
            {aiModelsList.slice(0, 24).map((m) => (
              <button key={m} className="cursor-pointer" onClick={() => setAiModel(m)}>
                <Chip size="sm" variant="soft" className="mono">
                  {m}
                </Chip>
              </button>
            ))}
          </div>
        )}
        <Button
          size="sm"
          variant="primary"
          onPress={async () => {
            if (aiBaseURL.includes('{account_id}')) {
              toast(t('请先填写 Cloudflare Account ID', 'Please enter your Cloudflare Account ID'), true)
              return
            }
            await api('/api/v1/ai/providers', {
              method: 'POST',
              body: JSON.stringify({
                id: aiEditId || undefined,
                name: aiName.trim() || AI_PROVIDER_PRESETS.cloudflare.name,
                base_url: aiBaseURL.trim(),
                api_key: aiKey.trim(),
                model: aiModel.trim() || DEFAULT_CF_AI_MODEL,
                is_default: true,
                enabled: true,
              }),
            })
            toast(t('AI 服务商已加密保存并设为默认', 'AI provider saved as default'))
            setAiKey('')
            setAiEditId('')
            window.dispatchEvent(new Event('panel:ai-providers-updated'))
            onReload()
          }}
        >
          {t('保存并设为默认 AI', 'Save Default Provider')}
        </Button>

        <div className="border-t border-[var(--border)] pt-3 space-y-2.5">
          <div className="text-[11px] font-medium text-[var(--text-muted)]">{t('AI 自动化与安全策略', 'AI Automation & Safety')}</div>
          <div className="flex items-center justify-between gap-3">
            <div className="text-[12px]">
              <div>{t('告警触发后自动 AI 根因分析', 'Auto-analyze alerts with AI')}</div>
              <div className="text-[11px] text-[var(--text-subtle)]">{t('异步分析并追加推送，内置去重与每小时 12 次限流', 'Async with dedupe & 12/hr rate limit')}</div>
            </div>
            <HeroSwitch
              checked={settings.ai_alert_analysis === 'true'}
              onChange={(v) => saveSettings({ ai_alert_analysis: v ? 'true' : 'false' })}
            />
          </div>
          <div className="flex items-center justify-between gap-3">
            <div className="text-[12px]">
              <div>{t('允许 AI 助手执行高危命令', 'Allow dangerous AI commands')}</div>
              <div className="text-[11px] text-[var(--text-subtle)]">{t('默认关闭；开启后仍需输入目标节点名二次确认并记录审计', 'Off by default; still requires node-name confirmation')}</div>
            </div>
            <HeroSwitch
              checked={settings.ai_allow_dangerous_exec === 'true'}
              onChange={(v) => saveSettings({ ai_allow_dangerous_exec: v ? 'true' : 'false' })}
            />
          </div>
          <AiInspectCard settings={settings} onSaveSettings={saveSettings} toast={toast} />
        </div>
      </ViewportCard>

      <ViewportCard
        className="min-h-[240px] lg:min-h-0"
        bodyClassName="p-4 sm:p-5 space-y-2.5"
        header={<span className="font-semibold text-[12px]">{t('已配置 AI 接入源', 'Configured AI Providers')}</span>}
      >
        {aiProviders.length === 0 && <div className="text-[12px] text-[var(--text-subtle)]">{t('尚未配置 AI 服务商', 'No AI providers configured')}</div>}
        {aiProviders.map((p) => (
          <div key={p.id} className="panel-surface p-3 flex items-center justify-between gap-2 text-[12px]">
            <div className="min-w-0">
              <div className="font-semibold flex items-center gap-1.5">
                <StatusDot ok={p.is_default} /> {p.name} <span className="mono text-[11px] text-[var(--text-muted)]">{p.model}</span>
              </div>
              <div className="mono text-[11px] text-[var(--text-subtle)] truncate">
                {p.base_url} · {p.api_key}
              </div>
            </div>
            <div className="flex items-center gap-1.5 shrink-0">
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  setAiEditId(p.id)
                  setAiName(p.name)
                  setAiBaseURL(p.base_url)
                  setAiModel(p.model)
                  setAiKey('')
                  if (isCloudflareAIBaseURL(p.base_url)) {
                    setAiPreset('cloudflare')
                    setAiCfAccountId(extractCloudflareAccountID(p.base_url))
                  } else if (/openrouter\.ai/i.test(p.base_url)) {
                    setAiPreset('openrouter')
                  } else if (/deepseek\.com/i.test(p.base_url)) {
                    setAiPreset('deepseek')
                  } else {
                    setAiPreset('custom')
                  }
                }}
              >
                {t('编辑', 'Edit')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  confirm({
                    title: t('删除 AI Provider', 'Delete AI Provider'),
                    message: t('确认删除模型配置「{name}」？', 'Delete AI provider "{name}"?', { name: p.name }),
                    danger: true,
                    onConfirm: async () => {
                      await api(`/api/v1/ai/providers/${p.id}`, { method: 'DELETE' })
                      if (aiEditId === p.id) setAiEditId('')
                      window.dispatchEvent(new Event('panel:ai-providers-updated'))
                      onReload()
                    },
                  })
                }}
              >
                {t('删除')}
              </Button>
            </div>
          </div>
        ))}
      </ViewportCard>
    </div>
  )
}
