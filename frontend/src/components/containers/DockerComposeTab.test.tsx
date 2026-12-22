// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DockerComposeTab } from './DockerComposeTab'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

describe('DockerComposeTab component', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel_lang', 'zh')
    vi.stubGlobal('fetch', fetchMock)
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/docker/stacks/discovered')) {
        return new Response(
          JSON.stringify({
            code: 0,
            data: [
              {
                name: 'media',
                work_dir: '/opt/media',
                config_files: ['/opt/media/docker-compose.yml'],
                status: 'running',
                running: 2,
                total: 2,
                services: ['emby', 'qbit'],
                managed: false,
              },
            ],
            message: 'ok',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/docker/stacks/adopt')) {
        return new Response(
          JSON.stringify({
            code: 0,
            data: { name: 'media', compose_yaml: 'services:\n  emby:\n    image: emby/embyserver\n', env: 'TZ=Asia/Shanghai' },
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
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('lists discovered external stacks and adopts on click (hidden for viewer)', async () => {
    const setStackName = vi.fn()
    const setComposeYaml = vi.fn()
    const setEnvText = vi.fn()
    const onReloadStacks = vi.fn()

    const rendered = await renderWithI18n(
      <DockerComposeTab
        stacks={[{ id: 'stk_1', name: 'blog', work_dir: '/opt/panel/data/stacks/blog', compose_yaml: 'services:{}', env: '', status: 'running', updated_at: 1 }]}
        stackName="blog"
        setStackName={setStackName}
        composeYaml="services:{}"
        setComposeYaml={setComposeYaml}
        envText=""
        setEnvText={setEnvText}
        composePurge={false}
        setComposePurge={() => {}}
        isViewer={false}
        installed={true}
        onRunAction={() => {}}
        onOpenLogs={() => {}}
        onRequestDelete={() => {}}
        onSaveAsTemplate={() => {}}
        onReloadStacks={onReloadStacks}
        confirm={() => {}}
        toast={() => {}}
      />,
    )

    expect(rendered.container.textContent).toContain('blog')
    expect(rendered.container.textContent).toContain('media')
    const adoptBtn = findButtonByText(rendered.container, '一键纳管')
    expect(adoptBtn).toBeTruthy()
    await act(async () => {
      adoptBtn?.click()
    })
    expect(setStackName).toHaveBeenCalledWith('media')
    expect(setComposeYaml).toHaveBeenCalledWith('services:\n  emby:\n    image: emby/embyserver\n')
    expect(onReloadStacks).toHaveBeenCalledTimes(1)
    await rendered.unmount()

    const viewer = await renderWithI18n(
      <DockerComposeTab
        stacks={[]}
        stackName=""
        setStackName={() => {}}
        composeYaml=""
        setComposeYaml={() => {}}
        envText=""
        setEnvText={() => {}}
        composePurge={false}
        setComposePurge={() => {}}
        isViewer={true}
        installed={true}
        onRunAction={() => {}}
        onOpenLogs={() => {}}
        onRequestDelete={() => {}}
        onSaveAsTemplate={() => {}}
        onReloadStacks={() => {}}
        confirm={() => {}}
        toast={() => {}}
      />,
    )
    expect(findButtonByText(viewer.container, '一键纳管')).toBeUndefined()
    await viewer.unmount()
  })
})
