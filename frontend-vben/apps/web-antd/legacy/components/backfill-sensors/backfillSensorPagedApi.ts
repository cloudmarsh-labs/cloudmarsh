import { clearSession, authState } from '../../auth'
import { api, type ApiRequestError } from '../../api/client'
import { isMockApiEnabled, mockApi } from '../../api/mock'
import type { DAGWorkflow, SyncJob } from '../../types/domain'
import type {
  BackfillSensorEvent,
  BackfillSensorEventTriggerTargetDetail,
  BackfillSensorEventTimeWindow,
  BackfillSensorGranularity,
  BackfillSensorTableSummary,
  BackfillSensorTriggerTarget,
  BackfillSensorTriggerType
} from '../../types/backfill-sensors'

const API_BASE = '/api/v1'

type RawBackfillSensorEventTimeWindow = Partial<BackfillSensorEventTimeWindow> & {
  bucketValue?: string
  startTime?: string
  endTime?: string
  windowStart?: string
  windowEnd?: string
}

type RawBackfillSensorEventTriggerTarget = Partial<BackfillSensorEventTriggerTargetDetail> & {
  label?: string
  displayName?: string
}

type RawBackfillSensorEvent = Partial<BackfillSensorEvent> & {
  sensorId?: string
  catalog?: string
  databaseName?: string
  database?: string
  tableName?: string
  table?: string
  timeField?: string
  granularity?: BackfillSensorGranularity
  timeBucketValue?: string
  partitionField?: string
  partitionValue?: string
  triggerType?: BackfillSensorTriggerType
  triggerTargetId?: string
  triggerTargetName?: string
  runId?: string
  createdAt?: string
  updatedAt?: string
  windowStart?: string
  windowEnd?: string
  timeWindowStart?: string
  timeWindowEnd?: string
  window?: RawBackfillSensorEventTimeWindow
  businessTimeWindow?: RawBackfillSensorEventTimeWindow
  triggerTarget?: RawBackfillSensorEventTriggerTarget
  triggerTargetInfo?: RawBackfillSensorEventTriggerTarget
  trigger?: RawBackfillSensorEventTriggerTarget
  timeWindow?: RawBackfillSensorEventTimeWindow
  runtimeVariables?: Record<string, unknown>
  runVariables?: Record<string, unknown>
  variables?: Record<string, unknown>
}

export interface BackfillPagedResult<T> {
  items: T[]
  total: number
  page: number
  pageSize: number
}

export interface BackfillPagedQuery {
  query?: string
}

interface BackfillApiError extends ApiRequestError {
  status?: number
  path?: string
}

interface RawPage<T> {
  items?: T[]
  total?: number | string
  page?: number | string
  pageSize?: number | string
}

export async function listBackfillSensorTablesPage(
  page = 1,
  pageSize = 20,
  query: BackfillPagedQuery = {}
): Promise<BackfillPagedResult<BackfillSensorTableSummary>> {
  if (isMockApiEnabled) {
    return mockApi.listBackfillSensorTables(page, pageSize, query)
  }

  const params = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize)
  })
  if (query.query?.trim()) {
    params.set('query', query.query.trim())
  }

  const raw = await requestUnknown(`/backfill-sensors/tables?${params.toString()}`)
  return normalizePagedResult(raw, page, pageSize, normalizeTableSummary, (items) => filterTableSummaries(items, query.query))
}

export async function listBackfillSensorTriggerTargetsPage(
  type: BackfillSensorTriggerType,
  page = 1,
  pageSize = 20,
  query: BackfillPagedQuery = {}
): Promise<BackfillPagedResult<BackfillSensorTriggerTarget>> {
  if (isMockApiEnabled) {
    return mockApi.listBackfillSensorTriggerTargets(type, page, pageSize, query)
  }

  const params = new URLSearchParams({
    type,
    page: String(page),
    pageSize: String(pageSize)
  })
  if (query.query?.trim()) {
    params.set('query', query.query.trim())
  }

  const raw = await requestUnknown(`/backfill-sensors/trigger-targets?${params.toString()}`)
  return normalizePagedResult(raw, page, pageSize, normalizeTriggerTarget, (items) => filterTriggerTargets(items, query.query))
}

export async function listFallbackBackfillTriggerTargetsPage(
  type: BackfillSensorTriggerType,
  page = 1,
  pageSize = 20,
  query: BackfillPagedQuery = {}
): Promise<BackfillPagedResult<BackfillSensorTriggerTarget>> {
  if (type === 'dag') {
    const dags = await api.listDAGs()
    const items = dags.map((dag: DAGWorkflow) => ({
      id: dag.id,
      name: dag.name
    }))
    return paginateArray(filterTriggerTargets(items, query.query), page, pageSize)
  }

  const jobsPage = await api.listJobsPage(page, pageSize, {
    query: query.query?.trim()
  })
  return {
    items: jobsPage.items.map((job: SyncJob) => ({
      id: job.id,
      name: job.name
    })),
    total: Number(jobsPage.total ?? 0),
    page: Number(jobsPage.page ?? page),
    pageSize: Number(jobsPage.pageSize ?? pageSize)
  }
}

