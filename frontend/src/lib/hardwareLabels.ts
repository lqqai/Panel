export interface SensorReadingInput {
  label: string
  chip?: string
  temp_c: number
}

export interface FormattedSensor {
  displayLabel: string
  rawLabel: string
  temp_c: number
}

type TFunc = (zh: string, en?: string, vars?: Record<string, string | number>) => string

/**
 * Translate raw Linux hwmon / thermal_zone sensor labels into pure localized names.
 * Falls back cleanly to a readable label while preserving chip/raw name for tooltips.
 */
export function formatSensorLabel(label: string, chip: string | undefined, t: TFunc): string {
  const raw = (label || '').trim()
  const c = (chip || '').trim().toLowerCase()
  const isNvme = c.includes('nvme')
  const isCpu =
    c.includes('coretemp') ||
    c.includes('k10temp') ||
    c.includes('zenpower') ||
    c.includes('cpu_thermal') ||
    c.includes('cpu-thermal')
  const isGpu = c.includes('amdgpu') || c.includes('nouveau') || c.includes('radeon') || c.includes('nvidia')
  const isAcpi = c.includes('acpitz') || c.includes('acpi')
  const isNic = c.includes('iwlwifi') || c.includes('mt7921') || c.includes('r8169') || c.includes('igb') || c.includes('ixgbe')
  const isDrive = c.includes('drivetemp') || c.includes('sata') || c.includes('scsi')
  const isChipset = c.startsWith('pch') || c.startsWith('soc_dts')
  const isBat = c.startsWith('bat')

  if (!raw) {
    if (isNvme) return t('NVMe 温度', 'NVMe Temp')
    if (isCpu) return t('CPU 温度', 'CPU Temp')
    if (isGpu) return t('GPU 温度', 'GPU Temp')
    if (isAcpi) return t('主板温度', 'Motherboard')
    return t('温度传感器', 'Temp Sensor')
  }

  const lower = raw.toLowerCase()

  if (lower === 'composite') {
    return isNvme ? t('NVMe 综合', 'NVMe Composite') : t('综合温度', 'Composite')
  }

  const sensorMatch = /^sensor\s*(\d+)$/i.exec(raw)
  if (sensorMatch) {
    const n = sensorMatch[1]
    return isNvme
      ? t('NVMe 传感器 {n}', 'NVMe Sensor {n}', { n })
      : t('传感器 {n}', 'Sensor {n}', { n })
  }

  const tempMatch = /^temp(\d+)(?:_input)?$/i.exec(raw)
  if (tempMatch) {
    const n = tempMatch[1]
    if (isAcpi) return t('主板温度 {n}', 'Motherboard {n}', { n })
    if (isCpu) return t('CPU 温度 {n}', 'CPU Temp {n}', { n })
    if (isNvme) return t('NVMe 温度 {n}', 'NVMe Temp {n}', { n })
    if (isGpu) return t('GPU 温度 {n}', 'GPU Temp {n}', { n })
    if (isNic) return t('网卡温度 {n}', 'NIC Temp {n}', { n })
    if (isDrive) return t('硬盘温度 {n}', 'Drive Temp {n}', { n })
    if (isChipset) return t('芯片组温度 {n}', 'Chipset Temp {n}', { n })
    if (isBat) return t('电池温度 {n}', 'Battery Temp {n}', { n })
    return t('温度 {n}', 'Temp {n}', { n })
  }

  const pkgMatch = /^package\s*id\s*(\d+)$/i.exec(raw)
  if (pkgMatch) {
    return t('CPU 封装 {n}', 'CPU Package {n}', { n: pkgMatch[1] })
  }

  const coreMatch = /^core\s*(\d+)$/i.exec(raw)
  if (coreMatch) {
    return t('核心 {n}', 'Core {n}', { n: coreMatch[1] })
  }

  if (lower === 'tctl') return t('CPU 控制', 'CPU Tctl')
  if (lower === 'tdie') return t('CPU 核心', 'CPU Tdie')

  const tccdMatch = /^tccd\s*(\d+)$/i.exec(raw)
  if (tccdMatch) {
    return t('CPU CCD {n}', 'CPU CCD {n}', { n: tccdMatch[1] })
  }

  if (lower === 'edge') return t('核心温度', 'Edge')
  if (lower === 'junction' || lower === 'hotspot') return t('热点温度', 'Junction')
  if (lower === 'mem' || lower === 'memory') return t('显存温度', 'Memory')
  if (lower === 'systin') return t('主板温度', 'System')
  if (lower === 'cputin') return t('CPU 表面', 'CPU Surface')
  if (lower.startsWith('auxtin')) return t('辅助温度', 'Auxiliary')
  if (lower === 'x86_pkg_temp') return t('CPU 封装', 'CPU Package')
  if (lower === 'acpitz') return t('主板温度', 'Motherboard')
  if (lower.startsWith('pch_')) return t('芯片组', 'Chipset')

  return raw
}

/**
 * Format a list of hardware sensor readings and disambiguate duplicate display names (#1, #2, ...).
 */
export function formatSensorReadings(sensors: SensorReadingInput[], t: TFunc): FormattedSensor[] {
  const baseList = sensors.map((sn) => {
    const displayLabel = formatSensorLabel(sn.label, sn.chip, t)
    const rawLabel = sn.chip ? `${sn.chip} / ${sn.label}` : sn.label
    return { displayLabel, rawLabel, temp_c: sn.temp_c }
  })

  const totals = new Map<string, number>()
  for (const item of baseList) {
    totals.set(item.displayLabel, (totals.get(item.displayLabel) || 0) + 1)
  }

  const seen = new Map<string, number>()
  return baseList.map((item) => {
    if ((totals.get(item.displayLabel) || 0) > 1) {
      const idx = (seen.get(item.displayLabel) || 0) + 1
      seen.set(item.displayLabel, idx)
      return { ...item, displayLabel: `${item.displayLabel} #${idx}` }
    }
    return item
  })
}

export function formatVirtLabel(virtType: string | undefined, t: TFunc): string {
  const v = (virtType || '').trim().toLowerCase()
  switch (v) {
    case 'dedicated':
      return t('独立服务器', 'Dedicated')
    case 'kvm':
      return t('KVM 虚拟机', 'KVM')
    case 'vmware':
      return t('VMware 虚拟机', 'VMware')
    case 'xen':
      return t('Xen 虚拟机', 'Xen')
    case 'hyperv':
      return t('Hyper-V 虚拟机', 'Hyper-V')
    case 'virtualbox':
      return t('VirtualBox 虚拟机', 'VirtualBox')
    case 'bhyve':
      return t('bhyve 虚拟机', 'bhyve')
    case 'parallels':
      return t('Parallels 虚拟机', 'Parallels')
    case 'lxc':
      return t('LXC 容器', 'LXC')
    case 'openvz':
      return t('OpenVZ 容器', 'OpenVZ')
    case 'docker':
      return t('Docker 容器', 'Docker')
    case 'podman':
      return t('Podman 容器', 'Podman')
    case 'wsl':
      return 'WSL'
    case 'vm':
      return t('虚拟机', 'VM')
    default:
      return ''
  }
}

export function virtChipColor(virtType?: string): 'success' | 'accent' | 'warning' | 'default' {
  const v = (virtType || '').trim().toLowerCase()
  if (v === 'dedicated') return 'success'
  if (['lxc', 'openvz', 'docker', 'podman', 'wsl'].includes(v)) return 'warning'
  if (['kvm', 'vmware', 'xen', 'hyperv', 'virtualbox', 'bhyve', 'parallels', 'vm'].includes(v)) return 'accent'
  return 'default'
}
