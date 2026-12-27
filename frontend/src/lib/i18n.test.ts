import { afterEach, describe, expect, it } from 'vitest'
import { detectLang, translateDynamic, translateErrorCode } from './i18n'

function setNavigatorLanguages(langs: string[]) {
  Object.defineProperty(window.navigator, 'languages', { value: langs, configurable: true })
  Object.defineProperty(window.navigator, 'language', { value: langs[0], configurable: true })
}

describe('i18n helpers', () => {
  it('translates known error codes in English and falls back cleanly', () => {
    expect(translateErrorCode('en', 40304, '中文')).toContain('permission')
    expect(translateErrorCode('en', 99999, 'custom err')).toBe('custom err')
    expect(translateErrorCode('zh', 40304, '中文提示')).toBe('中文提示')
  })

  it('keeps specific English backend messages instead of replacing them with the generic code text', () => {
    expect(translateErrorCode('en', 40001, 'invalid request body: missing name')).toBe('invalid request body: missing name')
    expect(translateErrorCode('en', 40302, '该 IP 累计登录失败 5 次，已被拉黑限制 24 小时')).toBe(
      'IP blacklisted for 24h after 5 failed login attempts',
    )
    expect(translateErrorCode('en', 40309, '公开演示模式仅支持只读浏览')).toBe('The public demo is read-only')
    expect(translateErrorCode('en', 40001, '某个未收录的中文错误')).toBe('Invalid request parameters')
  })

  it('translates dynamic task notifications in English', () => {
    expect(translateDynamic('en', '任务完成: 备份 /etc/nginx')).toBe('Task completed: Back up /etc/nginx')
    expect(translateDynamic('en', '任务失败: 部署应用 demo')).toBe('Task failed: Deploy app demo')
    expect(translateDynamic('en', '任务已取消: 一键部署 Emby + 115 直连')).toBe('Task cancelled: One-click Emby + 115 direct-link deployment')
    expect(translateDynamic('zh', '任务完成: 备份')).toBe('任务完成: 备份')
  })

  it('translates parametric backend messages via EN_PATTERNS', () => {
    expect(translateDynamic('en', '端口 8080 已被占用，请更换端口后重试')).toBe('Port 8080 is already in use. Choose another port and retry.')
    expect(translateDynamic('en', '用户名或密码错误（该 IP 剩余 3 次尝试，累计 5 次将封禁 24 小时）')).toContain('3 attempts left')
    expect(translateDynamic('en', '服务暂时不可用或正在重启 (HTTP 502)')).toBe('Service temporarily unavailable or restarting (HTTP 502)')
    expect(translateDynamic('en', '升级应用 nginx (1.0 → 1.1)')).toBe('Upgrade app nginx (1.0 → 1.1)')
  })

  it('translates nested messages through {xxxMsg} placeholders', () => {
    expect(translateDynamic('en', 'IP blacklisted for 24 hours due to repeated failed logins（剩余 2 小时 5 分钟）')).toBe(
      'IP blacklisted for 24 hours due to repeated failed logins (2 h 5 min remaining)',
    )
    expect(translateDynamic('en', 'IP blacklisted for 24 hours due to repeated failed logins（剩余 不到 1 分钟）')).toBe(
      'IP blacklisted for 24 hours due to repeated failed logins (less than 1 minute remaining)',
    )
  })

  it('prefers the most specific pattern and leaves unknown or English text untouched', () => {
    expect(translateDynamic('en', '安装数据库 mysql 8.4 [容器] (:3306)')).toBe('Install database mysql 8.4 [container] (:3306)')
    expect(translateDynamic('en', '完全未知的中文消息')).toBe('完全未知的中文消息')
    expect(translateDynamic('en', 'already english')).toBe('already english')
    expect(translateDynamic('en', 'constructor')).toBe('constructor')
  })
})

describe('detectLang', () => {
  afterEach(() => {
    localStorage.clear()
    setNavigatorLanguages(['zh-CN', 'zh'])
  })

  it('follows the browser language when nothing is stored', () => {
    setNavigatorLanguages(['en-US', 'en'])
    expect(detectLang()).toBe('en')
    setNavigatorLanguages(['zh-TW'])
    expect(detectLang()).toBe('zh-TW')
    setNavigatorLanguages(['ja-JP'])
    expect(detectLang()).toBe('ja')
  })

  it('translates dynamic messages and errors for Traditional Chinese and Japanese', () => {
    expect(translateDynamic('zh-TW', '服务器配置与网络日志已保存')).toContain('伺服器')
    expect(translateDynamic('zh-TW', '服务器配置与网络日志已保存')).toContain('網路')
    expect(translateDynamic('zh-TW', '服务器配置与网络日志已保存')).toContain('日誌')
    expect(translateErrorCode('zh-TW', 40304, '只读账户无权修改设置')).toContain('唯讀')
    expect(translateDynamic('ja', '概览')).toBe('概要')
    expect(translateDynamic('ja', '升级完成，正在自动刷新页面...')).toContain('自動で再読み込み')
    expect(translateErrorCode('ja', 40304, '未收录错误')).toContain('権限')
  })

  it('lets an explicit stored choice override the browser language', () => {
    setNavigatorLanguages(['en-US'])
    localStorage.setItem('panel-lang', 'zh')
    expect(detectLang()).toBe('zh')
    setNavigatorLanguages(['zh-CN'])
    localStorage.setItem('panel-lang', 'en')
    expect(detectLang()).toBe('en')
  })
})
