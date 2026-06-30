import type {
  BackfillSensorGranularity,
  BackfillSensorTableDetail,
  BackfillSensorTableFieldOption,
  BackfillSensorTableSummary,
  BackfillSensorTriggerTarget,
  BackfillSensorTriggerType
} from '../../types/backfill-sensors'

export interface BackfillTriggerTargetOption {
  label: string
  value: string
  type: BackfillSensorTriggerType
  name: string
  identifier: string
}

export function normalizeRecentWindowCount(value: number, maxWindows: number) {
  const normalized = Math.trunc(Number(value))
  if (!Number.isFinite(normalized)) {
    return 1
  }
  return Math.min(maxWindows, Math.max(1, normalized))
}

export function toTriggerTargetOption(
  type: BackfillSensorTriggerType,
  target: BackfillSensorTriggerTarget
): BackfillTriggerTargetOption {
  const name = String(target.name ?? target.id ?? '').trim()
  const identifier = String(target.id ?? target.name ?? '').trim()
  return {
    label: name || identifier,
    value: identifier || name,
    type,
    name: name || identifier,
    identifier
  }
}

export function tableOptionsCacheKey(page: number, query: string) {
  return `${Math.max(1, page)}:${query.trim().toLowerCase()}`
}

export function triggerTargetCacheKey(type: BackfillSensorTriggerType, page: number, query: string) {
  return `${type}:${Math.max(1, page)}:${query.trim().toLowerCase()}`
}

export function triggerTargetLookupKey(type: BackfillSensorTriggerType, value: string) {
  return `${type}:${value}`
}

export function mergeSelectedFirst<T extends { id?: string; value?: string }>(selected: T | null, items: T[]) {
  const ordered: T[] = []
  const seen = new Set<string>()
  const selectedKey = selectionKey(selected)
  if (selected && selectedKey) {
    ordered.push(selected)
    seen.add(selectedKey)
  }
  for (const item of items) {
    const itemKey = selectionKey(item)
    if (!itemKey || seen.has(itemKey)) {
      continue
    }
    ordered.push(item)
    seen.add(itemKey)
  }
  return ordered
}

export function formatPaginationLabel(page: number, pageSize: number, total: number, unit: string) {
  if (!total) {
    return `0 ${unit}`
  }
  const start = (page - 1) * pageSize + 1
  const end = Math.min(page * pageSize, total)
  return `${start}-${end} / ${total} ${unit}`
}

export function uniqueGranularities(values: BackfillSensorGranularity[]) {
  const seen = new Set<BackfillSensorGranularity>()
  const ordered: BackfillSensorGranularity[] = []
  for (const value of values) {
    if (seen.has(value)) {
      continue
    }
    seen.add(value)
    ordered.push(value)
  }
  return ordered
}

export function timeFieldOptionLabel(field: BackfillSensorTableFieldOption, detailIsFallback: boolean) {
  const parts = [field.name, field.dataType]
  if (field.isPartitionKey) {
    parts.push('分区键')
  }
  const capability = timeFieldCapabilitySuffix(field, detailIsFallback)
  if (capability) {
    parts.push(capability)
  }
  return parts.join(' · ')
}

export function buildFallbackDetail(table: BackfillSensorTableSummary): BackfillSensorTableDetail & { fallback: boolean } {
  return {
    ...table,
    partitionFields: [],
    timeFields: [],
    defaultDataFileFormat: undefined,
    dataFileStrategySupported: false,
    dataFileStrategyReason: '当前只拿到了兜底表结构信息，无法确认是否支持精确增量读取业务时间字段。',
    fallback: true
  }
}

function selectionKey(item: { id?: string; value?: string } | null) {
  if (!item) {
    return ''
  }
  return String(item.id ?? item.value ?? '').trim()
}

function timeFieldCapabilitySuffix(field: BackfillSensorTableFieldOption, detailIsFallback: boolean) {
  if (detailIsFallback) {
    if (field.isPartitionKey && field.partitionStrategyGranularities.length) {
      return '仅分区可靠'
    }
    return '信息不足'
  }
  if (exactGranularitiesForField(field).length > 0) {
    return ''
  }
  if (field.isPartitionKey && field.partitionStrategyGranularities.length) {
    return '仅分区可靠'
  }
  return '当前不可用'
}

function exactGranularitiesForField(field: BackfillSensorTableFieldOption) {
  return uniqueGranularities([
    ...(field.partitionStrategyGranularities ?? []),
    ...(field.dataFileStrategyGranularities ?? [])
  ])
}
