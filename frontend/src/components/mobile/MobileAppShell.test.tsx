// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { MobileAppShell } from './MobileAppShell'
import { MobileAppsScreen } from './MobileAppsScreen'
import { MobileOverviewScreen } from './MobileOverviewScreen'
import { clearApiCache } from '../../lib/api'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

describe('MobileAppShell component', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    clearApiCache()
    localStorage.clear()
    localStorage.setItem('panel_lang', 'zh')
    vi.stubGlobal('fetch', fetchMock)
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/metrics/overview')) {
        return new Response(
          JSON.stringify({
            code: 0,
            data: { cpu_cores: 4, disk_pct: 22, disk_used: 40e9, disk_total: 200e9, latest: { cpu_pct: 12.5, mem_pct: 40, mem_used_bytes: 4e9, mem_total_bytes: 10e9, load1: 0.3, net_rx_bps: 1024, net_tx_bps: 512 } },
            message: 'ok',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/docker/containers')) {
        return new Response(JSON.stringify({ code: 0, data: { installed: true, items: [] }, message: 'ok' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.includes('/api/v1/websites')) {
        return new Response(JSON.stringify({ code: 0, data: { items: [] }, message: 'ok' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      return new Response(JSON.stringify({ code: 0, data: [], message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('renders 5-tab iOS bottom bar, opens node sheet on top pill tap, and switches tabs cleanly', async () => {
    const onSelectNav = vi.fn()
    const onSwitchNode = vi.fn()
    const rendered = await renderWithI18n(
      <MobileAppShell
        activeNav="dashboard"
        onSelectNav={onSelectNav}
        skin="white"
        onToggleSkin={() => {}}
        username="admin"
        isViewer={false}
        nodes={[
          { id: 'local', name: 'ovh', is_local: true, public_ip: '51.89.43.202', status: 'online', latency_ms: 0, cpu_pct: 12, mem_pct: 40 },
          { id: 'n2', name: 'hh', is_local: false, public_ip: '31.220.30.61', status: 'online', latency_ms: 25, cpu_pct: 5, mem_pct: 20 },
        ]}
        currentNode="local"
        onSwitchNode={onSwitchNode}
        runningTasksCount={0}
        totalTasksCount={0}
        outdatedCount={0}
        masterVer="v1.0.7"
        version="v1.0.7"
        hasUpdate={false}
        onOpenAI={() => {}}
        onOpenTasks={() => {}}
        onLogout={() => {}}
        toast={() => {}}
      >
        <div>sub-content</div>
      </MobileAppShell>,
    )

    const text = rendered.container.textContent || ''
    expect(text).toContain('总览')
    expect(text).toContain('应用')
    expect(text).toContain('网站')
    expect(text).toContain('监控')
    expect(text).toContain('更多')
    expect(rendered.container.querySelector('table')).toBeNull()

    // Open node switcher bottom sheet
    const nodeBtn = rendered.container.querySelector('button[aria-label="切换管理节点"]') as HTMLButtonElement | null
    expect(nodeBtn).toBeTruthy()
    await act(async () => {
      nodeBtn!.click()
    })
    expect(rendered.container.textContent).toContain('选择服务器节点')
    const hhBtn = findButtonByText(rendered.container, 'hh')
    expect(hhBtn).toBeTruthy()
    await act(async () => {
      hhBtn!.click()
    })
    expect(onSwitchNode).toHaveBeenCalledWith('n2')

    // Switch bottom tab to 网站
    const sitesBtn = findButtonByText(rendered.container, '网站')
    expect(sitesBtn).toBeTruthy()
    await act(async () => {
      sitesBtn!.click()
    })
    expect(onSelectNav).toHaveBeenCalledWith('websites')

    await rendered.unmount()
  })

  it('syncs external activeNav changes back to overview or into subpage', async () => {
    const baseProps = {
      onSelectNav: vi.fn(),
      skin: 'white' as const,
      onToggleSkin: () => {},
      username: 'admin',
      isViewer: false,
      nodes: [{ id: 'local', name: 'ovh', is_local: true, public_ip: '51.89.43.202', status: 'online', latency_ms: 0 }],
      currentNode: 'local',
      onSwitchNode: () => {},
      runningTasksCount: 0,
      totalTasksCount: 0,
      outdatedCount: 0,
      masterVer: 'v1.0.10',
      version: 'v1.0.10',
      hasUpdate: false,
      onOpenAI: () => {},
      onOpenTasks: () => {},
      onLogout: () => {},
      toast: () => {},
    }

    const rendered = await renderWithI18n(
      <MobileAppShell {...baseProps} activeNav="dashboard">
        <div>sub-content-marker</div>
      </MobileAppShell>,
    )
    expect(rendered.container.textContent).not.toContain('sub-content-marker')

    await act(async () => {
      rendered.rerender(
        <MobileAppShell {...baseProps} activeNav="settings">
          <div>sub-content-marker</div>
        </MobileAppShell>,
      )
    })
    expect(rendered.container.textContent).toContain('sub-content-marker')
    expect(rendered.container.textContent).toContain('返回')

    await act(async () => {
      rendered.rerender(
        <MobileAppShell {...baseProps} activeNav="dashboard">
          <div>sub-content-marker</div>
        </MobileAppShell>,
      )
    })
    expect(rendered.container.textContent).not.toContain('sub-content-marker')
    await rendered.unmount()
  })

  it('does not display fake 0.0% metrics before overview telemetry resolves', async () => {
    fetchMock.mockImplementation(() => new Promise<Response>(() => {}))
    const rendered = await renderWithI18n(
      <MobileOverviewScreen activeNodeId="local" publicIP="1.2.3.4" onOpenApps={() => {}} onOpenWebsites={() => {}} />,
    )
    expect(rendered.container.textContent).not.toContain('0.0%')
    expect(rendered.container.textContent).not.toContain('Load 0.00')
    await rendered.unmount()
  })

  it('provides accessible aria-labels on MobileAppsScreen icon buttons', async () => {
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/docker/containers')) {
        return new Response(
          JSON.stringify({
            code: 0,
            data: {
              items: [{ id: 'c1', name: 'nginx', image: 'nginx:latest', state: 'running', status: 'Up 1h', ports: '80:80' }],
            },
            message: 'ok',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      return new Response(JSON.stringify({ code: 0, data: [], message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })

    const rendered = await renderWithI18n(<MobileAppsScreen activeNodeId="local" isViewer={false} toast={() => {}} />)
    expect(rendered.container.querySelector('button[aria-label="检查镜像更新"]')).toBeTruthy()
    expect(rendered.container.querySelector('button[aria-label="停止容器"]')).toBeTruthy()
    await rendered.unmount()
  })
})
