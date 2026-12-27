// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { SimpleDashboard } from './SimpleDashboard'
import { renderWithI18n } from '../../test/renderHelper'

describe('SimpleDashboard component', () => {
  const baseProps = {
    cpuPct: 24.5,
    cpuCores: 4,
    load1: 0.42,
    memPct: 50,
    memUsed: 4 * 1024 ** 3,
    memTotal: 8 * 1024 ** 3,
    diskPct: 20,
    diskUsed: 40 * 1024 ** 3,
    diskTotal: 200 * 1024 ** 3,
    netRxBps: 2048,
    netTxBps: 1024,
    trafficSum: {
      counted_bytes: 10 * 1024 ** 3,
      limit_bytes: 100 * 1024 ** 3,
      used_pct: 10,
      rx_bytes: 6 * 1024 ** 3,
      tx_bytes: 4 * 1024 ** 3,
    },
    publicIP: '1.2.3.4',
    sites: [],
    containers: [],
    summary: {
      containersRunning: 0,
      containersTotal: 0,
      sites: 0,
      fwOn: false,
      crons: 0,
    },
    isViewer: false,
    onNavigate: () => {},
  }

  it('renders 4 monitoring cards (CPU/内存/硬盘/网络) without top status bar or 你想做什么？', async () => {
    localStorage.setItem('panel_lang', 'zh')
    const rendered = await renderWithI18n(
      <SimpleDashboard {...baseProps} servicesLoading={false} metaLoaded />,
    )
    const text = rendered.container.textContent || ''
    expect(text).not.toContain('运行很稳')
    expect(text).not.toContain('极客视图')
    expect(text).not.toContain('你想做什么？')
    expect(text).toContain('CPU')
    expect(text).toContain('4 核')
    expect(text).toContain('24.5%')
    expect(text).toContain('内存')
    expect(text).toContain('50.0%')
    expect(text).toContain('硬盘')
    expect(text).toContain('20.0%')
    expect(text).toContain('网络')
    expect(text).toContain('2.0 KB/s')
    expect(text).toContain('1.0 KB/s')
    expect(text).toContain('10.0 GiB / 100 GiB')
    await rendered.unmount()
  })

  it('shows skeleton instead of empty state while loading and hides false attention warnings', async () => {
    localStorage.setItem('panel_lang', 'zh')
    const rendered = await renderWithI18n(
      <SimpleDashboard {...baseProps} servicesLoading metaLoaded={false} />,
    )
    const text = rendered.container.textContent || ''
    expect(rendered.container.querySelector('[data-testid="services-skeleton"]')).toBeTruthy()
    expect(text).not.toContain('你的服务器桌面还是空的')
    expect(text).not.toContain('主机防火墙尚未开启')
    await rendered.unmount()
  })

  it('shows empty desktop message only after services have finished loading without attention card', async () => {
    localStorage.setItem('panel_lang', 'zh')
    const rendered = await renderWithI18n(
      <SimpleDashboard {...baseProps} servicesLoading={false} metaLoaded />,
    )
    const text = rendered.container.textContent || ''
    expect(text).toContain('你的服务器桌面还是空的')
    expect(text).not.toContain('建议顺手处理')
    expect(text).not.toContain('主机防火墙尚未开启')
    await rendered.unmount()
  })
})