export async function listBackfillSensorEventsPage(
  id: string,
  page = 1,
  pageSize = 20
): Promise<BackfillPagedResult<BackfillSensorEvent>> {
  const raw = isMockApiEnabled
    ? await mockApi.listBackfillSensorEvents(id, page, pageSize)
    : await requestUnknown(`/backfill-sensors/${encodeURIComponent(id)}/events?${new URLSearchParams({
        page: String(page),
        pageSize: String(pageSize)
      }).toString()}`)
  return normalizePagedResult<RawBackfillSensorEvent, BackfillSensorEvent>(
    raw,
    page,
    pageSize,
    normalizeBackfillSensorEvent
  )
}

export function isPagedEndpointMissing(error: unknown) {
  const status = (error as BackfillApiError | null)?.status
  return status === 404 || status === 405
}

function buildRequestHeaders(options?: RequestInit): Headers {
  const headers = new Headers(options?.headers ?? {})
  const isFormData = typeof FormData !== 'undefined' && options?.body instanceof FormData
  if (!headers.has('Content-Type') && options?.body && !isFormData) {
    headers.set('Content-Type', 'application/json')
  }
  if (authState.token) {
    headers.set('Authorization', `Bearer ${authState.token}`)
  }
  if (authState.currentTenantId) {
    headers.set('X-Tenant-ID', authState.currentTenantId)
  }
  return headers
}

async function requestUnknown(path: string, options?: RequestInit): Promise<unknown> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers: buildRequestHeaders(options)
  })

  if (!response.ok) {
    throw await parseRequestError(response, path)
  }

  if (response.status === 204) {
    return undefined
  }

  return response.json()
}

async function parseRequestError(response: Response, path: string): Promise<BackfillApiError> {
  const body = (await response.json().catch(() => ({ error: response.statusText }))) as { error?: string }
  if (response.status === 401 && path !== '/auth/login') {
    clearSession()
    if (window.location.pathname !== '/login') {
      window.location.href = '/login'
    }
  }
  const error = new Error(body.error ?? 'Request failed') as BackfillApiError
  error.status = response.status
  error.path = path
  return error
}

function normalizePagedResult<TRaw, TNormalized>(
  value: unknown,
  page: number,
  pageSize: number,
  normalizeItem: (item: TRaw) => TNormalized,
  filterItems?: (items: TNormalized[]) => TNormalized[]
): BackfillPagedResult<TNormalized> {
  if (Array.isArray(value)) {
    const items = value.map((item) => normalizeItem(item as TRaw))
    const filtered = filterItems ? filterItems(items) : items
    return paginateArray(filtered, page, pageSize)
  }

  const nextPage = (value ?? {}) as RawPage<TRaw>
  const items = Array.isArray(nextPage.items) ? nextPage.items.map((item) => normalizeItem(item as TRaw)) : []
  return {
    items,
    total: normalizeCount(nextPage.total, items.length),
    page: normalizeCount(nextPage.page, page),
    pageSize: normalizeCount(nextPage.pageSize, pageSize)
  }
}

function paginateArray<T>(items: T[], page: number, pageSize: number): BackfillPagedResult<T> {
  const safePage = Math.max(1, Number(page) || 1)
  const safePageSize = Math.max(1, Number(pageSize) || 20)
  const start = (safePage - 1) * safePageSize
  const pageItems = items.slice(start, start + safePageSize)
  return {
    items: pageItems,
    total: items.length,
    page: safePage,
    pageSize: safePageSize
  }
}

function normalizeCount(value: number | string | undefined, fallback: number) {
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback
}

function normalizeTableSummary(table: BackfillSensorTableSummary): BackfillSensorTableSummary {
  return {
    ...table,
    id: String(table.id ?? ''),
    catalog: String(table.catalog ?? '').trim(),
    database: String(table.database ?? '').trim(),
    table: String(table.table ?? '').trim(),
    latestWrite: typeof table.latestWrite === 'string' ? table.latestWrite : undefined
  }
}

function normalizeTriggerTarget(target: BackfillSensorTriggerTarget): BackfillSensorTriggerTarget {
  return {
    id: String(target.id ?? '').trim(),
    name: String(target.name ?? target.id ?? '').trim()
  }
}

function filterTableSummaries(items: BackfillSensorTableSummary[], query?: string) {
  const keyword = query?.trim().toLowerCase()
  if (!keyword) {
    return items
  }
  return items.filter((item) => (
    item.catalog.toLowerCase().includes(keyword)
    || item.database.toLowerCase().includes(keyword)
    || item.table.toLowerCase().includes(keyword)
  ))
}

function filterTriggerTargets(items: BackfillSensorTriggerTarget[], query?: string) {
  const keyword = query?.trim().toLowerCase()
  if (!keyword) {
    return items
  }
  return items.filter((item) => (
    item.id.toLowerCase().includes(keyword)
    || item.name.toLowerCase().includes(keyword)
  ))
}

