import { describe, expect, it } from 'vitest'
import { translateDynamic, translateErrorCode } from './i18n'

describe('i18n helpers', () => {
  it('translates known error codes in English and falls back cleanly', () => {
    expect(translateErrorCode('en', 40304, '中文')).toContain('permission')
    expect(translateErrorCode('en', 99999, 'custom err')).toBe('custom err')
    expect(translateErrorCode('zh', 40304, '中文提示')).toBe('中文提示')
  })

  it('translates dynamic task notifications in English', () => {
    expect(translateDynamic('en', '任务完成: 备份')).toBe('Task completed: 备份')
    expect(translateDynamic('en', '任务失败: 部署')).toBe('Task failed: 部署')
    expect(translateDynamic('zh', '任务完成: 备份')).toBe('任务完成: 备份')
  })
})
