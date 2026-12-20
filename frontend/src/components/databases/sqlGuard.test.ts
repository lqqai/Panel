import { describe, expect, it } from 'vitest'
import { isReadOnlySQL, nativeVersionsFor } from './sqlGuard'

describe('sqlGuard', () => {
  it('allows pure read-only queries and safe CTEs', () => {
    expect(isReadOnlySQL('SELECT * FROM nodes WHERE name = "DELETE FROM users";')).toBe(true)
    expect(isReadOnlySQL('/* comment */ PRAGMA table_info(users);')).toBe(true)
    expect(isReadOnlySQL('WITH c AS (SELECT 1) SELECT * FROM c')).toBe(true)
  })

  it('blocks multi-statement, unclosed quotes/comments, and mutating statements', () => {
    expect(isReadOnlySQL('SELECT 1; DROP TABLE users;')).toBe(false)
    expect(isReadOnlySQL('WITH d AS (DELETE FROM users RETURNING *) SELECT * FROM d')).toBe(false)
    expect(isReadOnlySQL('SELECT /* unclosed')).toBe(false)
    expect(isReadOnlySQL("SELECT 'unclosed")).toBe(false)
    expect(isReadOnlySQL('UPDATE users SET role="admin"')).toBe(false)
  })

  it('returns native engine versions', () => {
    expect(nativeVersionsFor('postgresql')).toContain('17')
    expect(nativeVersionsFor('mysql')).toContain('8.4')
    expect(nativeVersionsFor('unknown')).toEqual([])
  })
})
