import { useState } from 'react'
import { Package } from 'lucide-react'

export const BUNDLED_APP_ICONS = new Set([
  'adguard-home',
  'alist',
  'beszel',
  'caddy',
  'freshrss',
  'gitea',
  'halo',
  'immich',
  'jellyfin',
  'memos',
  'minio',
  'mysql',
  'n8n',
  'navidrome',
  'nextcloud',
  'nezha',
  'nginx',
  'npm',
  'openresty',
  'paperless-ngx',
  'pgvector',
  'portainer',
  'postgres',
  'qbittorrent',
  'redis',
  'sing-box',
  'syncthing',
  'transmission',
  'uptime-kuma',
  'vaultwarden',
  'wordpress',
  'xray',
])

export function resolveAppIconSrc(slug?: string, icon?: string): string | null {
  const rawIcon = (icon || '').trim()
  if (rawIcon.startsWith('/app-icons/') || rawIcon.startsWith('data:image/svg+xml')) {
    return rawIcon
  }
  const cleanSlug = (slug || '').trim().toLowerCase()
  if (cleanSlug && BUNDLED_APP_ICONS.has(cleanSlug)) {
    return `/app-icons/${cleanSlug}.svg`
  }
  return null
}

export function AppIcon({
  slug,
  icon,
  name,
  size = 'md',
}: {
  slug?: string
  icon?: string
  name: string
  size?: 'sm' | 'md' | 'lg'
}) {
  const [failed, setFailed] = useState(false)
  const src = failed ? null : resolveAppIconSrc(slug, icon)
  const boxClass =
    size === 'sm'
      ? 'w-8 h-8 rounded-lg p-1.5'
      : size === 'lg'
        ? 'w-11 h-11 rounded-2xl p-2'
        : 'w-9 h-9 rounded-xl p-1.5'

  return (
    <div
      className={`${boxClass} app-icon-box flex items-center justify-center shrink-0 overflow-hidden`}
    >
      {src ? (
        <img
          src={src}
          alt={name}
          className="w-full h-full object-contain"
          loading="lazy"
          onError={() => setFailed(true)}
        />
      ) : (
        <Package className="w-4 h-4 text-[var(--text-muted)]" />
      )}
    </div>
  )
}
