// @vitest-environment jsdom
import React, { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SimpleSettingsHub } from './SimpleSettingsHub'
import { SystemUpdateStatus, SystemVersionInfo } from './SettingsSystemTab'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

const sampleVer: SystemVersionInfo = {
  version: 'v1.0.15',
  commit: '9bc637c',
  build_time: '2026-12-27T13:36:09Z',
  os: 'linux',
  arch: 'amd64',
  update_repo: 'lqqai/Panel',
  update_url: '',
  latest_version: 'v1.0.16',
  has_update: true,
}

const idleUpd: SystemUpdateStatus = {
  id: '',
  mode: '',
  status: 'idle',
  target: '',
  progress: 0,
  stage: '',
  log: '',
}

function renderHub(overrides: Partial<React.ComponentProps<typeof SimpleSettingsHub>> = {}) {
  return renderWithI18n(
    <SimpleSettingsHub
      username="admin"
      skin="white"
      onToggleSkin={vi.fn()}
      networkRegion="global"
      onChangeRegion={vi.fn()}
      entranceCode="panel"
      onSaveEntrance={vi.fn(async () => {})}
      totpEnabled={false}
      totpSetup={null}
      setTotpSetup={vi.fn()}
      totpCode=""
      setTotpCode={vi.fn()}
      setRecoveryCodes={vi.fn()}
      onOpenDisable2fa={vi.fn()}
      onReloadMe={vi.fn()}
      tlsEnabled
      tlsSelfSigned
      onOpenTlsIssue={vi.fn()}
      aiSummary="Cloudflare · gpt-oss-20b"
      sysVer={sampleVer}
      updStatus={idleUpd}
      isUpdating={false}
      checkingUpdate={false}
      showDoneBanner={false}
      showErrorBanner={false}
      onCheckUpdate={vi.fn()}
      onTriggerUpdate={vi.fn()}
      onDismissDone={vi.fn()}
      onDismissError={vi.fn()}
      onOpenSubView={vi.fn()}
      onSwitchGeek={vi.fn()}
      toast={vi.fn()}
      {...overrides}
    />,
  )
}

describe('SimpleSettingsHub', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel-lang', 'zh')
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders clean macOS-style sections without v1.0.10 fallback', async () => {
    const rendered = await renderHub({ sysVer: null })
    const text = rendered.container.textContent || ''
    expect(text).not.toContain('v1.0.10')
    expect(text).toContain('外观主题')
    expect(text).toContain('主题色')
    expect(text).toContain('界面语言')
    expect(text).toContain('下载加速区域')
    expect(text).toContain('登录密码')
    expect(text).toContain('双因素认证 (2FA)')
    expect(text).toContain('面板 HTTPS 证书')
    expect(text).toContain('安全登录入口')
    expect(text).toContain('AI 运维助手')
    expect(text).toContain('功能模块与工具包')
    expect(rendered.container.querySelector('pre')).toBeNull()
    await rendered.unmount()
  })

  it('shows progress bar during update without log box and error alert on failure', async () => {
    const updating = await renderHub({
      isUpdating: true,
      updStatus: {
        id: 'upd_2',
        mode: 'online',
        status: 'running',
        target: 'lqqai/Panel',
        progress: 62,
        stage: '正在备份数据库并替换程序...',
        log: '[Panel] Backing up DB\n',
      },
    })
    expect(updating.container.textContent).toContain('62%')
    expect(updating.container.textContent).toContain('正在备份数据库并替换程序...')
    expect(updating.container.querySelector('[role="progressbar"]')).toBeTruthy()
    expect(updating.container.querySelector('pre')).toBeNull()
    await updating.unmount()

    const failed = await renderHub({
      isUpdating: false,
      showErrorBanner: true,
      updStatus: {
        id: 'upd_3',
        mode: 'online',
        status: 'failed',
        target: 'lqqai/Panel',
        progress: 100,
        stage: '更新失败',
        log: '[Panel] ERROR: download failed\n',
      },
    })
    const alert = failed.container.querySelector('[role="alert"]')
    expect(alert).toBeTruthy()
    expect(alert!.textContent).toContain('更新失败')
    await failed.unmount()
  })

  it('opens inline password modal when clicking 修改密码', async () => {
    const rendered = await renderHub()
    const pwdBtn = findButtonByText(rendered.container, '修改密码')
    expect(pwdBtn).toBeTruthy()
    await act(async () => {
      pwdBtn!.click()
    })
    const bodyText = document.body.textContent || ''
    expect(bodyText).toContain('修改登录密码')
    expect(bodyText).toContain('当前密码')
    expect(bodyText).toContain('新密码（至少 8 位）')
    await rendered.unmount()
  })
})
