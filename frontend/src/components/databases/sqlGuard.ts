export interface DBServer {
  id: string
  name: string
  engine: string
  deploy_mode: string
  host: string
  port: number
  admin_user: string
  image?: string
  service_name?: string
  status: string
}

export interface HostDBEnv {
  os_id: string
  os_name: string
  version_id: string
  codename: string
  family: string
  pkg_manager: string
  has_systemd: boolean
  has_docker: boolean
  native_ready: boolean
  reason?: string
}

export function nativeVersionsFor(engine: string): string[] {
  switch (engine) {
    case 'postgresql':
      return ['17', '16', '15']
    case 'mysql':
      return ['8.4', '8.0']
    case 'mariadb':
      return ['11.4', '10.11']
    case 'redis':
      return ['latest']
    default:
      return []
  }
}

const READ_ONLY_SQL_HEADS = new Set(['SELECT', 'SHOW', 'DESCRIBE', 'DESC', 'EXPLAIN', 'PRAGMA'])
const MUTATING_CTE_KEYWORDS = new Set([
  'INSERT',
  'UPDATE',
  'DELETE',
  'DROP',
  'ALTER',
  'CREATE',
  'TRUNCATE',
  'GRANT',
  'REVOKE',
  'COPY',
  'CALL',
  'DO',
  'REPLACE',
  'MERGE',
])

export function stripSQLCommentsAndStrings(q: string): { clean: string; ok: boolean } {
  const out: string[] = []
  const n = q.length
  for (let i = 0; i < n; ) {
    const c = q[i]
    if (c === '-' && i + 1 < n && q[i + 1] === '-') {
      i += 2
      while (i < n && q[i] !== '\n') i++
      out.push(' ')
      continue
    }
    if (c === '#') {
      i++
      while (i < n && q[i] !== '\n') i++
      out.push(' ')
      continue
    }
    if (c === '/' && i + 1 < n && q[i + 1] === '*') {
      i += 2
      let closed = false
      while (i + 1 < n) {
        if (q[i] === '*' && q[i + 1] === '/') {
          i += 2
          closed = true
          break
        }
        i++
      }
      if (!closed) return { clean: '', ok: false }
      out.push(' ')
      continue
    }
    if (c === "'" || c === '"' || c === '`') {
      const quote = c
      i++
      let closed = false
      while (i < n) {
        if (q[i] === '\\' && i + 1 < n) {
          i += 2
          continue
        }
        if (q[i] === quote) {
          if (i + 1 < n && q[i + 1] === quote) {
            i += 2
            continue
          }
          i++
          closed = true
          break
        }
        i++
      }
      if (!closed) return { clean: '', ok: false }
      out.push(' ')
      continue
    }
    out.push(c)
    i++
  }
  return { clean: out.join('').trim(), ok: true }
}

export function isReadOnlySQL(q: string): boolean {
  const { clean, ok } = stripSQLCommentsAndStrings(q)
  if (!ok) return false
  const trimmed = clean.replace(/;$/, '').trim()
  if (!trimmed) return true
  if (trimmed.includes(';')) return false
  const fields = trimmed.toUpperCase().split(/\s+/)
  if (fields.length === 0) return true
  if (READ_ONLY_SQL_HEADS.has(fields[0])) return true
  if (fields[0] === 'WITH') {
    for (let i = 1; i < fields.length; i++) {
      const tok = fields[i].replace(/^[(),]+|[(),]+$/g, '')
      if (MUTATING_CTE_KEYWORDS.has(tok)) return false
    }
    return true
  }
  return false
}
