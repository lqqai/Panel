import { describe, expect, it } from 'vitest'
import {
  activeRuntimeLabel,
  filterRows,
  formatAge,
  isK3sVersion,
  isK8sName,
  isK8sNamespace,
  isStackName,
  isSwarmRef,
  parseEnvLines,
  parseReplicaInput,
  podTone,
  preferenceOptions,
  replicaTone,
  runtimeReasonText,
  taskTone,
  updateStateTone,
  visibleOrchestratorTabs,
} from './orchestratorHelpers'
import type { RuntimeEntry, RuntimeInfo } from './orchestratorTypes'

const features = { containers: true, images: true, volumes: true, networks: true, compose: true, swarm: false, pods: false, generate_systemd: false, quadlet: false }
const docker: RuntimeEntry = { name: 'docker', installed: true, available: true, version: '26.1.4', rootless: false, features }
const podman: RuntimeEntry = { name: 'podman', installed: true, available: false, rootless: false, features, reason_code: 'socket_not_active' }

function info(over: Partial<RuntimeInfo> = {}): RuntimeInfo {
  return {
    os: 'linux',
    supported: true,
    preference: 'auto',
    active: 'docker',
    active_available: true,
    fallback: false,
    runtimes: [docker, podman],
    swarm: { installed: true, available: true, state: 'inactive', is_manager: false, nodes: 0, managers: 0 },
    k3s: { supported: true, installed: false, reachable: false },
    ...over,
  }
}

const t = (zh: string, en?: string) => en ?? zh

describe('visibleOrchestratorTabs', () => {
  it('hides every tab until the node runs the orchestrator', () => {
    expect(visibleOrchestratorTabs(null)).toEqual({ swarm: false, k3s: false })
    expect(visibleOrchestratorTabs(info())).toEqual({ swarm: false, k3s: false })
  })
  it('shows swarm for active/locked/pending/error states only', () => {
    for (const state of ['active', 'locked', 'pending', 'error']) {
      const i = info({ swarm: { installed: true, available: true, state, is_manager: true, nodes: 1, managers: 1 } })
      expect(visibleOrchestratorTabs(i).swarm).toBe(true)
    }
    for (const state of ['inactive', 'unavailable', 'unsupported']) {
      const i = info({ swarm: { installed: true, available: true, state, is_manager: false, nodes: 0, managers: 0 } })
      expect(visibleOrchestratorTabs(i).swarm).toBe(false)
    }
  })
  it('shows k3s only for installed server nodes', () => {
    expect(visibleOrchestratorTabs(info({ k3s: { supported: true, installed: true, role: 'server', reachable: true } })).k3s).toBe(true)
    expect(visibleOrchestratorTabs(info({ k3s: { supported: true, installed: true, role: 'agent', reachable: false } })).k3s).toBe(false)
    expect(visibleOrchestratorTabs(info({ k3s: { supported: false, installed: true, role: 'server', reachable: false } })).k3s).toBe(false)
  })
})

describe('input parsing', () => {
  it('parses replica counts strictly', () => {
    expect(parseReplicaInput('3')).toBe(3)
    expect(parseReplicaInput(' 0 ')).toBe(0)
    expect(parseReplicaInput('1000')).toBe(1000)
    for (const bad of ['', '-1', '1.5', '1001', 'abc', '3; rm', '10000']) expect(parseReplicaInput(bad)).toBeNull()
  })
  it('validates kubernetes and swarm names', () => {
    expect(isK8sNamespace('kube-system')).toBe(true)
    expect(isK8sNamespace('Kube')).toBe(false)
    expect(isK8sNamespace('-x')).toBe(false)
    expect(isK8sName('web-1.example')).toBe(true)
    expect(isK8sName('a b')).toBe(false)
    expect(isSwarmRef('web_nginx')).toBe(true)
    expect(isSwarmRef('-x')).toBe(false)
    expect(isStackName('web-1')).toBe(true)
    expect(isStackName('web.1')).toBe(false)
    expect(isK3sVersion('')).toBe(true)
    expect(isK3sVersion('v1.30.4+k3s1')).toBe(true)
    expect(isK3sVersion('1.30')).toBe(false)
    expect(isK3sVersion('v1.30.4; ls')).toBe(false)
  })
  it('parses env lines and reports invalid keys', () => {
    const r = parseEnvLines('# c\nTAG=1.2\n\nBAD KEY=1\nNOEQ\nEMPTY=\r\n')
    expect(r.env).toEqual(['TAG=1.2', 'EMPTY='])
    expect(r.invalid).toEqual(['BAD KEY', 'NOEQ'])
  })
})

