// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import type {
  AISQLSuggestion,
  FlinkSQLAgentChatPayload,
  FlinkSQLAgentChatResult,
  ArtifactPreview,
  ClickHouseProtocol,
  KafkaSecurityProtocol,
  MongoDBProtocol,
  DAGEdge,
  DAGNode,
  DAGRuntimeSnapshot,
  DAGRun,
  DashboardSummary,
  DAGWorkflow,
  JobRun,
  JobRunOverview,
  JobRelease,
  RuntimeLogAnalysis,
  RuntimeLogSnapshot,
  SourceColumn,
  SourceInstance,
  SourceTable,
  SyncJob
} from '../types/domain'
import type { LineageMap } from '../types/lineage'
import type { FlinkRuntimeSummary, GrafanaEmbedURL, JobObservability } from '../types/job-observability'
import type { OperationAudit, OperationAuditPage, OperationAuditQuery } from '../types/audit'
import type {
  LakehouseAssetDetail,
  LakehouseAssetListQuery,
  LakehouseAssetListResult,
  LakehouseAssetOverview
} from '../types/lakehouse-assets'
import type {
  JobAccelerationArtifact,
  JobAccelerationConfig,
  JobAccelerationDetail,
  JobAccelerationPreview,
  JobAccelerationPreviewPayload,
  JobAccelerationRun,
  JobAccelerationStatus,
  UpdateJobAccelerationPayload
} from '../types/job-acceleration'
import type {
  BackfillSensor,
  BackfillSensorEvent,
  BackfillSensorEventPage,
  BackfillSensorEventTimeWindow,
  BackfillSensorEventTriggerTargetDetail,
  BackfillSensorGranularity,
  BackfillSensorIncomingRangeType,
  BackfillSensorIntervalUnit,
  BackfillSensorOptionPageQuery,
  BackfillSensorPage,
  BackfillSensorPagedResult,
  BackfillSensorPageQuery,
  BackfillSensorRangeType,
  BackfillSensorStatus,
  BackfillSensorTableDetail,
  BackfillSensorTableFieldOption,
  BackfillSensorTablePage,
  BackfillSensorTableSummary,
  BackfillSensorSummary,
  BackfillSensorTriggerTargetPage,
  BackfillSensorTriggerTarget,
  BackfillSensorTriggerType,
  BackfillSensorUpsertPayload
} from '../types/backfill-sensors'
import type {
  CreateManualBackfillBatchPayload,
  ManualBackfillBatch,
  ManualBackfillBatchDetail,
  ManualBackfillBatchPage,
  ManualBackfillBatchQuery,
  ManualBackfillTarget,
  ManualBackfillTargetPage,
  ManualBackfillTargetQuery,
  ManualBackfillTargetType
} from '../types/manual-backfill'
import { clearSession, authState, type AuthContext } from '../auth'
import {
  backfillSensorIntervalLabel,
  backfillSensorIntervalSeconds,
  deriveBackfillSensorInterval
} from '../components/backfill-sensors/backfillSensorPresentation'
import { isMockApiEnabled, mockApi } from './mock'

export { isMockApiEnabled }

export type {
  JobAccelerationConfig,
  JobAccelerationDetail,
  JobAccelerationEngineMode,
  JobAccelerationPreview,
  JobAccelerationPreviewPayload,
  UpdateJobAccelerationPayload
} from '../types/job-acceleration'

export interface TenantSummary {
  id: string
  code: string
  name: string
  description: string
  builtIn: boolean
  memberCount: number
  sourceCount: number
  jobCount: number
}

export interface UserMembershipSummary {
  tenantId: string
  tenantCode: string
  tenantName: string
  role: 'admin' | 'member'
}

export interface ManagedUser {
  id: string
  username: string
  displayName: string
  globalRole: 'user' | 'super_admin'
  lastLoginAt?: string
  sessionNeverExpires: boolean
  createdAt: string
  memberships: UserMembershipSummary[]
}

export interface UsableSource {
  id: string
  name: string
  type: 'mysql' | 'clickhouse' | 'excel' | 'mongodb'
  databaseName: string
  databases?: string[]
  scope: string
}

export interface UsableSourceTable {
  id: string
  databaseName: string
  tableName: string
  primaryKey: string
  updateColumn: string
}

export interface UsableSourceTableDetail {
  id: string
  sourceId: string
  databaseName: string
  tableName: string
  primaryKey: string
  updateColumn: string
  columns: SourceColumn[]
  scope: string
}

export interface LakehouseCatalogTable {
  catalog: string
  database: string
  table: string
}

export interface LakehouseTableStructureField {
  name: string
  dataType: string
  nullable: boolean
  isPrimaryKey: boolean
  isPartitionKey: boolean
  partitionSpec?: string
}

export interface LakehouseTableStructureDetail {
  catalog: string
  database: string
  table: string
  fields: LakehouseTableStructureField[]
  identifierKeys: string[]
  partitionFields: string[]
}

export interface CreateSourcePayload {
  name: string
  type: 'mysql' | 'postgresql' | 'clickhouse' | 'kafka' | 'mongodb'
  protocol?: ClickHouseProtocol | MongoDBProtocol
  host: string
  port: number
  databaseName: string
  username: string
  password: string
  connectionUri?: string
  connectionOptions?: string
  brokers?: string
  topic?: string
  consumerGroup?: string
  securityProtocol?: KafkaSecurityProtocol | string
}

export interface UpdateSourcePayload {
  name: string
  type: 'mysql' | 'postgresql' | 'clickhouse' | 'kafka' | 'mongodb'
  protocol?: ClickHouseProtocol | MongoDBProtocol
  host: string
  port: number
  databaseName: string
  username: string
  password?: string
  connectionUri?: string
  connectionOptions?: string
  brokers?: string
  topic?: string
  consumerGroup?: string
  securityProtocol?: KafkaSecurityProtocol | string
}

export interface DiscoverSourcePayload {
  databaseNames?: string[]
}

export interface DiscoverSourceResult {
  discoveredCount: number
}

export interface SourceTablePageQuery {
  query?: string
  database?: string
}

export interface SourceTablePage {
  items: SourceTable[]
  total: number
  page: number
  pageSize: number
  databaseNames: string[]
}

export interface ExcelUploadResult {
  source: SourceInstance
  tables: SourceTable[]
}

export interface LoginPayload {
  username: string
  password: string
}

export interface LoginResponse {
  token: string
  expiresAt: string
  tokenType: string
  user: AuthContext['user']
  globalRole: AuthContext['globalRole']
  currentTenantId: string
  currentTenantCode: string
  currentTenantName: string
  currentTenantRole: AuthContext['currentTenantRole']
  tenants: AuthContext['tenants']
}

export interface UpdateArtifactsPayload {
  sql: string
  flinkDeploymentYaml: string
  cronJobYaml: string
}

export interface CloneJobPayload {
  name?: string
  copySqlOverride: boolean
  copyFlinkDeploymentOverride: boolean
  copyCronJobOverride: boolean
}

export interface CreateTenantPayload {
  code: string
  name: string
  description: string
}

export interface UpdateTenantPayload {
  name: string
  description: string
}

export interface MembershipPayload {
  tenantId: string
  role: 'admin' | 'member'
}

export interface CreateUserPayload {
  username: string
  displayName: string
  password: string
  globalRole: 'user' | 'super_admin'
  sessionNeverExpires?: boolean
  memberships: MembershipPayload[]
}

export interface UpdateUserPayload {
  displayName: string
  password?: string
  globalRole: 'user' | 'super_admin'
  sessionNeverExpires?: boolean
  memberships: MembershipPayload[]
}

export interface ApplyAISQLPayload {
  sql: string
}

export interface GenerateAISQLPayload {
  userPrompt: string
  currentSql: string
}

export interface AnalyzeRuntimeLogsPayload {
  userPrompt: string
}

interface StreamTextOptions {
  signal?: AbortSignal
  onChunk?: (chunk: string) => void
}

