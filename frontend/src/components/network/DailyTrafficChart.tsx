import { useEffect, useMemo, useRef, useState } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'

echarts.use([BarChart, LineChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer])

export interface DailyTrafficPoint {
  day_date: string
  rx_bytes: number
  tx_bytes: number
}

function readThemeKey(): string {
  if (typeof document === 'undefined') return 'light|mono|'
  const html = document.documentElement
  const dark = html.classList.contains('dark') || html.getAttribute('data-skin') === 'black' ? 'dark' : 'light'
  const accent = html.getAttribute('data-accent') || 'mono'
  const inline = html.style.getPropertyValue('--chart-1') || ''
  return `${dark}|${accent}|${inline}`
}

function hexToRgba(hex: string, alpha: number): string {
  const clean = hex.trim()
  if (/^#[0-9a-fA-F]{6}$/.test(clean)) {
    const r = parseInt(clean.slice(1, 3), 16)
    const g = parseInt(clean.slice(3, 5), 16)
    const b = parseInt(clean.slice(5, 7), 16)
    return `rgba(${r},${g},${b},${alpha})`
  }
  return `rgba(113,113,122,${alpha})`
}

export function DailyTrafficChart({
  daily,
  chartType,
}: {
  daily: DailyTrafficPoint[]
  chartType: 'bar' | 'line'
}) {
  const { t } = useI18n()
  const hostRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<echarts.ECharts | null>(null)
  const [themeKey, setThemeKey] = useState<string>(() => readThemeKey())

  useEffect(() => {
    const html = document.documentElement
    const obs = new MutationObserver(() => setThemeKey(readThemeKey()))
    obs.observe(html, { attributes: true, attributeFilter: ['class', 'data-skin', 'data-theme', 'data-accent', 'style'] })
    return () => obs.disconnect()
  }, [])

  const ordered = useMemo(
    () => [...daily].sort((a, b) => a.day_date.localeCompare(b.day_date)),
    [daily],
  )

  useEffect(() => {
    const el = hostRef.current
    if (!el) return
    const chart = echarts.init(el, undefined, { renderer: 'canvas' })
    chartRef.current = chart
    const ro = new ResizeObserver(() => {
      chart.resize()
    })
    ro.observe(el)
    return () => {
      ro.disconnect()
      chart.dispose()
      chartRef.current = null
    }
  }, [])

  useEffect(() => {
    const chart = chartRef.current
    if (!chart) return

    const rxLabel = t('下载', 'Download')
    const txLabel = t('上传', 'Upload')
    const totalLabel = t('合计', 'Total')

    const isDark = themeKey.startsWith('dark|')
    const cs = getComputedStyle(document.documentElement)
    const cv = (name: string, fallback: string) => cs.getPropertyValue(name).trim() || fallback
    const textColor = cv('--text-muted', isDark ? '#a1a1aa' : '#52525b')
    const splitColor = isDark ? 'rgba(255,255,255,0.08)' : 'rgba(15,23,42,0.06)'
    const axisColor = cv('--border-strong', isDark ? 'rgba(255,255,255,0.16)' : 'rgba(15,23,42,0.12)')
    const tooltipBg = cv('--bg-elevated', isDark ? '#141416' : '#ffffff')
    const tooltipBorder = cv('--border-strong', isDark ? 'rgba(255,255,255,0.16)' : 'rgba(15,23,42,0.12)')
    const tooltipText = cv('--text', isDark ? '#f4f4f5' : '#0b0b0c')

    const rxColor = cv('--chart-1', isDark ? '#f4f4f5' : '#0b0b0c')
    const txColor = cv('--chart-2', isDark ? '#71717a' : '#a1a1aa')

    const dates = ordered.map((d) => d.day_date.slice(5))
    const fullDates = ordered.map((d) => d.day_date)
    const rxVals = ordered.map((d) => d.rx_bytes)
    const txVals = ordered.map((d) => d.tx_bytes)

    const option: echarts.EChartsCoreOption = {
      animationDuration: 320,
      grid: { left: 10, right: 14, top: 36, bottom: 10, containLabel: true },
      legend: {
        top: 0,
        right: 4,
        itemWidth: 10,
        itemHeight: 10,
        icon: 'roundRect',
        textStyle: { color: textColor, fontSize: 11.5 },
        data: [rxLabel, txLabel],
      },
      tooltip: {
        trigger: 'axis',
        axisPointer: {
          type: chartType === 'bar' ? 'shadow' : 'line',
          lineStyle: { color: axisColor, width: 1 },
          shadowStyle: { color: isDark ? 'rgba(255,255,255,0.04)' : 'rgba(15,23,42,0.035)' },
        },
        backgroundColor: tooltipBg,
        borderColor: tooltipBorder,
        borderWidth: 1,
        textStyle: { color: tooltipText, fontSize: 12 },
        formatter: (params: unknown) => {
          const arr = Array.isArray(params) ? params : []
          if (arr.length === 0) return ''
          const idx = (arr[0] as { dataIndex?: number }).dataIndex ?? 0
          const date = fullDates[idx] || ''
          const rx = rxVals[idx] || 0
          const tx = txVals[idx] || 0
          const rowStyle = 'display:flex;justify-content:space-between;gap:16px;margin-top:3px;font-variant-numeric:tabular-nums;'
          return (
            `<div style="font-weight:600;margin-bottom:4px;font-variant-numeric:tabular-nums">${date}</div>` +
            `<div style="${rowStyle}"><span><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${rxColor};margin-right:6px"></span>${rxLabel}</span><strong>${fmtBytes(rx)}</strong></div>` +
            `<div style="${rowStyle}"><span><span style="display:inline-block;width:8px;height:8px;border-radius:2px;background:${txColor};margin-right:6px"></span>${txLabel}</span><strong>${fmtBytes(tx)}</strong></div>` +
            `<div style="${rowStyle}padding-top:4px;margin-top:5px;border-top:1px solid ${tooltipBorder}"><span>${totalLabel}</span><strong>${fmtBytes(rx + tx)}</strong></div>`
          )
        },
      },
      xAxis: {
        type: 'category',
        data: dates,
        axisLine: { lineStyle: { color: axisColor } },
        axisTick: { show: false },
        axisLabel: { color: textColor, fontSize: 11, margin: 10 },
      },
      yAxis: {
        type: 'value',
        splitNumber: 4,
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { lineStyle: { color: splitColor, type: 'dashed' } },
        axisLabel: {
          color: textColor,
          fontSize: 11,
          formatter: (val: number) => fmtBytes(val),
        },
      },
      series:
        chartType === 'bar'
          ? [
              {
                name: rxLabel,
                type: 'bar',
                stack: 'traffic',
                barMaxWidth: 26,
                itemStyle: { color: rxColor, borderRadius: [0, 0, 3, 3] },
                data: rxVals,
              },
              {
                name: txLabel,
                type: 'bar',
                stack: 'traffic',
                barMaxWidth: 26,
                itemStyle: { color: txColor, borderRadius: [4, 4, 0, 0] },
                data: txVals,
              },
            ]
          : [
              {
                name: rxLabel,
                type: 'line',
                smooth: 0.3,
                showSymbol: ordered.length <= 14,
                symbolSize: 5,
                lineStyle: { color: rxColor, width: 2 },
                itemStyle: { color: rxColor },
                areaStyle: { color: hexToRgba(rxColor, isDark ? 0.14 : 0.10) },
                data: rxVals,
              },
              {
                name: txLabel,
                type: 'line',
                smooth: 0.3,
                showSymbol: ordered.length <= 14,
                symbolSize: 5,
                lineStyle: { color: txColor, width: 2, type: 'dashed' },
                itemStyle: { color: txColor },
                data: txVals,
              },
            ],
    }

    chart.setOption(option, true)
  }, [ordered, chartType, themeKey, t])

  return <div ref={hostRef} className="w-full h-[290px]" />
}
