import type { ManualBackfillGranularity } from '../types/manual-backfill'

const timeZone = 'Asia/Shanghai'

export function currentRuntimePartition(granularity: ManualBackfillGranularity, now = new Date()) {
  const parts = dateParts(now)
  if (granularity === 'month') return `${parts.year}-${parts.month}`
  if (granularity === 'hour') return `${parts.year}-${parts.month}-${parts.day} ${parts.hour}:00:00`
  return `${parts.year}-${parts.month}-${parts.day}`
}

export function currentExecutionTime(now = new Date()) {
  const parts = dateParts(now)
  return `${parts.year}-${parts.month}-${parts.day} ${parts.hour}:${parts.minute}:${parts.second}`
}

export function buildRuntimeVariables(
  backfillValue: string,
  granularity: ManualBackfillGranularity,
  executionTime = currentExecutionTime()
) {
  const start = parsePartitionValue(backfillValue, granularity)
  const previous = shiftPartition(start, granularity, -1)
  const end = shiftPartition(start, granularity, 1)
  return {
    backfill_time: formatDateTime(start),
    window_start: formatDateTime(start),
    window_end: formatDateTime(end),
    latest_time: executionTime,
    last_fill_time: formatDateTime(previous)
  }
}

function dateParts(value: Date) {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23'
  }).formatToParts(value)
  const byType = new Map(parts.map((part) => [part.type, part.value]))
  return {
    year: byType.get('year') ?? '1970',
    month: byType.get('month') ?? '01',
    day: byType.get('day') ?? '01',
    hour: byType.get('hour') ?? '00',
    minute: byType.get('minute') ?? '00',
    second: byType.get('second') ?? '00'
  }
}

function parsePartitionValue(value: string, granularity: ManualBackfillGranularity) {
  if (granularity === 'month') return new Date(`${value}-01T00:00:00Z`)
  if (granularity === 'hour') return new Date(`${value.replace(' ', 'T')}Z`)
  return new Date(`${value}T00:00:00Z`)
}

function shiftPartition(value: Date, granularity: ManualBackfillGranularity, step: number) {
  const shifted = new Date(value.getTime())
  if (granularity === 'month') shifted.setUTCMonth(shifted.getUTCMonth() + step)
  else if (granularity === 'hour') shifted.setUTCHours(shifted.getUTCHours() + step)
  else shifted.setUTCDate(shifted.getUTCDate() + step)
  return shifted
}

function formatDate(value: Date) {
  return `${value.getUTCFullYear()}-${pad(value.getUTCMonth() + 1)}-${pad(value.getUTCDate())}`
}

function formatDateTime(value: Date) {
  return `${formatDate(value)} ${pad(value.getUTCHours())}:${pad(value.getUTCMinutes())}:${pad(value.getUTCSeconds())}`
}

function pad(value: number) {
  return String(value).padStart(2, '0')
}