export interface ApiRequestError extends Error {
  status?: number
  path?: string
}

export interface UpdateJobPayload {
  name: string
  sourceId?: string
  sourceTableId?: string
  sourceCatalog: string
  sourceDatabase: string
  sourceTable: string
  targetSourceId: string
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  syncMode: SyncJob['syncMode']
  schedule: SyncJob['schedule']
  resources: SyncJob['resources']
  clickHouseSink?: SyncJob['clickHouseSink']
  incremental: SyncJob['incremental']
  cdc?: SyncJob['cdc']
  kafka?: SyncJob['kafka']
  cdcYaml?: SyncJob['cdcYaml']
}

export interface JobPageResponse {
  items: SyncJob[]
  total: number
  page: number
  pageSize: number
}

export interface JobPageQuery {
  query?: string
  syncMode?: SyncJob['syncMode']
  lastRunStatus?: JobRun['status']
  includeBackfillClones?: boolean
}

export interface DAGPageResponse {
  items: DAGWorkflow[]
  total: number
  page: number
  pageSize: number
}

export interface LineageMapQuery {
  mode?: 'full' | 'overview' | 'neighborhood'
  scope?: 'global' | 'current'
  nodeId?: string
  q?: string
  depth?: number
  refresh?: boolean
}

export interface CreateDAGPayload {
  name: string
  description: string
  schedule: DAGWorkflow['schedule']
}

export interface UpdateDAGPayload {
  name: string
  description: string
  status: DAGWorkflow['status']
  schedule: DAGWorkflow['schedule']
}

export interface SaveDAGGraphPayload {
  nodes: Array<Pick<DAGNode, 'id' | 'jobId' | 'x' | 'y'>>
  edges: Array<Pick<DAGEdge, 'id' | 'upstreamNodeId' | 'downstreamNodeId'>>
}

export interface RunDAGPayload {
  startNodeId?: string
}

const API_BASE = '/api/v1'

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

async function parseRequestError(response: Response, path: string): Promise<ApiRequestError> {
  const body = (await response.json().catch(() => ({ error: response.statusText }))) as {
    error?: string
  }
  if (response.status === 401 && path !== '/auth/login') {
    clearSession()
    if (window.location.pathname !== '/login') {
      window.location.href = '/login'
    }
  }
  const error = new Error(body.error ?? 'Request failed') as ApiRequestError
  error.status = response.status
  error.path = path
  return error
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = buildRequestHeaders(options)

  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers
  })

  if (!response.ok) {
    throw await parseRequestError(response, path)
  }

  if (response.status === 204) {
    return undefined as T
  }

  return (await response.json()) as T
}

