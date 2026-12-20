import { describe, expect, it } from 'vitest'
import {
  formatShellArgs,
  isPurgeableMount,
  labelsToLines,
  linesToLabels,
  nextCloneName,
  splitShellArgs,
} from './containerHelpers'

describe('containerHelpers', () => {
  it('blocks dangerous system roots and read-only mounts from purge', () => {
    expect(isPurgeableMount({ type: 'bind', source: '/', target: '/host', read_only: false })).toBe(false)
    expect(isPurgeableMount({ type: 'bind', source: '/opt/panel', target: '/p', read_only: false })).toBe(false)
    expect(isPurgeableMount({ type: 'bind', source: '/var/run/docker.sock', target: '/var/run/docker.sock', read_only: false })).toBe(false)
    expect(isPurgeableMount({ type: 'bind', source: '/opt/app/data', target: '/data', read_only: true })).toBe(false)
    expect(isPurgeableMount({ type: 'bind', source: '/opt/app/data', target: '/data', read_only: false })).toBe(true)
    expect(isPurgeableMount({ type: 'volume', source: 'app_data', target: '/data', read_only: false })).toBe(true)
  })

  it('parses and formats shell arguments with quotes and escapes', () => {
    const parsed = splitShellArgs(`--flag "hello world" 'a b' foo\\ bar`)
    expect(parsed).toEqual(['--flag', 'hello world', 'a b', 'foo bar'])
    expect(formatShellArgs(parsed)).toBe('--flag "hello world" "a b" "foo bar"')
  })

  it('converts labels bidirectionally and computes unique clone names', () => {
    const text = labelsToLines({ b: '2', a: '1=x' })
    expect(text).toBe('a=1=x\nb=2')
    expect(linesToLabels(text)).toEqual({ a: '1=x', b: '2' })

    const existing = [
      { id: '1', name: 'nginx', image: 'nginx', state: 'running', status: 'up', ports: '' },
      { id: '2', name: 'nginx-copy', image: 'nginx', state: 'running', status: 'up', ports: '' },
    ]
    expect(nextCloneName('nginx', existing)).toBe('nginx-copy-2')
  })
})
