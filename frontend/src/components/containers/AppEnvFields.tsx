import { Input, Label } from '@heroui/react'

export interface EnvSchemaField {
  key: string
  label?: string
  default?: string
  secret?: boolean
  required?: boolean
}

export function parseEnvSchema(raw?: string): EnvSchemaField[] {
  if (!raw) return []
  try {
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed.filter((x) => x && typeof x.key === 'string' && x.key.trim() !== '')
  } catch {
    return []
  }
}

export function envTextToMap(text: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const rawLine of text.split('\n')) {
    const ln = rawLine.trim()
    if (!ln || ln.startsWith('#')) continue
    const eq = ln.indexOf('=')
    if (eq > 0) {
      out[ln.slice(0, eq).trim()] = ln.slice(eq + 1).trim()
    }
  }
  return out
}

export function mapToEnvText(m: Record<string, string>): string {
  return Object.entries(m)
    .map(([k, v]) => `${k}=${v}`)
    .join('\n') + (Object.keys(m).length > 0 ? '\n' : '')
}

export function AppEnvFields({
  schema,
  envText,
  onChangeEnvText,
}: {
  schema: EnvSchemaField[]
  envText: string
  onChangeEnvText: (next: string) => void
}) {
  if (schema.length === 0) return null
  const current = envTextToMap(envText)
  const setKey = (key: string, val: string) => {
    const next = { ...current, [key]: val }
    onChangeEnvText(mapToEnvText(next))
  }
  return (
    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 panel-surface p-2.5">
      {schema.map((f) => (
        <div key={f.key}>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
            {f.label || f.key}
            {f.required && <span className="text-red-500 ml-0.5">*</span>}
          </Label>
          <Input
            type={f.secret ? 'password' : 'text'}
            className="mono h-8 w-full"
            placeholder={f.default || f.key}
            value={current[f.key] ?? f.default ?? ''}
            onChange={(e) => setKey(f.key, e.target.value)}
          />
        </div>
      ))}
    </div>
  )
}