async function requestWithTimeout<T>(
  path: string,
  options: RequestInit | undefined,
  timeoutMs: number,
  timeoutMessage: string
): Promise<T> {
  const controller = new AbortController()
  const timer = window.setTimeout(() => controller.abort(), timeoutMs)
  try {
    return await request<T>(path, {
      ...options,
      signal: controller.signal
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw new Error(timeoutMessage)
    }
    throw error
  } finally {
    window.clearTimeout(timer)
  }
}

async function streamText(path: string, payload: unknown, options: StreamTextOptions = {}) {
  const body = JSON.stringify(payload)
  const response = await fetch(`${API_BASE}${path}`, {
    method: 'POST',
    body,
    headers: buildRequestHeaders({ body }),
    signal: options.signal
  })

  if (!response.ok) {
    throw await parseRequestError(response, path)
  }

  if (!response.body) {
    throw new Error('当前浏览器不支持流式响应')
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let content = ''

  while (true) {
    const { done, value } = await reader.read()
    if (done) {
      break
    }
    const chunk = decoder.decode(value, { stream: true })
    if (!chunk) {
      continue
    }
    content += chunk
    options.onChunk?.(chunk)
  }

  const tail = decoder.decode()
  if (tail) {
    content += tail
    options.onChunk?.(tail)
  }

  return content
}

const BACKFILL_SENSOR_CANONICAL_RANGE_MAP: Record<BackfillSensorIncomingRangeType, BackfillSensorRangeType> = {
  recent_windows: 'recent_windows',
  recent_partitions: 'recent_windows',
  specific_times: 'specific_times',
  partition_values: 'specific_times',
  time_range: 'time_range',
  partition_range: 'time_range'
}

const BACKFILL_SENSOR_OPTION_PAGE_SIZE = 50
const BACKFILL_SENSOR_EVENT_PAGE_SIZE = 100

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

type RawBackfillSensorSummary = Partial<BackfillSensorSummary> & {
  rangeType?: BackfillSensorIncomingRangeType
  partitionField?: string
  partitionValue?: string
}

type RawBackfillSensor = Partial<BackfillSensor> & {
  rangeType?: BackfillSensorIncomingRangeType
  partitionField?: string
  recentPartitionCount?: number
  partitionValues?: string
  partitionStart?: string
  partitionEnd?: string
}

function toCanonicalBackfillSensorRangeType(rangeType?: BackfillSensorIncomingRangeType) {
  return BACKFILL_SENSOR_CANONICAL_RANGE_MAP[rangeType ?? 'recent_windows'] ?? 'recent_windows'
}

function normalizeBackfillSensorTableFieldOption(option: BackfillSensorTableFieldOption): BackfillSensorTableFieldOption {
  return {
    ...option,
    partitionTransform: option.partitionTransform?.trim() || undefined,
    supportedGranularities: [...(option.supportedGranularities ?? [])],
    partitionStrategyGranularities: [...(option.partitionStrategyGranularities ?? [])],
    dataFileStrategyGranularities: [...(option.dataFileStrategyGranularities ?? [])]
  }
}

function normalizeBackfillSensorTableSummary(table: BackfillSensorTableSummary): BackfillSensorTableSummary {
  return {
    ...table,
    id: table.id?.trim() || '',
    catalog: table.catalog?.trim() || '',
    database: table.database?.trim() || '',
    table: table.table?.trim() || '',
    latestWrite: table.latestWrite?.trim() || undefined
  }
}

function normalizeBackfillSensorTableDetail(table: BackfillSensorTableDetail): BackfillSensorTableDetail {
  return {
    ...table,
    defaultDataFileFormat: table.defaultDataFileFormat?.trim() || undefined,
    dataFileStrategySupported: table.dataFileStrategySupported ?? true,
    dataFileStrategyReason: table.dataFileStrategyReason?.trim() || undefined,
    partitionFields: [...(table.partitionFields ?? [])],
    timeFields: (table.timeFields ?? []).map(normalizeBackfillSensorTableFieldOption)
  }
}

function normalizeBackfillSensorTriggerTarget(target: BackfillSensorTriggerTarget): BackfillSensorTriggerTarget {
  return {
    ...target,
    id: target.id?.trim() || '',
    name: target.name?.trim() || ''
  }
}

function normalizeBackfillPagedResult<T>(
  page: BackfillSensorPagedResult<T>,
  normalizeItem: (item: T) => T
): BackfillSensorPagedResult<T> {
  const items = Array.isArray(page.items) ? page.items.map(normalizeItem) : []
  return {
    ...page,
    items,
    total: Number(page.total ?? items.length) || 0,
    page: Number(page.page ?? 1) || 1,
    pageSize: Number(page.pageSize ?? items.length) || items.length || 1
  }
}

function normalizeBackfillSpecificTimes(values?: string[], legacyValue?: string) {
  if (Array.isArray(values) && values.length > 0) {
    return values
      .map((value) => value.trim())
      .filter(Boolean)
  }
  return String(legacyValue ?? '')
    .split(',')
    .map((value) => value.trim())
    .filter(Boolean)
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
  return {
    field: window.field?.trim() || '',
    granularity: window.granularity,
    value: window.value?.trim() || window.bucketValue?.trim() || '',
    start: normalizeBackfillDisplayTime(window.start, ''),
    end: normalizeBackfillDisplayTime(window.end, '')
  }
}

function normalizeBackfillSensorSummary(sensor: RawBackfillSensorSummary): BackfillSensorSummary {
  const derivedInterval = deriveBackfillSensorInterval(Number(sensor.scanIntervalSeconds ?? 3600) || 3600)
  const scanIntervalValue = Number(sensor.scanIntervalValue ?? derivedInterval.value) || derivedInterval.value
  const scanIntervalUnit = (String(sensor.scanIntervalUnit ?? derivedInterval.unit).trim() || derivedInterval.unit) as BackfillSensorIntervalUnit
  const scanIntervalSeconds = Number(sensor.scanIntervalSeconds ?? backfillSensorIntervalSeconds(scanIntervalValue, scanIntervalUnit))
    || backfillSensorIntervalSeconds(scanIntervalValue, scanIntervalUnit)
  return {
    ...sensor,
    id: String(sensor.id ?? '').trim(),
    name: String(sensor.name ?? '').trim(),
    cronJobName: String(sensor.cronJobName ?? '').trim(),
    tableId: String(sensor.tableId ?? '').trim(),
    catalog: String(sensor.catalog ?? '').trim(),
    database: String(sensor.database ?? '').trim(),
    table: String(sensor.table ?? '').trim(),
    timeField: sensor.timeField?.trim() || '',
    granularity: sensor.granularity ?? ('day' as BackfillSensorGranularity),
    rangeSummary: String(sensor.rangeSummary ?? '').trim() || '未配置范围',
    triggerType: sensor.triggerType ?? ('job' as BackfillSensorTriggerType),
    triggerTargetId: String(sensor.triggerTargetId ?? '').trim(),
    triggerTargetName: String(sensor.triggerTargetName ?? '').trim(),
    status: sensor.status ?? 'paused',
    lastScanAt: normalizeBackfillDisplayTime(sensor.lastScanAt, '无'),
    lastEventAt: normalizeBackfillDisplayTime(sensor.lastEventAt, '无'),
    lastResult: sensor.lastResult || '尚未扫描',
    eventCount: sensor.eventCount ?? 0,
    scanIntervalValue,
    scanIntervalUnit,
    scanIntervalSeconds,
    scanIntervalLabel: String(sensor.scanIntervalLabel ?? '').trim() || backfillSensorIntervalLabel(scanIntervalValue, scanIntervalUnit)
  }
}

function normalizeBackfillSensor(sensor: RawBackfillSensor): BackfillSensor {
  const summary = normalizeBackfillSensorSummary(sensor)
  const specificTimeValues = normalizeBackfillSpecificTimes(sensor.specificTimeValues, sensor.partitionValues)
  const timeField = summary.timeField || sensor.partitionField?.trim() || ''
  const recentWindowCount = Number(sensor.recentWindowCount ?? sensor.recentPartitionCount ?? 3) || 3
  const timeRangeStart = sensor.timeRangeStart ?? sensor.partitionStart ?? ''
  const timeRangeEnd = sensor.timeRangeEnd ?? sensor.partitionEnd ?? ''

  return {
    ...summary,
    ...sensor,
    timeField,
    granularity: sensor.granularity ?? ('day' as BackfillSensorGranularity),
    strategy: sensor.strategy ?? (sensor.isTimePartitionKey ? 'partition' : 'data_files'),
    isTimePartitionKey: Boolean(sensor.isTimePartitionKey),
    partitionTransform: sensor.partitionTransform?.trim() || undefined,
    rangeType: toCanonicalBackfillSensorRangeType(sensor.rangeType),
    recentWindowCount,
    specificTimeValues,
    timeRangeStart,
    timeRangeEnd,
    lastScanAt: summary.lastScanAt,
    lastEventAt: summary.lastEventAt,
    lastResult: summary.lastResult,
    eventCount: summary.eventCount,
    cronJobName: summary.cronJobName,
    scanIntervalValue: summary.scanIntervalValue,
    scanIntervalUnit: summary.scanIntervalUnit,
    scanIntervalSeconds: sensor.scanIntervalSeconds || summary.scanIntervalSeconds,
    scanIntervalLabel: summary.scanIntervalLabel,
    rangeSummary: summary.rangeSummary,
    createdAt: sensor.createdAt ?? '',
    updatedAt: sensor.updatedAt ?? ''
  }
}

function normalizeBackfillSensorEvent(event: RawBackfillSensorEvent): BackfillSensorEvent {
  const timeField = event.timeField?.trim() || event.partitionField?.trim() || ''
  const timeBucketValue = event.timeBucketValue?.trim() || event.partitionValue?.trim() || ''
  const rawWindow = event.timeWindow ?? event.window ?? event.businessTimeWindow
  const normalizedWindow = normalizeBackfillEventTimeWindow(rawWindow)
  const rawTriggerTarget = event.triggerTarget ?? event.triggerTargetInfo ?? event.trigger
  const granularity = normalizedWindow?.granularity ?? event.granularity ?? ('day' as BackfillSensorGranularity)
  const triggerType = rawTriggerTarget?.type ?? event.triggerType ?? ('job' as BackfillSensorTriggerType)

  return {
    id: String(event.id ?? '').trim(),
    snapshotId: String(event.snapshotId ?? '').trim(),
    operation: String(event.operation ?? '').trim(),
    status: event.status ?? 'pending',
    summary: String(event.summary ?? '').trim(),
    happenedAt: normalizeBackfillDisplayTime(event.happenedAt, ''),
    timeWindow: {
      field: normalizedWindow?.field || timeField,
      granularity,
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

function normalizeBackfillSensorPage(page: BackfillSensorPage): BackfillSensorPage {
  return normalizeBackfillPagedResult(page, normalizeBackfillSensorSummary) as BackfillSensorPage
}

function normalizeBackfillSensorTablePage(page: BackfillSensorTablePage): BackfillSensorTablePage {
  return normalizeBackfillPagedResult(page, normalizeBackfillSensorTableSummary) as BackfillSensorTablePage
}

function normalizeBackfillSensorTriggerTargetPage(
  page: BackfillSensorTriggerTargetPage
): BackfillSensorTriggerTargetPage {
  return normalizeBackfillPagedResult(page, normalizeBackfillSensorTriggerTarget) as BackfillSensorTriggerTargetPage
}

function normalizeBackfillSensorEventPage(page: BackfillSensorEventPage): BackfillSensorEventPage {
  return normalizeBackfillPagedResult(page, normalizeBackfillSensorEvent) as BackfillSensorEventPage
}

function normalizeBackfillSensorUpsertPayload(payload: BackfillSensorUpsertPayload): BackfillSensorUpsertPayload {
  const specificTimeValues = normalizeBackfillSpecificTimes(payload.specificTimeValues)
  const timeField = payload.timeField.trim()
  const recentWindowCount = Number(payload.recentWindowCount ?? 3) || 3
  const timeRangeStart = (payload.timeRangeStart ?? '').trim()
  const timeRangeEnd = (payload.timeRangeEnd ?? '').trim()

  return {
    ...payload,
    name: payload.name.trim(),
    tableId: payload.tableId.trim(),
    timeField,
    granularity: payload.granularity,
    rangeType: toCanonicalBackfillSensorRangeType(payload.rangeType),
    recentWindowCount,
    specificTimeValues,
    timeRangeStart,
    timeRangeEnd,
    triggerTargetId: payload.triggerTargetId.trim(),
    scanIntervalValue: Math.max(1, Math.trunc(Number(payload.scanIntervalValue) || 1)),
    scanIntervalUnit: payload.scanIntervalUnit || 'hour',
    scanIntervalSeconds: backfillSensorIntervalSeconds(
      Math.max(1, Math.trunc(Number(payload.scanIntervalValue) || 1)),
      payload.scanIntervalUnit || 'hour'
    )
  }
}

function buildBackfillSensorPageParams(page: number, pageSize: number, query?: string) {
  const params = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize)
  })
  if (query?.trim()) {
    params.set('query', query.trim())
  }
  return params
}

function paginateBackfillSensorItems<T>(items: T[], page: number, pageSize: number): BackfillSensorPagedResult<T> {
  const currentPage = Math.max(1, Number(page) || 1)
  const currentPageSize = Math.max(1, Number(pageSize) || items.length || 1)
  const start = (currentPage - 1) * currentPageSize
  return {
    items: items.slice(start, start + currentPageSize),
    total: items.length,
    page: currentPage,
    pageSize: currentPageSize
  }
}

async function collectBackfillSensorPageItems<T>(
  loadPage: (page: number, pageSize: number) => Promise<BackfillSensorPagedResult<T>>,
  pageSize: number
): Promise<T[]> {
  const firstPage = await loadPage(1, pageSize)
  const items = [...firstPage.items]
  const total = Math.max(Number(firstPage.total ?? items.length) || 0, items.length)
  const effectivePageSize = Math.max(1, Number(firstPage.pageSize ?? pageSize) || pageSize)

  for (let nextPage = (Number(firstPage.page ?? 1) || 1) + 1; items.length < total; nextPage += 1) {
    const next = await loadPage(nextPage, effectivePageSize)
    if (!Array.isArray(next.items) || next.items.length === 0) {
      break
    }
    items.push(...next.items)
  }

  return items.slice(0, total)
}

async function fetchBackfillSensorTablesPage(
  page = 1,
  pageSize = 20,
  query: BackfillSensorOptionPageQuery = {}
): Promise<BackfillSensorTablePage> {
  if (isMockApiEnabled) {
    return normalizeBackfillSensorTablePage(await mockApi.listBackfillSensorTables(page, pageSize, query))
  }
  const params = buildBackfillSensorPageParams(page, pageSize, query.query)
  return request<BackfillSensorTablePage>(`/backfill-sensors/tables?${params.toString()}`).then(
    normalizeBackfillSensorTablePage
  )
}

async function fetchBackfillSensorTriggerTargetsPage(
  type: BackfillSensorTriggerType,
  page = 1,
  pageSize = 20,
  query: BackfillSensorOptionPageQuery = {}
): Promise<BackfillSensorTriggerTargetPage> {
  if (isMockApiEnabled) {
    return normalizeBackfillSensorTriggerTargetPage(
      await mockApi.listBackfillSensorTriggerTargets(type, page, pageSize, query)
    )
  }
  const params = buildBackfillSensorPageParams(page, pageSize, query.query)
  params.set('type', type)
  return request<BackfillSensorTriggerTargetPage>(`/backfill-sensors/trigger-targets?${params.toString()}`).then(
    normalizeBackfillSensorTriggerTargetPage
  )
}

async function fetchBackfillSensorEventsPage(
  id: string,
  page = 1,
  pageSize = BACKFILL_SENSOR_EVENT_PAGE_SIZE
): Promise<BackfillSensorEventPage> {
  if (isMockApiEnabled) {
    return normalizeBackfillSensorEventPage(await mockApi.listBackfillSensorEvents(id, page, pageSize))
  }
  const params = buildBackfillSensorPageParams(page, pageSize)
  return request<BackfillSensorEventPage>(`/backfill-sensors/${encodeURIComponent(id)}/events?${params.toString()}`).then(
    normalizeBackfillSensorEventPage
  )
}

function pickJobAccelerationText(...values: unknown[]) {
  for (const value of values) {
    const text = String(value ?? '').trim()
    if (text) {
      return text
    }
  }
  return ''
}

function normalizeJobAccelerationConfigResponse(raw?: Partial<JobAccelerationConfig> | null): JobAccelerationConfig {
  return {
    enabled: Boolean(raw?.enabled),
    targetSourceId: pickJobAccelerationText((raw as any)?.targetSourceId, (raw as any)?.targetSourceID),
    targetCluster: pickJobAccelerationText((raw as any)?.targetCluster),
    engineMode: raw?.engineMode === 'replacing_merge_tree' ? 'replacing_merge_tree' : 'merge_tree',
    versionField: pickJobAccelerationText((raw as any)?.versionField) || undefined,
    partitionEnabled: Boolean((raw as any)?.partitionEnabled),
    partitionExpression: pickJobAccelerationText((raw as any)?.partitionExpression),
    ttlDays: Math.max(0, Math.trunc(Number((raw as any)?.ttlDays ?? 0) || 0))
  }
}

function normalizeJobAccelerationArtifactResponse(raw: any, index: number): JobAccelerationArtifact {
  const fallbackKey = index === 0 ? 'ck-ddl' : index === 1 ? 'flink-sql' : 'flink-deployment'
  const key = raw?.key === 'ck-ddl' || raw?.key === 'flink-sql' || raw?.key === 'flink-deployment'
    ? raw.key
    : fallbackKey
  return {
    key,
    label: pickJobAccelerationText(raw?.label) || key,
    language: raw?.language === 'yaml' ? 'yaml' : 'sql',
    content: pickJobAccelerationText(raw?.content),
    description: pickJobAccelerationText(raw?.description) || undefined
  }
}

function normalizeJobAccelerationRunResponse(raw: any, index: number): JobAccelerationRun {
  const status = pickJobAccelerationText(raw?.status, raw?.state) || 'unknown'
  return {
    id: pickJobAccelerationText(raw?.id) || `run-${index + 1}`,
    label: pickJobAccelerationText(raw?.label) || `最近同步 ${index + 1}`,
    status,
    statusLabel: pickJobAccelerationText(raw?.statusLabel, raw?.stateLabel, status) || 'unknown',
    statusTone: pickJobAccelerationText(raw?.statusTone, status) || 'unknown',
    finishedAt: pickJobAccelerationText(raw?.finishedAt) || undefined,
    snapshotId: pickJobAccelerationText(raw?.snapshotId) || '未知',
    rowsDisplay: pickJobAccelerationText(raw?.rowsDisplay) || '未知',
    lagDisplay: pickJobAccelerationText(raw?.lagDisplay) || '未知'
  }
}

function normalizeJobAccelerationStatusResponse(raw?: Partial<JobAccelerationStatus> | null): JobAccelerationStatus | undefined {
  if (!raw) {
    return undefined
  }
  const recentRunsSource = (raw as any)?.recentRuns ?? (raw as any)?.recentSyncs ?? (raw as any)?.syncRecords
  const recentRuns = Array.isArray(recentRunsSource)
    ? recentRunsSource.map((item, index) => normalizeJobAccelerationRunResponse(item, index))
    : []
  return {
    enabled: Boolean(raw.enabled),
    status: pickJobAccelerationText((raw as any)?.status, (raw as any)?.state) || 'unknown',
    statusTone: pickJobAccelerationText((raw as any)?.statusTone, (raw as any)?.status, (raw as any)?.state) || undefined,
    statusLabel: pickJobAccelerationText((raw as any)?.statusLabel, (raw as any)?.stateLabel) || '状态未知',
    mode: pickJobAccelerationText((raw as any)?.mode) || 'detail',
    modeLabel: pickJobAccelerationText((raw as any)?.modeLabel) || '明细加速',
    targetCluster: pickJobAccelerationText((raw as any)?.targetCluster),
    targetDatabase: pickJobAccelerationText((raw as any)?.targetDatabase, (raw as any)?.targetDb, (raw as any)?.ckDatabase),
    targetTable: pickJobAccelerationText((raw as any)?.targetTable, (raw as any)?.targetTbl, (raw as any)?.ckTable),
    businessTimeField: pickJobAccelerationText((raw as any)?.businessTimeField) || undefined,
    engineStrategy: pickJobAccelerationText((raw as any)?.engineStrategy) || 'auto',
    engineStrategyLabel: pickJobAccelerationText((raw as any)?.engineStrategyLabel) || '自动推荐',
    enginePreview: pickJobAccelerationText((raw as any)?.enginePreview),
    syncMethod: pickJobAccelerationText((raw as any)?.syncMethod),
    syncIntervalValue: Math.max(0, Math.trunc(Number((raw as any)?.syncIntervalValue ?? 0) || 0)),
    syncIntervalUnit: ((raw as any)?.syncIntervalUnit || 'minute') as JobAccelerationStatus['syncIntervalUnit'],
    initialLoadValue: Math.max(0, Math.trunc(Number((raw as any)?.initialLoadValue ?? 0) || 0)),
    initialLoadUnit: ((raw as any)?.initialLoadUnit || 'day') as JobAccelerationStatus['initialLoadUnit'],
    hotRetentionValue: Math.max(0, Math.trunc(Number((raw as any)?.hotRetentionValue ?? 0) || 0)),
    hotRetentionUnit: ((raw as any)?.hotRetentionUnit || 'day') as JobAccelerationStatus['hotRetentionUnit'],
    partitionBy: pickJobAccelerationText((raw as any)?.partitionBy),
    orderBy: pickJobAccelerationText((raw as any)?.orderBy),
    ttlExpression: pickJobAccelerationText((raw as any)?.ttlExpression),
    lastSyncAt: pickJobAccelerationText((raw as any)?.lastSyncAt) || undefined,
    lastSyncDisplay: pickJobAccelerationText((raw as any)?.lastSyncDisplay) || '待回传',
    lagDisplay: pickJobAccelerationText((raw as any)?.lagDisplay) || '待回传',
    lastSnapshotId: pickJobAccelerationText((raw as any)?.lastSnapshotId, (raw as any)?.snapshotId) || '待回传',
    ddlPreview: pickJobAccelerationText((raw as any)?.ddlPreview, (raw as any)?.ddl),
    recentRuns
  }
}

function normalizeJobAccelerationPreviewResponse(raw?: Partial<JobAccelerationPreview> | null): JobAccelerationPreview {
  const artifacts = Array.isArray((raw as any)?.artifacts)
    ? (raw as any).artifacts.map((item: any, index: number) => normalizeJobAccelerationArtifactResponse(item, index))
    : []
  const syncPolicies = Array.isArray((raw as any)?.syncPolicies)
    ? (raw as any).syncPolicies.map((item: any) => ({
        label: pickJobAccelerationText(item?.label),
        value: pickJobAccelerationText(item?.value)
      }))
    : []
  return {
    enabled: Boolean(raw?.enabled),
    targetCluster: pickJobAccelerationText((raw as any)?.targetCluster),
    targetDatabase: pickJobAccelerationText((raw as any)?.targetDatabase, (raw as any)?.targetDb, (raw as any)?.ckDatabase),
    targetTable: pickJobAccelerationText((raw as any)?.targetTable, (raw as any)?.targetTbl, (raw as any)?.ckTable),
    syncModeLabel: pickJobAccelerationText((raw as any)?.syncModeLabel) || '待生成',
    engineName: pickJobAccelerationText((raw as any)?.engineName),
    engineLabel: pickJobAccelerationText((raw as any)?.engineLabel) || '待生成',
    engineExpression: pickJobAccelerationText((raw as any)?.engineExpression),
    engineDescription: pickJobAccelerationText((raw as any)?.engineDescription),
    orderByLabel: pickJobAccelerationText((raw as any)?.orderByLabel),
    partitionByLabel: pickJobAccelerationText((raw as any)?.partitionByLabel),
    partitionBySql: pickJobAccelerationText((raw as any)?.partitionBySql, (raw as any)?.partitionBySQL),
    ttlLabel: pickJobAccelerationText((raw as any)?.ttlLabel),
    ttlSql: pickJobAccelerationText((raw as any)?.ttlSql, (raw as any)?.ttlSQL),
    ddl: pickJobAccelerationText((raw as any)?.ddl),
    flinkSql: pickJobAccelerationText((raw as any)?.flinkSql) || undefined,
    runnerConfigYaml: pickJobAccelerationText((raw as any)?.runnerConfigYaml) || undefined,
    flinkDeploymentYaml: pickJobAccelerationText((raw as any)?.flinkDeploymentYaml) || undefined,
    resources: (raw as any)?.resources ? { ...(raw as any).resources } : undefined,
    artifacts,
    syncPolicies
  }
}

function normalizeJobAccelerationDetailResponse(raw: JobAccelerationDetail): JobAccelerationDetail {
  const targetSourceId = pickJobAccelerationText((raw as any)?.targetSource?.id)
  const config = normalizeJobAccelerationConfigResponse((raw as any)?.config)
  const recommendedConfig = normalizeJobAccelerationConfigResponse((raw as any)?.recommendedConfig ?? (raw as any)?.config)
  if (!config.targetSourceId && targetSourceId) {
    config.targetSourceId = targetSourceId
  }
  if (!recommendedConfig.targetSourceId && targetSourceId) {
    recommendedConfig.targetSourceId = targetSourceId
  }
  return {
    ...raw,
    jobId: pickJobAccelerationText((raw as any)?.jobId),
    jobName: pickJobAccelerationText((raw as any)?.jobName),
    assetId: pickJobAccelerationText((raw as any)?.assetId),
    catalog: pickJobAccelerationText((raw as any)?.catalog),
    database: pickJobAccelerationText((raw as any)?.database),
    table: pickJobAccelerationText((raw as any)?.table),
    sourceName: pickJobAccelerationText((raw as any)?.sourceName),
    fields: Array.isArray((raw as any)?.fields) ? [...(raw as any).fields] : [],
    config,
    recommendedConfig,
    preview: normalizeJobAccelerationPreviewResponse((raw as any)?.preview),
    status: normalizeJobAccelerationStatusResponse((raw as any)?.status),
    runtime: normalizeJobAccelerationStatusResponse((raw as any)?.runtime),
    targetSource: (raw as any)?.targetSource,
    warnings: Array.isArray((raw as any)?.warnings)
      ? (raw as any).warnings.map((item: unknown) => String(item ?? '').trim()).filter(Boolean)
      : [],
    updatedAt: pickJobAccelerationText((raw as any)?.updatedAt) || undefined
  }
}

export const api = {
  login(payload: LoginPayload) {
    if (isMockApiEnabled) {
      return mockApi.login(payload)
    }
    return request<LoginResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  currentUser() {
    if (isMockApiEnabled) {
      return mockApi.currentUser()
    }
    return request<AuthContext>('/auth/me')
  },
  getDashboard() {
    if (isMockApiEnabled) {
      return mockApi.getDashboard()
    }
    return request<DashboardSummary>('/dashboard')
  },
  getLineageMap(query: LineageMapQuery = {}) {
    if (isMockApiEnabled) {
      return mockApi.getLineageMap(query)
    }
    const params = new URLSearchParams()
    if (query.mode) params.set('mode', query.mode)
    if (query.scope) params.set('scope', query.scope)
    if (query.nodeId) params.set('nodeId', query.nodeId)
    if (query.q) params.set('q', query.q)
    if (query.depth) params.set('depth', String(query.depth))
    if (query.refresh) params.set('refresh', 'true')
    const suffix = params.toString()
    return request<LineageMap>(`/lineage/map${suffix ? `?${suffix}` : ''}`)
  },
  listTenants() {
    if (isMockApiEnabled) {
      return mockApi.listTenants()
    }
    return request<TenantSummary[]>('/admin/tenants')
  },
  createTenant(payload: CreateTenantPayload) {
    if (isMockApiEnabled) {
      return mockApi.createTenant(payload)
    }
    return request<TenantSummary>('/admin/tenants', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  updateTenant(id: string, payload: UpdateTenantPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateTenant(id, payload)
    }
    return request<TenantSummary>(`/admin/tenants/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  deleteTenant(id: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteTenant(id)
    }
    return request<void>(`/admin/tenants/${id}`, {
      method: 'DELETE'
    })
  },
  listUsers() {
    if (isMockApiEnabled) {
      return mockApi.listUsers()
    }
    return request<ManagedUser[]>('/admin/users')
  },
  createUser(payload: CreateUserPayload) {
    if (isMockApiEnabled) {
      return mockApi.createUser(payload)
    }
    return request<ManagedUser>('/admin/users', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  updateUser(id: string, payload: UpdateUserPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateUser(id, payload)
    }
    return request<ManagedUser>(`/admin/users/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  deleteUser(id: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteUser(id)
    }
    return request<void>(`/admin/users/${id}`, {
      method: 'DELETE'
    })
  },
  listOperationAudits(page = 1, pageSize = 20, query: OperationAuditQuery = {}) {
    if (isMockApiEnabled) {
      return mockApi.listOperationAudits(page, pageSize, query)
    }
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize)
    })
    if (query.q?.trim()) params.set('q', query.q.trim())
    if (query.method) params.set('method', query.method)
    if (typeof query.success === 'boolean') params.set('success', String(query.success))
    if (query.tenantId?.trim()) params.set('tenantId', query.tenantId.trim())
    if (query.userId?.trim()) params.set('userId', query.userId.trim())
    if (query.resourceType?.trim()) params.set('resourceType', query.resourceType.trim())
    return request<OperationAuditPage>(`/admin/audits?${params.toString()}`)
  },
  getOperationAudit(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getOperationAudit(id)
    }
    return request<OperationAudit>(`/admin/audits/${id}`)
  },
  listSources() {
    if (isMockApiEnabled) {
      return mockApi.listSources()
    }
    return request<SourceInstance[]>('/sources')
  },
  getSource(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getSource(id)
    }
    return request<SourceInstance>(`/sources/${id}`)
  },
  createSource(payload: CreateSourcePayload) {
    if (isMockApiEnabled) {
      return mockApi.createSource(payload)
    }
    return request<SourceInstance>('/sources', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  uploadExcelSource(file: File) {
    if (isMockApiEnabled) {
      return mockApi.uploadExcelSource(file)
    }
    const form = new FormData()
    form.append('file', file)
    return request<ExcelUploadResult>('/sources/excel', {
      method: 'POST',
      body: form
    })
  },
  updateSource(id: string, payload: UpdateSourcePayload) {
    if (isMockApiEnabled) {
      return mockApi.updateSource(id, payload)
    }
    return request<SourceInstance>(`/sources/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  deleteSource(id: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteSource(id)
    }
    return request<void>(`/sources/${id}`, {
      method: 'DELETE'
    })
  },
  testSource(id: string) {
    if (isMockApiEnabled) {
      return mockApi.testSource(id)
    }
    return request<SourceInstance>(`/sources/${id}/test`, {
      method: 'POST'
    })
  },
  discoverSource(id: string, databaseNames?: string[]) {
    if (isMockApiEnabled) {
      return mockApi.discoverSource(id, databaseNames)
    }
    const payload: DiscoverSourcePayload = { databaseNames }
    return request<DiscoverSourceResult>(`/sources/${id}/discover`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  listSourceTables(id: string, page = 1, pageSize = 20, query: SourceTablePageQuery = {}) {
    if (isMockApiEnabled) {
      return mockApi.listSourceTables(id, page, pageSize, query)
    }
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize)
    })
    if (query.query?.trim()) {
      params.set('query', query.query.trim())
    }
    if (query.database?.trim()) {
      params.set('database', query.database.trim())
    }
    return request<SourceTablePage>(`/sources/${id}/tables?${params.toString()}`)
  },
  listJobs() {
    if (isMockApiEnabled) {
      return mockApi.listJobs()
    }
    return request<SyncJob[]>('/jobs')
  },
  listJobsPage(page = 1, pageSize = 20, query: JobPageQuery = {}) {
    if (isMockApiEnabled) {
      return mockApi.listJobsPage(page, pageSize, query)
    }
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize)
    })
    if (query.query?.trim()) {
      params.set('query', query.query.trim())
    }
    if (query.syncMode) {
      params.set('syncMode', query.syncMode)
    }
    if (query.lastRunStatus) {
      params.set('lastRunStatus', query.lastRunStatus)
    }
    if (query.includeBackfillClones) {
      params.set('includeBackfillClones', 'true')
    }
    return request<JobPageResponse>(`/jobs/page?${params.toString()}`)
  },
  listUsableSources() {
    if (isMockApiEnabled) {
      return mockApi.listUsableSources()
    }
    return request<UsableSource[]>('/jobs/catalog/sources')
  },
  listLakehouseCatalogTables() {
    if (isMockApiEnabled) {
      return mockApi.listLakehouseCatalogTables()
    }
    return request<LakehouseCatalogTable[]>('/jobs/catalog/lakehouse/tables')
  },
  getLakehouseTableStructure(catalog: string, database: string, table: string) {
    if (isMockApiEnabled) {
      return mockApi.getLakehouseTableStructure(catalog, database, table)
    }
    const params = new URLSearchParams({ catalog, database, table })
    return request<LakehouseTableStructureDetail>(`/jobs/catalog/lakehouse/table-structure?${params.toString()}`)
  },
  listLakehouseAssets(query: LakehouseAssetListQuery = {}) {
    if (isMockApiEnabled) {
      return mockApi.listLakehouseAssets(query)
    }
    const params = new URLSearchParams()
    params.set('page', String(query.page ?? 1))
    params.set('pageSize', String(query.pageSize ?? 20))
    if (query.keyword?.trim()) {
      params.set('keyword', query.keyword.trim())
    }
    if (query.quality) {
      params.set('quality', query.quality)
    }
    if (query.sourceMode?.trim()) {
      params.set('sourceMode', query.sourceMode.trim())
    }
    if (query.partition?.trim()) {
      params.set('partition', query.partition.trim())
    }
    if (query.refresh) {
      params.set('refresh', '1')
    }
    const suffix = params.toString()
    return request<LakehouseAssetListResult>(suffix ? `/lakehouse/assets?${suffix}` : '/lakehouse/assets')
  },
  getLakehouseAssetOverview(refresh = false) {
    if (isMockApiEnabled) {
      return mockApi.getLakehouseAssetOverview()
    }
    return request<LakehouseAssetOverview>(`/lakehouse/assets/overview${refresh ? '?refresh=1' : ''}`)
  },
  getLakehouseAsset(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getLakehouseAsset(id)
    }
    return request<LakehouseAssetDetail>(`/lakehouse/assets/${encodeURIComponent(id)}`)
  },
  listBackfillSensors(page = 1, pageSize = 20, query: BackfillSensorPageQuery = {}) {
    if (isMockApiEnabled) {
      return mockApi.listBackfillSensors(page, pageSize, query)
    }
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize)
    })
    if (query.query?.trim()) {
      params.set('query', query.query.trim())
    }
    if (query.status) {
      params.set('status', query.status)
    }
    return request<BackfillSensorPage>(`/backfill-sensors?${params.toString()}`).then(normalizeBackfillSensorPage)
  },
  getBackfillSensor(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getBackfillSensor(id)
    }
    return request<BackfillSensor>(`/backfill-sensors/${encodeURIComponent(id)}`).then(normalizeBackfillSensor)
  },
  createBackfillSensor(payload: BackfillSensorUpsertPayload) {
    if (isMockApiEnabled) {
      return mockApi.createBackfillSensor(payload)
    }
    return request<BackfillSensor>('/backfill-sensors', {
      method: 'POST',
      body: JSON.stringify(normalizeBackfillSensorUpsertPayload(payload))
    }).then(normalizeBackfillSensor)
  },
  updateBackfillSensor(id: string, payload: BackfillSensorUpsertPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateBackfillSensor(id, payload)
    }
    return request<BackfillSensor>(`/backfill-sensors/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(normalizeBackfillSensorUpsertPayload(payload))
    }).then(normalizeBackfillSensor)
  },
  setBackfillSensorStatus(id: string, status: BackfillSensorStatus) {
    if (isMockApiEnabled) {
      return mockApi.setBackfillSensorStatus(id, status)
    }
    return request<BackfillSensor>(`/backfill-sensors/${encodeURIComponent(id)}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status })
    }).then(normalizeBackfillSensor)
  },
  runBackfillSensor(id: string) {
    if (isMockApiEnabled) {
      return mockApi.runBackfillSensor(id)
    }
    return request<BackfillSensor>(`/backfill-sensors/${encodeURIComponent(id)}/run`, {
      method: 'POST'
    }).then(normalizeBackfillSensor)
  },
  listBackfillSensorTablesPage(page = 1, pageSize = 20, query: BackfillSensorOptionPageQuery = {}) {
    return fetchBackfillSensorTablesPage(page, pageSize, query)
  },
  async listBackfillSensorTables(query: BackfillSensorOptionPageQuery = {}) {
    return collectBackfillSensorPageItems(
      (page, pageSize) => fetchBackfillSensorTablesPage(page, pageSize, query),
      BACKFILL_SENSOR_OPTION_PAGE_SIZE
    )
  },
  getBackfillSensorTable(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getBackfillSensorTable(id)
    }
    return request<BackfillSensorTableDetail>(`/backfill-sensors/tables/${encodeURIComponent(id)}`).then(
      normalizeBackfillSensorTableDetail
    )
  },
  listBackfillSensorTriggerTargetsPage(
    type: BackfillSensorTriggerType,
    page = 1,
    pageSize = 20,
    query: BackfillSensorOptionPageQuery = {}
  ) {
    return fetchBackfillSensorTriggerTargetsPage(type, page, pageSize, query)
  },
  async listBackfillSensorTriggerTargets(type: BackfillSensorTriggerType, query: BackfillSensorOptionPageQuery = {}) {
    return collectBackfillSensorPageItems(
      (page, pageSize) => fetchBackfillSensorTriggerTargetsPage(type, page, pageSize, query),
      BACKFILL_SENSOR_OPTION_PAGE_SIZE
    )
  },
  listBackfillSensorEventsPage(id: string, page = 1, pageSize = BACKFILL_SENSOR_EVENT_PAGE_SIZE) {
    return fetchBackfillSensorEventsPage(id, page, pageSize)
  },
  async listBackfillSensorEvents(id: string) {
    return collectBackfillSensorPageItems(
      (page, pageSize) => fetchBackfillSensorEventsPage(id, page, pageSize),
      BACKFILL_SENSOR_EVENT_PAGE_SIZE
    )
  },
  listUsableSourceTables(id: string) {
    if (isMockApiEnabled) {
      return mockApi.listUsableSourceTables(id)
    }
    return request<UsableSourceTable[]>(`/jobs/catalog/sources/${id}/tables`)
  },
  getUsableSourceTable(id: string, tableId: string) {
    if (isMockApiEnabled) {
      return mockApi.getUsableSourceTable(id, tableId)
    }
    return request<UsableSourceTableDetail>(`/jobs/catalog/sources/${id}/tables/${tableId}`)
  },
  getJobAcceleration(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getJobAcceleration(id).then(normalizeJobAccelerationDetailResponse)
    }
    return request<JobAccelerationDetail>(`/jobs/${encodeURIComponent(id)}/acceleration`).then(normalizeJobAccelerationDetailResponse)
  },
  previewJobAcceleration(id: string, payload: JobAccelerationPreviewPayload) {
    if (isMockApiEnabled) {
      return mockApi.previewJobAcceleration(id, payload).then(normalizeJobAccelerationPreviewResponse)
    }
    return request<JobAccelerationPreview>(`/jobs/${encodeURIComponent(id)}/acceleration/preview`, {
      method: 'POST',
      body: JSON.stringify(payload)
    }).then(normalizeJobAccelerationPreviewResponse)
  },
  updateJobAcceleration(id: string, payload: UpdateJobAccelerationPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateJobAcceleration(id, payload).then(normalizeJobAccelerationDetailResponse)
    }
    return request<JobAccelerationDetail>(`/jobs/${encodeURIComponent(id)}/acceleration`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    }).then(normalizeJobAccelerationDetailResponse)
  },
  updateJobAccelerationArtifacts(id: string, payload: UpdateArtifactsPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateJobAccelerationArtifacts(id, payload)
    }
    return request<ArtifactPreview>(`/jobs/${encodeURIComponent(id)}/acceleration/artifacts`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  applyJobAcceleration(id: string) {
    if (isMockApiEnabled) {
      return mockApi.applyJobAcceleration(id).then(normalizeJobAccelerationDetailResponse)
    }
    return request<JobAccelerationDetail>(`/jobs/${encodeURIComponent(id)}/acceleration/apply`, {
      method: 'POST'
    }).then(normalizeJobAccelerationDetailResponse)
  },
  updateLakehouseAssetAcceleration(id: string, payload: UpdateJobAccelerationPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateLakehouseAssetAcceleration(id, payload).then(normalizeJobAccelerationDetailResponse)
    }
    return request<JobAccelerationDetail>(`/lakehouse/assets/${encodeURIComponent(id)}/acceleration`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    }).then(normalizeJobAccelerationDetailResponse)
  },
  createJob(payload: Partial<SyncJob>) {
    if (isMockApiEnabled) {
      return mockApi.createJob(payload)
    }
    return request<SyncJob>('/jobs', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  cloneJob(id: string, payload: CloneJobPayload) {
    if (isMockApiEnabled) {
      return mockApi.cloneJob(id, payload)
    }
    return request<SyncJob>(`/jobs/${id}/clone`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  getJob(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getJob(id)
    }
    return request<SyncJob>(`/jobs/${id}`)
  },
  getJobRuns(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getJobRuns(id)
    }
    return request<JobRunOverview>(`/jobs/${id}/runs`)
  },
  getJobObservability(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getJobObservability(id)
    }
    return request<JobObservability>(`/jobs/${id}/observability`)
  },
  getJobGrafanaEmbedUrl(id: string) {
    return request<GrafanaEmbedURL>(`/jobs/${id}/grafana-embed-url`)
  },
  getJobFlinkSummary(id: string) {
    return request<FlinkRuntimeSummary | null>(`/jobs/${id}/flink-summary`)
  },
  jobRuntimeLogs(id: string) {
    if (isMockApiEnabled) {
      return mockApi.jobRuntimeLogs(id)
    }
    return requestWithTimeout<RuntimeLogSnapshot>(
      `/jobs/${id}/runtime-logs`,
      undefined,
      20000,
      '日志加载超时，请稍后重试'
    )
  },
  analyzeJobRuntimeLogs(id: string, payload: AnalyzeRuntimeLogsPayload) {
    if (isMockApiEnabled) {
      return mockApi.analyzeJobRuntimeLogs(id, payload)
    }
    return request<RuntimeLogAnalysis>(`/jobs/${id}/runtime-logs/ai-analysis`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  diagnoseJob(id: string, payload: AnalyzeRuntimeLogsPayload) {
    if (isMockApiEnabled) {
      return mockApi.diagnoseJob(id, payload)
    }
    return request<RuntimeLogAnalysis>(`/jobs/${id}/ai-diagnosis`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  streamDiagnoseJob(id: string, payload: AnalyzeRuntimeLogsPayload, options: StreamTextOptions = {}) {
    if (isMockApiEnabled) {
      return mockApi.streamDiagnoseJob(id, payload, options)
    }
    return streamText(`/jobs/${id}/ai-diagnosis/stream`, payload, options)
  },
  async streamJobRuntimeLogAnalysis(
    id: string,
    payload: AnalyzeRuntimeLogsPayload,
    options: StreamTextOptions = {}
  ) {
    if (isMockApiEnabled) {
      return mockApi.streamJobRuntimeLogAnalysis(id, payload, options)
    }
    return streamText(`/jobs/${id}/runtime-logs/ai-analysis/stream`, payload, options)
  },
  deleteJob(id: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteJob(id)
    }
    return request<void>(`/jobs/${id}`, {
      method: 'DELETE'
    })
  },
  updateJob(id: string, payload: UpdateJobPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateJob(id, payload)
    }
    return request<SyncJob>(`/jobs/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  updateJobArtifacts(id: string, payload: UpdateArtifactsPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateJobArtifacts(id, payload)
    }
    return request<ArtifactPreview>(`/jobs/${id}/artifacts`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  resetJobArtifacts(id: string) {
    if (isMockApiEnabled) {
      return mockApi.resetJobArtifacts(id)
    }
    return request<ArtifactPreview>(`/jobs/${id}/artifacts`, {
      method: 'DELETE'
    })
  },
  generateJobAISQL(id: string, payload: GenerateAISQLPayload) {
    if (isMockApiEnabled) {
      return mockApi.generateJobAISQL(id, payload)
    }
    return request<AISQLSuggestion>(`/jobs/${id}/ai-sql`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  applyJobAISQL(id: string, payload: ApplyAISQLPayload) {
    if (isMockApiEnabled) {
      return mockApi.applyJobAISQL(id, payload)
    }
    return request<ArtifactPreview>(`/jobs/${id}/ai-sql`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  flinkSQLAgentChat(id: string, payload: FlinkSQLAgentChatPayload) {
    if (isMockApiEnabled) {
      return mockApi.flinkSQLAgentChat(id, payload)
    }
    return requestWithTimeout<FlinkSQLAgentChatResult>(
      `/jobs/${id}/flink-sql/ai/chat`,
      {
        method: 'POST',
        body: JSON.stringify(payload)
      },
      620000,
      'AI 生成/发布监测超时，请稍后重试'
    )
  },
  publishFlinkSQL(id: string, sql: string) {
    if (isMockApiEnabled) {
      return mockApi.publishFlinkSQL(id, sql)
    }
    return request<JobRelease>(`/jobs/${id}/flink-sql/publish`, {
      method: 'POST',
      body: JSON.stringify({ sql })
    })
  },

  previewJob(id: string) {
    if (isMockApiEnabled) {
      return mockApi.previewJob(id)
    }
    return request<ArtifactPreview>(`/jobs/${id}/preview`, {
      method: 'POST'
    })
  },
  releaseJob(id: string) {
    if (isMockApiEnabled) {
      return mockApi.releaseJob(id)
    }
    return request<JobRelease>(`/jobs/${id}/release`, {
      method: 'POST'
    })
  },
  syncJobSchedule(id: string) {
    if (isMockApiEnabled) {
      return mockApi.syncJobSchedule(id)
    }
    return request<ArtifactPreview>(`/jobs/${id}/schedule/sync`, {
      method: 'POST'
    })
  },
  deleteJobRuntime(id: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteJobRuntime(id)
    }
    return request<void>(`/jobs/${id}/runtime`, {
      method: 'DELETE'
    })
  },
  listJobReleases(id: string) {
    if (isMockApiEnabled) {
      return mockApi.listJobReleases(id)
    }
    return request<JobRelease[]>(`/jobs/${id}/releases`)
  },
  rollbackJobRelease(id: string, releaseId: string) {
    if (isMockApiEnabled) {
      return mockApi.rollbackJobRelease(id, releaseId)
    }
    return request<JobRelease>(`/jobs/${id}/releases/${releaseId}/rollback`, {
      method: 'POST'
    })
  },
  deleteJobRelease(id: string, releaseId: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteJobRelease(id, releaseId)
    }
    return request<void>(`/jobs/${id}/releases/${releaseId}`, {
      method: 'DELETE'
    })
  },
  listDAGs() {
    if (isMockApiEnabled) {
      return mockApi.listDAGs()
    }
    return request<DAGWorkflow[]>('/dags')
  },
  listDAGsPage(page = 1, pageSize = 20, query = '') {
    if (isMockApiEnabled) {
      return mockApi.listDAGsPage(page, pageSize, query)
    }
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize)
    })
    if (query.trim()) {
      params.set('query', query.trim())
    }
    return request<DAGPageResponse>(`/dags/page?${params.toString()}`)
  },
  createDAG(payload: CreateDAGPayload) {
    if (isMockApiEnabled) {
      return mockApi.createDAG(payload)
    }
    return request<DAGWorkflow>('/dags', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  getDAG(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getDAG(id)
    }
    return request<DAGWorkflow>(`/dags/${id}`)
  },
  getDAGRuntime(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getDAGRuntime(id)
    }
    return request<DAGRuntimeSnapshot>(`/dags/${id}/runtime`)
  },
  updateDAG(id: string, payload: UpdateDAGPayload) {
    if (isMockApiEnabled) {
      return mockApi.updateDAG(id, payload)
    }
    return request<DAGWorkflow>(`/dags/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  deleteDAG(id: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteDAG(id)
    }
    return request<void>(`/dags/${id}`, {
      method: 'DELETE'
    })
  },
  saveDAGGraph(id: string, payload: SaveDAGGraphPayload) {
    if (isMockApiEnabled) {
      return mockApi.saveDAGGraph(id, payload)
    }
    return request<DAGWorkflow>(`/dags/${id}/graph`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  listManualBackfillTargets(
    type: ManualBackfillTargetType,
    page = 1,
    pageSize = 20,
    query: ManualBackfillTargetQuery = {}
  ) {
    if (isMockApiEnabled) {
      return mockApi.listManualBackfillTargets(type, page, pageSize, query)
    }
    const params = new URLSearchParams({ type, page: String(page), pageSize: String(pageSize) })
    if (query.query?.trim()) params.set('query', query.query.trim())
    return request<ManualBackfillTargetPage>(`/manual-backfills/targets?${params.toString()}`)
  },
  getManualBackfillTarget(type: ManualBackfillTargetType, id: string) {
    if (isMockApiEnabled) {
      return mockApi.getManualBackfillTarget(type, id)
    }
    return request<ManualBackfillTarget>(
      `/manual-backfills/targets/${encodeURIComponent(type)}/${encodeURIComponent(id)}`
    )
  },
  createManualBackfillBatch(payload: CreateManualBackfillBatchPayload) {
    if (isMockApiEnabled) {
      return mockApi.createManualBackfillBatch(payload)
    }
    const requestKey = payload.requestKey?.trim()
    return request<ManualBackfillBatch>('/manual-backfills', {
      method: 'POST',
      headers: requestKey ? { 'Idempotency-Key': requestKey } : undefined,
      body: JSON.stringify(payload)
    })
  },
  listManualBackfillBatches(page = 1, pageSize = 20, query: ManualBackfillBatchQuery = {}) {
    if (isMockApiEnabled) {
      return mockApi.listManualBackfillBatches(page, pageSize, query)
    }
    const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) })
    if (query.status) params.set('status', query.status)
    if (query.targetType) params.set('targetType', query.targetType)
    if (query.query?.trim()) params.set('query', query.query.trim())
    return request<ManualBackfillBatchPage>(`/manual-backfills?${params.toString()}`)
  },
  getManualBackfillBatch(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getManualBackfillBatch(id)
    }
    return request<ManualBackfillBatchDetail>(`/manual-backfills/${encodeURIComponent(id)}`)
  },
  cancelManualBackfillBatch(id: string) {
    if (isMockApiEnabled) {
      return mockApi.cancelManualBackfillBatch(id)
    }
    return request<ManualBackfillBatch>(`/manual-backfills/${encodeURIComponent(id)}/cancel`, {
      method: 'POST'
    })
  },
  deleteManualBackfillBatch(id: string) {
    if (isMockApiEnabled) {
      return mockApi.deleteManualBackfillBatch(id)
    }
    return request<void>(`/manual-backfills/${encodeURIComponent(id)}`, {
      method: 'DELETE'
    })
  },
  runDAGOnce(id: string, payload?: RunDAGPayload) {
    if (isMockApiEnabled) {
      return mockApi.runDAGOnce(id, payload)
    }
    return request<DAGRun>(`/dags/${id}/run`, {
      method: 'POST',
      body: payload ? JSON.stringify(payload) : undefined
    })
  }
}
