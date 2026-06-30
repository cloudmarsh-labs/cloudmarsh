import type {
  BackfillSensorGranularity,
  BackfillSensorIntervalUnit,
  BackfillSensorRangeType,
  BackfillSensorStatus,
  BackfillSensorStrategy
} from '../../types/backfill-sensors'

interface BackfillSensorRangeSummaryInput {
  rangeType: BackfillSensorRangeType
  granularity: BackfillSensorGranularity
  recentWindowCount?: number
  specificTimeValues?: string[]
  timeRangeStart?: string
  timeRangeEnd?: string
}

export function backfillSensorGranularityLabel(value: BackfillSensorGranularity) {
  if (value === 'month') return '月'
  if (value === 'hour') return '小时'
  return '天'
}

export function backfillSensorGranularityLevelLabel(value: BackfillSensorGranularity) {
  if (value === 'month') return '月级'
  if (value === 'hour') return '小时级'
  return '天级'
}

export function backfillSensorStatusLabel(value: BackfillSensorStatus) {
  if (value === 'active') return '运行中'
  if (value === 'paused') return '已暂停'
  return '异常'
}

export function backfillSensorStatusColor(value: BackfillSensorStatus) {
  if (value === 'active') return 'green'
  if (value === 'paused') return 'default'
  return 'red'
}

export function backfillSensorStrategyLabel(value: BackfillSensorStrategy) {
  return value === 'partition' ? '分区提交' : '增量文件'
}

export function backfillSensorScanIntervalLabel(seconds: number) {
  if (!Number.isFinite(seconds) || seconds <= 0) {
    return '1 小时'
  }
  if (seconds % 86400 === 0) {
    const days = seconds / 86400
    return `${days} 天`
  }
  if (seconds % 3600 === 0) {
    return `${seconds / 3600} 小时`
  }
  if (seconds % 60 === 0) {
    return `${seconds / 60} 分钟`
  }
  return `${seconds} 秒`
}

export function backfillSensorIntervalLabel(value: number, unit: BackfillSensorIntervalUnit) {
  const normalizedValue = Math.max(1, Math.trunc(Number(value) || 1))
  if (unit === 'month') return `${normalizedValue} 月`
  if (unit === 'day') return `${normalizedValue} 天`
  return `${normalizedValue} 小时`
}

export function backfillSensorIntervalSeconds(value: number, unit: BackfillSensorIntervalUnit) {
  const normalizedValue = Math.max(1, Math.trunc(Number(value) || 1))
  if (unit === 'month') return normalizedValue * 30 * 24 * 3600
  if (unit === 'day') return normalizedValue * 24 * 3600
  return normalizedValue * 3600
}

export function deriveBackfillSensorInterval(seconds: number): {
  value: number
  unit: BackfillSensorIntervalUnit
} {
  const normalizedSeconds = Math.max(3600, Math.trunc(Number(seconds) || 3600))
  const monthSeconds = 30 * 24 * 3600
  if (normalizedSeconds % monthSeconds === 0) {
    return { value: normalizedSeconds / monthSeconds, unit: 'month' }
  }
  if (normalizedSeconds % (24 * 3600) === 0) {
    return { value: normalizedSeconds / (24 * 3600), unit: 'day' }
  }
  const hours = Math.max(1, Math.ceil(normalizedSeconds / 3600))
  return { value: hours, unit: 'hour' }
}

export function buildBackfillSensorRangeSummary(input: BackfillSensorRangeSummaryInput) {
  if (input.rangeType === 'specific_times') {
    const values = uniqueNonEmpty(input.specificTimeValues ?? [])
    if (values.length === 0) {
      return '未配置时间点'
    }
    if (values.length === 1) {
      return `指定时间 ${values[0]}`
    }
    return `指定 ${values.length} 个时间点`
  }

  if (input.rangeType === 'time_range') {
    const start = String(input.timeRangeStart ?? '').trim()
    const end = String(input.timeRangeEnd ?? '').trim()
    if (!start && !end) {
      return '未配置时间范围'
    }
    if (!start || start === end) {
      return end || start
    }
    if (!end) {
      return start
    }
    return `${start} 至 ${end}`
  }

  const count = Math.max(1, Math.trunc(Number(input.recentWindowCount ?? 3) || 3))
  return `最近 ${count} 个${backfillSensorGranularityLevelLabel(input.granularity)}历史窗口`
}

function uniqueNonEmpty(values: string[]) {
  const seen = new Set<string>()
  const ordered: string[] = []
  for (const value of values) {
    const trimmed = value.trim()
    if (!trimmed || seen.has(trimmed)) {
      continue
    }
    seen.add(trimmed)
    ordered.push(trimmed)
  }
  return ordered.sort()
}
