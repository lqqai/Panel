import { describe, expect, it } from 'vitest'
import { evalNodeGrant, evalPerm } from './perm'

describe('RBAC permission helpers', () => {
  it('grants everything to admin and self module to everyone', () => {
    expect(evalPerm(true, {}, 'users', 'write')).toBe(true)
    expect(evalPerm(false, {}, 'self', 'write')).toBe(true)
  })

  it('checks module x action matrix strictly for custom roles', () => {
    const perms = { containers: ['read', 'write'], nodes: ['read'] }
    expect(evalPerm(false, perms, 'containers', 'write')).toBe(true)
    expect(evalPerm(false, perms, 'containers', 'exec')).toBe(false)
    expect(evalPerm(false, perms, 'settings', 'read')).toBe(false)
  })

  it('enforces node grants accurately', () => {
    expect(evalNodeGrant(true, ['local'], 'node_b')).toBe(true)
    expect(evalNodeGrant(false, ['*'], 'node_b')).toBe(true)
    expect(evalNodeGrant(false, ['local'], 'local')).toBe(true)
    expect(evalNodeGrant(false, ['local'], 'node_b')).toBe(false)
  })
})
