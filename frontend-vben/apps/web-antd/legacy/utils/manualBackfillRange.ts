// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import type { ManualBackfillGranularity } from '../types/manual-backfill'

export const MANUAL_BACKFILL_MAX_INSTANCES = 31

export interface ManualBackfillRangePreview {
  values: string[]
  exceedsLimit: boolean
}

export function buildManualBackfillRange(
  start: string,
  end: string,
  granularity: ManualBackfillGranularity,
  limit = MANUAL_BACKFILL_MAX_INSTANCES
): ManualBackfillRangePreview {
  const startDate = parseValue(start, granularity)
  const endDate = parseValue(end, granularity)
  if (!startDate || !endDate || startDate.getTime() > endDate.getTime()) {
    return { values: [], exceedsLimit: false }
  }

  const values: string[] = []
  let current = startDate
  while (current.getTime() <= endDate.getTime()) {
    if (values.length >= limit) {
      return { values, exceedsLimit: true }
    }
    values.push(formatValue(current, granularity))
    current = addUnit(current, granularity)
  }
  return { values, exceedsLimit: false }
}

export function manualBackfillValueFormat(granularity: ManualBackfillGranularity) {
  if (granularity === 'month') return 'YYYY-MM'
  if (granularity === 'hour') return 'YYYY-MM-DD HH:00:00'
  return 'YYYY-MM-DD'
}

function parseValue(value: string, granularity: ManualBackfillGranularity) {
  const trimmed = value.trim()
  if (!trimmed) return null

  const dateAndTime = trimmed.split(' ')
  const dateParts = dateAndTime[0]?.split('-').map(Number) ?? []
  if (dateParts.length < 2 || dateParts.some((part) => !Number.isFinite(part))) return null

  const year = dateParts[0]
  const month = dateParts[1]
  const day = granularity === 'month' ? 1 : dateParts[2]
  if (!year || !month || !day) return null

  let hour = 0
  if (granularity === 'hour') {
    const timeParts = (dateAndTime[1] ?? '').split(':').map(Number)
    hour = timeParts[0]
    if (!Number.isFinite(hour)) return null
  }

  const parsed = new Date(year, month - 1, day, hour, 0, 0, 0)
  if (
    parsed.getFullYear() !== year ||
    parsed.getMonth() !== month - 1 ||
    parsed.getDate() !== day ||
    parsed.getHours() !== hour
  ) {
    return null
  }
  return parsed
}

function addUnit(value: Date, granularity: ManualBackfillGranularity) {
  const next = new Date(value.getTime())
  if (granularity === 'month') next.setMonth(next.getMonth() + 1)
  else if (granularity === 'hour') next.setHours(next.getHours() + 1)
  else next.setDate(next.getDate() + 1)
  return next
}

function formatValue(value: Date, granularity: ManualBackfillGranularity) {
  const date = [value.getFullYear(), pad(value.getMonth() + 1), pad(value.getDate())].join('-')
  if (granularity === 'month') return date.slice(0, 7)
  if (granularity === 'hour') return `${date} ${pad(value.getHours())}:00:00`
  return date
}

function pad(value: number) {
  return String(value).padStart(2, '0')
}
