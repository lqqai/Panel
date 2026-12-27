// @vitest-environment jsdom
import React, { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SettingsAboutTab, SystemUpdateStatus, SystemVersionInfo } from './SettingsSystemTab'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

const baseVer: SystemVersionInfo = {
  version: 'v1.0.15',
  commit: 'abc1234',
  build_time: '2026-12-27T13:36:09Z',
  os: 'linux',
  arch: 'amd64',
  update_repo: 'lqqai/Panel',
  update_url: '',
  latest_version: 'v1.0.16',
  has_update: true,
}

const idleStatus: SystemUpdateStatus = {
  id: '',
  mode: '',
  status: 'idle',
  target: '',
  progress: 0,
  stage: '',
  log: '',
}

function renderAbout(overrides: Partial<React.ComponentProps<typeof SettingsAboutTab>> = {}) {
  const uploadRef = { current: null } as React.RefObject<HTMLInputElement | null>
  return renderWithI18n(
    <SettingsAboutTab
      sysVer={baseVer}
      updRepo="lqqai/Panel"
      setUpdRepo={vi.fn()}
      updURL=""
      setUpdURL={vi.fn()}
      updStatus={idleStatus}
      isUpdating={false}
      checkingUpdate={false}
      showDoneBanner={false}
      showErrorBanner={false}
      onCheckUpdate={vi.fn()}
      onTriggerUpdate={vi.fn()}
      onDismissDone={vi.fn()}
      onDismissError={vi.fn()}
      updateUploadRef={uploadRef}
      uploadOfflineBinary={vi.fn()}
      setUninstallText={vi.fn()}
      setKeepData={vi.fn()}
      setUninstallModal={vi.fn()}
      toast={vi.fn()}
      {...overrides}
    />,
  )
}

describe('SettingsAboutTab', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel-lang', 'zh')
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('keeps advanced repo/url and CLI rescue collapsed by default without raw logs or v1.0.10 fallback', async () => {
    const rendered = await renderAbout({ sysVer: null })
    const text = rendered.container.textContent || ''
    expect(text).not.toContain('v1.0.10')
    expect(rendered.container.querySelector('pre')).toBeNull()

    const detailsList = Array.from(rendered.container.querySelectorAll('details'))
    expect(detailsList.length).toBe(2)
    expect(detailsList.every((d) => !d.open)).toBe(true)

    const advDetails = detailsList.find((d) => (d.textContent || '').includes('高级更新与离线安装包'))
    expect(advDetails).toBeTruthy()
    expect(advDetails!.open).toBe(false)

    const cliDetails = detailsList.find((d) => (d.textContent || '').includes('命令行救援速查'))
    expect(cliDetails).toBeTruthy()
    expect(cliDetails!.open).toBe(false)

    await rendered.unmount()
  })

  it('shows only a clean progress bar and stage text while updating (no raw log pre)', async () => {
    const rendered = await renderAbout({
      isUpdating: true,
      updStatus: {
        id: 'upd_1',
        mode: 'online',
        status: 'running',
        target: 'lqqai/Panel',
        progress: 48,
        stage: '正在校验 SHA-256 与二进制格式...',
        log: '[Panel] Downloading...\n[Panel] Verifying SHA-256...\n',
      },
    })
    const text = rendered.container.textContent || ''
    expect(text).toContain('正在校验 SHA-256 与二进制格式...')
    expect(text).toContain('48%')
    expect(rendered.container.querySelector('[role="progressbar"]')).toBeTruthy()
    expect(rendered.container.querySelector('pre')).toBeNull()
    await rendered.unmount()
  })

  it('shows a concise reload banner on completion without raw log pre', async () => {
    const rendered = await renderAbout({
      isUpdating: false,
      showDoneBanner: true,
      updStatus: {
        id: 'upd_1',
        mode: 'online',
        status: 'done',
        target: 'lqqai/Panel',
        progress: 100,
        stage: '更新完成',
        log: '[Panel] Updated successfully\n',
      },
    })
    expect(rendered.container.textContent).toContain('更新完成，刷新页面即可启用新版本。')
    expect(findButtonByText(rendered.container, '刷新页面')).toBeTruthy()
    expect(rendered.container.querySelector('pre')).toBeNull()
    await rendered.unmount()
  })

  it('shows error alert with collapsed error log on failure and expands log on click', async () => {
    const rendered = await renderAbout({
      isUpdating: false,
      showErrorBanner: true,
      updStatus: {
        id: 'upd_err',
        mode: 'online',
        status: 'failed',
        target: 'lqqai/Panel',
        progress: 100,
        stage: '更新失败，已自动回滚',
        log: '[Panel] Downloading update...\n[Panel] ERROR: SHA-256 checksum mismatch\n[Panel] Rolling back...\n',
      },
    })
    const alert = rendered.container.querySelector('[role="alert"]')
    expect(alert).toBeTruthy()
    expect(alert!.textContent).toContain('更新失败，已自动回滚')
    expect(findButtonByText(rendered.container, '重试更新')).toBeTruthy()
    expect(rendered.container.querySelector('pre')).toBeNull()

    const toggleLogBtn = findButtonByText(rendered.container, '查看错误日志')
    expect(toggleLogBtn).toBeTruthy()
    await act(async () => {
      toggleLogBtn!.click()
    })

    const pre = rendered.container.querySelector('pre')
    expect(pre).toBeTruthy()
    expect(pre!.textContent).toContain('SHA-256 checksum mismatch')
    await rendered.unmount()
  })
})
