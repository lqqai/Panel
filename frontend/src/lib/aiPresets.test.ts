import { describe, expect, it } from 'vitest'
import {
  AI_PROVIDER_PRESETS,
  CLOUDFLARE_FREE_MODELS,
  DEFAULT_CF_AI_MODEL,
  buildCloudflareAIBaseURL,
  extractCloudflareAccountID,
  isCloudflareAIBaseURL,
} from './aiPresets'

describe('aiPresets', () => {
  it('defaults Cloudflare Workers AI preset to @cf/openai/gpt-oss-20b', () => {
    expect(DEFAULT_CF_AI_MODEL).toBe('@cf/openai/gpt-oss-20b')
    expect(AI_PROVIDER_PRESETS.cloudflare.model).toBe(DEFAULT_CF_AI_MODEL)
    expect(CLOUDFLARE_FREE_MODELS[0].id).toBe(DEFAULT_CF_AI_MODEL)
    expect(CLOUDFLARE_FREE_MODELS.length).toBeGreaterThanOrEqual(8)
  })

  it('builds and parses Cloudflare AI base URLs', () => {
    expect(buildCloudflareAIBaseURL('')).toBe('https://api.cloudflare.com/client/v4/accounts/{account_id}/ai/v1')
    expect(buildCloudflareAIBaseURL('abc123def')).toBe('https://api.cloudflare.com/client/v4/accounts/abc123def/ai/v1')
    expect(isCloudflareAIBaseURL('https://api.cloudflare.com/client/v4/accounts/abc123def/ai/v1')).toBe(true)
    expect(isCloudflareAIBaseURL('https://openrouter.ai/api/v1')).toBe(false)
    expect(extractCloudflareAccountID('https://api.cloudflare.com/client/v4/accounts/abc123def/ai/v1')).toBe('abc123def')
    expect(extractCloudflareAccountID('https://api.cloudflare.com/client/v4/accounts/{account_id}/ai/v1')).toBe('')
  })
})
