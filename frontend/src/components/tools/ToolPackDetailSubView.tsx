import React from 'react'
import { Button, Chip, Skeleton } from '@heroui/react'
import { ArrowLeft, Copy, Film, Layers, Package, RefreshCw } from 'lucide-react'
import { copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { PageToolbar, StatusDot, ViewportCard } from '../UiPrimitives'

export function ToolPackDetailSubView(p: {
  pack: 'pt-pack' | 'emby-pack'
  loaded: boolean
  refreshing: boolean
  isViewer: boolean
  installedCount: number
  runningCount: number
  showInternalHint: boolean
  internalURL: string
  internalLabel: string
  extraHint?: string
  guideText?: string
  tiles: React.ReactNode[]
  onBack: () => void
  onRefresh: () => void
  onDeployAll: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const isPt = p.pack === 'pt-pack'
  return (
    <>
      <PageToolbar>
        <div className="flex flex-wrap items-center gap-2.5 min-w-0">
          <Button size="sm" variant="outline" onPress={p.onBack}>
            <ArrowLeft className="w-3.5 h-3.5" />
            {t('返回', 'Back')}
          </Button>
          <div className="flex items-center gap-2 min-w-0">
            <div className="w-7 h-7 rounded-lg bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0 text-[var(--text)]">
              {isPt ? <Package className="w-3.5 h-3.5" /> : <Film className="w-3.5 h-3.5" />}
            </div>
            <span className="text-[14px] font-semibold tracking-tight truncate">
              {isPt ? t('懒人PT工具包', 'Lazy PT Toolkit') : t('Emby + 115 直连', 'Emby + 115 Direct')}
            </span>
            <Chip size="sm" variant="soft" className="mono gap-1.5 shrink-0">
              <StatusDot
                ok={p.runningCount > 0 && (p.installedCount === 1 || p.runningCount === 2)}
                warn={p.installedCount > 0 && ((p.installedCount === 1 && p.runningCount === 0) || (p.installedCount === 2 && p.runningCount < 2))}
              />
              <span>{p.installedCount}/2 {t('已安装', 'installed')}</span>
            </Chip>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="outline" isDisabled={p.refreshing} onPress={p.onRefresh}>
            <RefreshCw className={`w-3.5 h-3.5 ${p.refreshing ? 'animate-spin' : ''}`} />
            {t('刷新', 'Refresh')}
          </Button>
          {!p.isViewer && (
            <Button size="sm" variant="primary" onPress={p.onDeployAll}>
              <Layers className="w-3.5 h-3.5" />
              {p.installedCount === 0 ? t('一键部署', 'Deploy All') : t('组合部署', 'Combo Deploy')}
            </Button>
          )}
        </div>
      </PageToolbar>

      <ViewportCard bodyClassName="p-4 flex flex-col gap-3">
        {!p.loaded ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3 content-start">
            <Skeleton className="h-[164px] rounded-xl" />
            <Skeleton className="h-[164px] rounded-xl" />
          </div>
        ) : (
          <>
            {p.showInternalHint && (
              <div className="rounded-xl bg-[var(--surface-2)]/60 border border-[var(--border)] px-3.5 py-2.5 flex flex-col gap-2 text-[12px]">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-[var(--text-muted)]">{p.internalLabel}</span>
                  <div className="flex flex-wrap items-center gap-3">
                    <button
                      type="button"
                      onClick={async () => {
                        await copyText(p.internalURL)
                        p.toast(isPt ? t('已复制下载器内网地址', 'Copied downloader URL') : t('已复制 Emby 内网地址', 'Copied internal Emby URL'))
                      }}
                      className="mono text-[11px] inline-flex items-center gap-1.5 hover:underline cursor-pointer"
                    >
                      <span>{p.internalURL}</span>
                      <Copy className="w-3 h-3" />
                    </button>
                    {p.extraHint && <span className="mono text-[11px] text-[var(--text-subtle)]">{p.extraHint}</span>}
                  </div>
                </div>
                {p.guideText && <div className="text-[11px] text-[var(--text-subtle)] leading-relaxed">{p.guideText}</div>}
              </div>
            )}
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3 content-start">
              {p.tiles}
            </div>
          </>
        )}
      </ViewportCard>
    </>
  )
}
