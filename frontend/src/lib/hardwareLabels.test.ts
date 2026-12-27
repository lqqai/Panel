import { describe, expect, it } from 'vitest'
import { formatSensorLabel, formatSensorReadings, formatVirtLabel, virtChipColor } from './hardwareLabels'

const tZh = (zh: string, _en?: string, vars?: Record<string, string | number>) =>
  vars ? zh.replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? `{${k}}`)) : zh

const tEn = (zh: string, en?: string, vars?: Record<string, string | number>) => {
  const tpl = en ?? zh
  return vars ? tpl.replace(/\{(\w+)\}/g, (_, k) => String(vars[k] ?? `{${k}}`)) : tpl
}

describe('hardwareLabels', () => {
  it('translates raw Linux hwmon labels cleanly in Chinese and English', () => {
    expect(formatSensorLabel('temp1_input', 'acpitz', tZh)).toBe('主板温度 1')
    expect(formatSensorLabel('temp1_input', 'acpitz', tEn)).toBe('Motherboard 1')

    expect(formatSensorLabel('Composite', 'nvme', tZh)).toBe('NVMe 综合')
    expect(formatSensorLabel('Composite', 'nvme', tEn)).toBe('NVMe Composite')

    expect(formatSensorLabel('Sensor 1', 'nvme', tZh)).toBe('NVMe 传感器 1')
    expect(formatSensorLabel('Sensor 2', 'nvme', tEn)).toBe('NVMe Sensor 2')

    expect(formatSensorLabel('Package id 0', 'coretemp', tZh)).toBe('CPU 封装 0')
    expect(formatSensorLabel('Package id 0', 'coretemp', tEn)).toBe('CPU Package 0')

    expect(formatSensorLabel('Core 0', 'coretemp', tZh)).toBe('核心 0')
    expect(formatSensorLabel('Core 0', 'coretemp', tEn)).toBe('Core 0')

    expect(formatSensorLabel('Tctl', 'k10temp', tZh)).toBe('CPU 控制')
    expect(formatSensorLabel('Tctl', 'k10temp', tEn)).toBe('CPU Tctl')

    expect(formatSensorLabel('acpitz', '', tZh)).toBe('主板温度')
    expect(formatSensorLabel('acpitz', '', tEn)).toBe('Motherboard')
  })

  it('disambiguates duplicate sensor labels with #1 / #2 suffixes and keeps raw tooltip', () => {
    const raw = [
      { label: 'temp1_input', chip: 'acpitz', temp_c: 27.8 },
      { label: 'Composite', chip: 'nvme', temp_c: 36.9 },
      { label: 'Sensor 1', chip: 'nvme', temp_c: 36.9 },
      { label: 'Composite', chip: 'nvme', temp_c: 40.2 },
    ]
    const zh = formatSensorReadings(raw, tZh)
    expect(zh.map((x) => x.displayLabel)).toEqual([
      '主板温度 1',
      'NVMe 综合 #1',
      'NVMe 传感器 1',
      'NVMe 综合 #2',
    ])
    expect(zh[1].rawLabel).toBe('nvme / Composite')

    const en = formatSensorReadings(raw, tEn)
    expect(en.map((x) => x.displayLabel)).toEqual([
      'Motherboard 1',
      'NVMe Composite #1',
      'NVMe Sensor 1',
      'NVMe Composite #2',
    ])
  })

  it('formats virtualization types and chip colors cleanly', () => {
    expect(formatVirtLabel('dedicated', tZh)).toBe('独立服务器')
    expect(formatVirtLabel('dedicated', tEn)).toBe('Dedicated')
    expect(formatVirtLabel('kvm', tZh)).toBe('KVM 虚拟机')
    expect(formatVirtLabel('lxc', tZh)).toBe('LXC 容器')
    expect(formatVirtLabel('', tZh)).toBe('')
    expect(virtChipColor('dedicated')).toBe('success')
    expect(virtChipColor('kvm')).toBe('accent')
    expect(virtChipColor('docker')).toBe('warning')
  })
})
