export const DEFAULT_CF_AI_MODEL = '@cf/openai/gpt-oss-20b'

export interface FreeAIModelOption {
  id: string
  label: string
  descZh: string
  descEn: string
}

export const CLOUDFLARE_FREE_MODELS: FreeAIModelOption[] = [
  { id: '@cf/openai/gpt-oss-20b', label: 'GPT-OSS 20B', descZh: '默认推荐 · 低延迟推理', descEn: 'Default · fast reasoning' },
  { id: '@cf/openai/gpt-oss-120b', label: 'GPT-OSS 120B', descZh: '强推理 · 复杂排查', descEn: 'Strong reasoning' },
  { id: '@cf/meta/llama-3.3-70b-instruct-fp8-fast', label: 'Llama 3.3 70B', descZh: '均衡旗舰 · fp8 加速', descEn: 'Balanced flagship' },
  { id: '@cf/meta/llama-4-scout-17b-16e-instruct', label: 'Llama 4 Scout 17B', descZh: 'MoE 新架构', descEn: 'MoE architecture' },
  { id: '@cf/qwen/qwen2.5-coder-32b-instruct', label: 'Qwen 2.5 Coder 32B', descZh: '脚本与配置专家', descEn: 'Code & shell specialist' },
  { id: '@cf/qwen/qwq-32b', label: 'QwQ 32B', descZh: '深度思考链', descEn: 'Reasoning chain' },
  { id: '@cf/deepseek-ai/deepseek-r1-distill-qwen-32b', label: 'DeepSeek R1 32B', descZh: '蒸馏推理 · 中文佳', descEn: 'Distilled reasoning' },
  { id: '@cf/google/gemma-3-12b-it', label: 'Gemma 3 12B', descZh: '轻量高速', descEn: 'Fast & lightweight' },
  { id: '@cf/mistralai/mistral-small-3.1-24b-instruct', label: 'Mistral Small 3.1', descZh: '多语言指令', descEn: 'Multilingual instruct' },
  { id: '@cf/meta/llama-3.1-8b-instruct-fast', label: 'Llama 3.1 8B Fast', descZh: '最省额度', descEn: 'Lowest neuron cost' },
]

export type AIPresetKey = 'cloudflare' | 'openrouter' | 'deepseek' | 'custom'

export const AI_PROVIDER_PRESETS: Record<AIPresetKey, { name: string; baseURL: string; model: string; labelZh: string; labelEn: string }> = {
  cloudflare: {
    name: 'Cloudflare Workers AI',
    baseURL: 'https://api.cloudflare.com/client/v4/accounts/{account_id}/ai/v1',
    model: DEFAULT_CF_AI_MODEL,
    labelZh: 'Cloudflare 免费 AI',
    labelEn: 'Cloudflare Free AI',
  },
  openrouter: {
    name: 'OpenRouter',
    baseURL: 'https://openrouter.ai/api/v1',
    model: 'openai/gpt-oss-20b:free',
    labelZh: 'OpenRouter',
    labelEn: 'OpenRouter',
  },
  deepseek: {
    name: 'DeepSeek',
    baseURL: 'https://api.deepseek.com/v1',
    model: 'deepseek-chat',
    labelZh: 'DeepSeek',
    labelEn: 'DeepSeek',
  },
  custom: {
    name: 'OpenAI Compatible',
    baseURL: 'https://api.openai.com/v1',
    model: 'gpt-4o-mini',
    labelZh: 'OpenAI / 自定义',
    labelEn: 'OpenAI / Custom',
  },
}

export function buildCloudflareAIBaseURL(accountId: string): string {
  const clean = accountId.trim().replace(/[^a-zA-Z0-9_-]/g, '')
  return `https://api.cloudflare.com/client/v4/accounts/${clean || '{account_id}'}/ai/v1`
}

export function isCloudflareAIBaseURL(baseURL: string): boolean {
  return /api\.cloudflare\.com\/client\/v4\/accounts\//i.test((baseURL || '').trim())
}

export function extractCloudflareAccountID(baseURL: string): string {
  const m = (baseURL || '').trim().match(/api\.cloudflare\.com\/client\/v4\/accounts\/([a-zA-Z0-9_-]+)\/ai\/v1/i)
  if (!m || !m[1] || m[1].toLowerCase() === 'account_id') return ''
  return m[1]
}