function normalizeBackfillSensorEvent(event: RawBackfillSensorEvent): BackfillSensorEvent {
  const granularity = event.granularity ?? ('day' as BackfillSensorGranularity)
  const timeField = String(event.timeField ?? event.partitionField ?? '').trim()
  const timeBucketValue = String(event.timeBucketValue ?? event.partitionValue ?? '').trim()
  const rawWindow = resolveRawBackfillEventTimeWindow(event, timeField, timeBucketValue)
  const normalizedWindow = normalizeBackfillEventTimeWindow(rawWindow)
  const rawTriggerTarget = event.triggerTarget ?? event.triggerTargetInfo ?? event.trigger
  const triggerType = rawTriggerTarget?.type ?? event.triggerType ?? ('job' as BackfillSensorTriggerType)

  return {
    id: String(event.id ?? ''),
    snapshotId: String(event.snapshotId ?? ''),
    operation: String(event.operation ?? '').trim(),
    status: event.status ?? 'pending',
    summary: String(event.summary ?? '').trim(),
    happenedAt: normalizeBackfillDisplayTime(event.happenedAt, ''),
    timeWindow: {
      field: normalizedWindow?.field || timeField,
      granularity: normalizedWindow?.granularity ?? granularity,
      value: normalizedWindow?.value || timeBucketValue,
      start: normalizedWindow?.start || '',
      end: normalizedWindow?.end || ''
    },
    triggerTarget: {
      type: triggerType,
      id: String(rawTriggerTarget?.id ?? event.triggerTargetId ?? '').trim(),
      name: String(
        rawTriggerTarget?.name
        ?? rawTriggerTarget?.displayName
        ?? rawTriggerTarget?.label
        ?? event.triggerTargetName
        ?? ''
      ).trim()
    },
    runtimeVariables: normalizeRuntimeVariables(event.runtimeVariables ?? event.runVariables ?? event.variables)
  }
}

function normalizeRuntimeVariables(value: Record<string, unknown> | undefined) {
  if (!value || typeof value !== 'object') {
    return undefined
  }
  const result: Record<string, string> = {}
  for (const [key, raw] of Object.entries(value)) {
    const name = key.trim()
    const text = String(raw ?? '').trim()
    if (name && text) {
      result[name] = text
    }
  }
  return Object.keys(result).length ? result : undefined
}

function normalizeBackfillDisplayTime(value: string | undefined, fallback: string) {
  const trimmed = String(value ?? '').trim()
  if (!trimmed) {
    return fallback
  }
  if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(trimmed)) {
    return trimmed
  }
  if (trimmed === '无') {
    return trimmed
  }
  const parsed = new Date(trimmed)
  if (Number.isNaN(parsed.getTime())) {
    return trimmed
  }
  return formatBackfillDisplayTime(parsed)
}

function formatBackfillDisplayTime(value: Date) {
  const year = value.getFullYear()
  const month = String(value.getMonth() + 1).padStart(2, '0')
  const day = String(value.getDate()).padStart(2, '0')
  const hours = String(value.getHours()).padStart(2, '0')
  const minutes = String(value.getMinutes()).padStart(2, '0')
  const seconds = String(value.getSeconds()).padStart(2, '0')
  return `${year}-${month}-${day} ${hours}:${minutes}:${seconds}`
}

function normalizeBackfillEventTimeWindow(window?: RawBackfillSensorEventTimeWindow) {
  if (!window) {
    return undefined
  }
  const value = firstNonEmpty(window.value, window.bucketValue)
  const start = normalizeBackfillDisplayTime(
    firstNonEmpty(window.start, window.startTime, window.windowStart),
    ''
  )
  const end = normalizeBackfillDisplayTime(
    firstNonEmpty(window.end, window.endTime, window.windowEnd),
    ''
  )
  return {
    field: String(window.field ?? '').trim() || undefined,
    granularity: window.granularity,
    value: value || undefined,
    start: start || undefined,
    end: end || undefined
  }
}

function resolveRawBackfillEventTimeWindow(
  event: RawBackfillSensorEvent,
  timeField: string,
  timeBucketValue: string
): RawBackfillSensorEventTimeWindow | undefined {
  const rawWindow = event.timeWindow ?? event.window ?? event.businessTimeWindow
  const start = firstNonEmpty(
    rawWindow?.start,
    rawWindow?.startTime,
    rawWindow?.windowStart,
    event.timeWindowStart,
    event.windowStart
  )
  const end = firstNonEmpty(
    rawWindow?.end,
    rawWindow?.endTime,
    rawWindow?.windowEnd,
    event.timeWindowEnd,
    event.windowEnd
  )
  if (!rawWindow && !start && !end) {
    return undefined
  }
  const field = rawWindow?.field ?? (timeField || undefined)
  const value = rawWindow?.value ?? rawWindow?.bucketValue ?? (timeBucketValue || undefined)
  return {
    field,
    granularity: rawWindow?.granularity ?? event.granularity,
    value,
    start,
    end
  }
}

function firstNonEmpty(...values: Array<string | undefined>) {
  return values.find((value) => typeof value === 'string' && value.trim())?.trim()
}