describe('status tones', () => {
  it('maps replicas', () => {
    expect(replicaTone(3, 3)).toBe('ok')
    expect(replicaTone(1, 3)).toBe('warn')
    expect(replicaTone(0, 0)).toBe('muted')
  })
  it('maps pod status', () => {
    expect(podTone('Running')).toBe('ok')
    expect(podTone('Completed')).toBe('ok')
    expect(podTone('Pending')).toBe('warn')
    expect(podTone('Init:0/1')).toBe('warn')
    expect(podTone('Init:CrashLoopBackOff')).toBe('bad')
    expect(podTone('CrashLoopBackOff')).toBe('bad')
    expect(podTone('ImagePullBackOff')).toBe('bad')
    expect(podTone('')).toBe('muted')
  })
  it('maps swarm update and task states', () => {
    expect(updateStateTone('completed')).toBe('ok')
    expect(updateStateTone('updating')).toBe('warn')
    expect(updateStateTone('paused')).toBe('bad')
    expect(updateStateTone(undefined)).toBe('muted')
    expect(taskTone('Running 5 minutes ago', 'Running')).toBe('ok')
    expect(taskTone('Failed 2 minutes ago', 'Running')).toBe('bad')
    expect(taskTone('Failed 2 minutes ago', 'Shutdown')).toBe('muted')
    expect(taskTone('Preparing 1 second ago', 'Running')).toBe('warn')
  })
})

describe('formatting', () => {
  it('formats compact ages', () => {
    const now = 100_000_000
    expect(formatAge(undefined, now)).toBe('-')
    expect(formatAge(now - 30, now)).toBe('30s')
    expect(formatAge(now - 600, now)).toBe('10m')
    expect(formatAge(now - 7200, now)).toBe('2h')
    expect(formatAge(now - 86400 * 3, now)).toBe('3d')
    expect(formatAge(now - 86400 * 90, now)).toBe('3mo')
    expect(formatAge(now + 100, now)).toBe('0s')
  })
  it('filters rows case-insensitively across picked fields', () => {
    const rows = [{ n: 'Web', i: 'nginx' }, { n: 'db', i: 'postgres' }]
    expect(filterRows(rows, '', (r) => [r.n, r.i])).toHaveLength(2)
    expect(filterRows(rows, 'NGI', (r) => [r.n, r.i])).toEqual([rows[0]])
    expect(filterRows(rows, 'zzz', (r) => [r.n, r.i])).toEqual([])
  })
})

describe('runtime labels', () => {
  it('describes the active runtime', () => {
    expect(activeRuntimeLabel(null)).toBe('')
    expect(activeRuntimeLabel(info())).toBe('Docker 26.1.4')
    const pm: RuntimeEntry = { ...podman, available: true, version: '4.9.3', rootless: true }
    expect(activeRuntimeLabel(info({ active: 'podman', runtimes: [docker, pm] }))).toBe('Podman 4.9.3 (rootless)')
    expect(activeRuntimeLabel(info({ active: 'podman' }))).toBe('Podman')
  })
  it('flags undetected runtimes in the preference list', () => {
    const opts = preferenceOptions(info(), t)
    expect(opts.map((o) => o.value)).toEqual(['auto', 'docker', 'podman'])
    expect(opts[1].label).toBe('Docker')
    expect(opts[2].label).toContain('not detected')
  })
  it('translates reason codes', () => {
    expect(runtimeReasonText('socket_not_active', t)).toContain('podman.socket')
    expect(runtimeReasonText('agent_only', t)).toContain('agent')
    expect(runtimeReasonText('unknown_code', t)).toBe('')
    expect(runtimeReasonText(undefined, t)).toBe('')
  })
})
