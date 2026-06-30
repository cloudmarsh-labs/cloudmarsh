import { BACKFILL_SENSOR_MAX_WINDOWS } from '../../types/backfill-sensors'
import type { BackfillSensorGranularity, BackfillSensorRangeType } from '../../types/backfill-sensors'

interface BackfillSensorRangeDraftLike {
  rangeType: BackfillSensorRangeType
  recentWindowCount?: number
  specificTimeValues?: string[]
  timeRangeStart?: string
  timeRangeEnd?: string
}

export interface BackfillSensorRangeValidationResult {
  valid: boolean
  message: string
  normalizedSpecificTimeValues: string[]
}

interface ParsedTimeBucket {
  comparableValue: number
  date: Date
  year: number
  month: number
}

export function validateBackfillSensorRange(
  draft: BackfillSensorRangeDraftLike,
  granularity: BackfillSensorGranularity
): BackfillSensorRangeValidationResult {
  const rangeType = draft.rangeType ?? 'recent_windows'
  const normalizedSpecificTimeValues = normalizeSpecificTimeValues(draft.specificTimeValues)

  if (rangeType === 'recent_windows') {
    const recentWindowCount = Number(draft.recentWindowCount)
    if (!Number.isInteger(recentWindowCount) || recentWindowCount < 1 || recentWindowCount > BACKFILL_SENSOR_MAX_WINDOWS) {
      return invalid(`最近时间窗口请输入 1 到 ${BACKFILL_SENSOR_MAX_WINDOWS} 之间的整数。`, normalizedSpecificTimeValues)
    }
    return valid(normalizedSpecificTimeValues)
  }

  if (rangeType === 'specific_times') {
    if (!normalizedSpecificTimeValues.length) {
      return invalid('请至少填写一个业务时间值。', normalizedSpecificTimeValues)
    }
    if (normalizedSpecificTimeValues.length > BACKFILL_SENSOR_MAX_WINDOWS) {
      return invalid(`业务时间值数量不能超过 ${BACKFILL_SENSOR_MAX_WINDOWS}。`, normalizedSpecificTimeValues)
    }
    if (normalizedSpecificTimeValues.length !== new Set(normalizedSpecificTimeValues).size) {
      return invalid('指定业务时间不能重复。', normalizedSpecificTimeValues)
    }

    const invalidValue = normalizedSpecificTimeValues.find((value) => !parseTimeBucket(value, granularity))
    if (invalidValue) {
      return invalid(invalidTimeMessage(granularity), normalizedSpecificTimeValues)
    }

    return valid(normalizedSpecificTimeValues)
  }

  const timeRangeStart = String(draft.timeRangeStart ?? '').trim()
  const timeRangeEnd = String(draft.timeRangeEnd ?? '').trim()
  if (!timeRangeStart || !timeRangeEnd) {
    return invalid('请填写起始时间和结束时间。', normalizedSpecificTimeValues)
  }

  const start = parseTimeBucket(timeRangeStart, granularity)
  const end = parseTimeBucket(timeRangeEnd, granularity)
  if (!start || !end) {
    return invalid(invalidTimeMessage(granularity), normalizedSpecificTimeValues)
  }
  if (start.comparableValue > end.comparableValue) {
    return invalid('结束时间不能早于起始时间。', normalizedSpecificTimeValues)
  }
  const bucketCount = countRangeBuckets(start, end, granularity)
  if (bucketCount > BACKFILL_SENSOR_MAX_WINDOWS) {
    return invalid(`时间窗口数量不能超过 ${BACKFILL_SENSOR_MAX_WINDOWS}。`, normalizedSpecificTimeValues)
  }

  return valid(normalizedSpecificTimeValues)
}

function normalizeSpecificTimeValues(values?: string[]) {
  if (!Array.isArray(values)) {
    return []
  }
  return values
    .map((value) => String(value ?? '').trim())
    .filter(Boolean)
}

function valid(normalizedSpecificTimeValues: string[]): BackfillSensorRangeValidationResult {
  return {
    valid: true,
    message: '',
    normalizedSpecificTimeValues
  }
}

function invalid(
  message: string,
  normalizedSpecificTimeValues: string[]
): BackfillSensorRangeValidationResult {
  return {
    valid: false,
    message,
    normalizedSpecificTimeValues
  }
}

function invalidTimeMessage(granularity: BackfillSensorGranularity) {
  if (granularity === 'month') {
    return '请按 YYYY-MM 这样的月份格式填写业务时间。'
  }
  if (granularity === 'hour') {
    return '请按 YYYY-MM-DD HH:00:00 这样的整点格式填写业务时间。'
  }
  return '请按 YYYY-MM-DD 这样的日期格式填写业务时间。'
}

function parseTimeBucket(
  value: string,
  granularity: BackfillSensorGranularity
): ParsedTimeBucket | null {
  if (granularity === 'month') {
    const matched = /^(\d{4})-(\d{2})$/.exec(value)
    if (!matched) {
      return null
    }
    const year = Number(matched[1])
    const month = Number(matched[2])
    if (!Number.isInteger(year) || month < 1 || month > 12) {
      return null
    }
    const date = new Date(Date.UTC(year, month - 1, 1, 0, 0, 0, 0))
    return {
      comparableValue: year * 100 + month,
      date,
      year,
      month
    }
  }

  if (granularity === 'hour') {
    const matched = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})$/.exec(value)
    if (!matched) {
      return null
    }
    const year = Number(matched[1])
    const month = Number(matched[2])
    const day = Number(matched[3])
    const hour = Number(matched[4])
    const minute = Number(matched[5])
    const second = Number(matched[6])
    if (minute !== 0 || second !== 0 || hour < 0 || hour > 23) {
      return null
    }
    return parseCalendarValue(year, month, day, hour)
  }

  const matched = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!matched) {
    return null
  }
  const year = Number(matched[1])
  const month = Number(matched[2])
  const day = Number(matched[3])
  return parseCalendarValue(year, month, day)
}

function parseCalendarValue(year: number, month: number, day: number, hour = 0): ParsedTimeBucket | null {
  if (
    !Number.isInteger(year)
    || !Number.isInteger(month)
    || !Number.isInteger(day)
    || month < 1
    || month > 12
    || day < 1
    || day > 31
  ) {
    return null
  }

  const date = new Date(Date.UTC(year, month - 1, day, hour, 0, 0, 0))
  if (
    date.getUTCFullYear() !== year
    || date.getUTCMonth() !== month - 1
    || date.getUTCDate() !== day
    || date.getUTCHours() !== hour
  ) {
    return null
  }

  return {
    comparableValue: date.getTime(),
    date,
    year,
    month
  }
}

function countRangeBuckets(
  start: ParsedTimeBucket,
  end: ParsedTimeBucket,
  granularity: BackfillSensorGranularity
) {
  if (granularity === 'month') {
    return (end.year - start.year) * 12 + (end.month - start.month) + 1
  }
  const stepMs = granularity === 'hour' ? 60 * 60 * 1000 : 24 * 60 * 60 * 1000
  return Math.floor((end.date.getTime() - start.date.getTime()) / stepMs) + 1
}
