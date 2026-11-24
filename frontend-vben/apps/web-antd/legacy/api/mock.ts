// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { authState, type AuthContext, type AuthTenant, type GlobalRole, type TenantRole } from '../auth'
import type { OperationAudit, OperationAuditPage, OperationAuditQuery } from '../types/audit'
import type {
  AISQLSuggestion,
  FlinkSQLAgentChatPayload,
  FlinkSQLAgentChatResult,
  ArtifactPreview,
  ClickHouseProtocol,
  DAGNode,
  DAGNodeRun,
  DAGRuntimeSnapshot,
  DAGRun,
  DAGWorkflow,
  DashboardSummary,
  JobRelease,
  JobRun,
  JobRunEvent,
  JobRunStatus,
  MongoDBProtocol,
  RuntimeLogAnalysis,
  RuntimeLogSnapshot,
  SourceColumn,
  SourceIndex,
  SourceInstance,
  SourceTable,
  SyncJob
} from '../types/domain'
import type { LineageMap } from '../types/lineage'
import type {
  LakehouseAssetDetail,
  LakehouseAssetField,
  LakehouseAssetListQuery,
  LakehouseAssetSummary
} from '../types/lakehouse-assets'
import type {
  JobAccelerationConfig,
  JobAccelerationDetail,
  JobAccelerationEngineMode,
  JobAccelerationPreview,
  JobAccelerationPreviewPayload,
  JobAccelerationStatus,
  UpdateJobAccelerationPayload
} from '../types/job-acceleration'
import { BACKFILL_SENSOR_MAX_WINDOWS } from '../types/backfill-sensors'
import type {
  BackfillSensor,
  BackfillSensorCanonicalRangeType,
  BackfillSensorEvent,
  BackfillSensorEventPage,
  BackfillSensorEventTimeWindow,
  BackfillSensorEventTriggerTargetDetail,
  BackfillSensorGranularity,
  BackfillSensorIncomingRangeType,
  BackfillSensorOptionPageQuery,
  BackfillSensorPage,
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
  ManualBackfillBatchQuery,
  ManualBackfillTargetQuery,
  ManualBackfillTargetType
} from '../types/manual-backfill'
import {
  backfillSensorIntervalLabel,
  backfillSensorIntervalSeconds,
  backfillSensorScanIntervalLabel,
  deriveBackfillSensorInterval,
  buildBackfillSensorRangeSummary
} from '../components/backfill-sensors/backfillSensorPresentation'
import {
  getMockLakehouseAsset,
  getMockLakehouseAssetOverview,
  listMockLakehouseAssetPage,
  listMockLakehouseAssets
} from '../mocks/lakehouseAssets'
import {
  mockBackfillSensorEventRecords,
  mockBackfillSensors,
  mockBackfillSensorTableDetails,
  mockBackfillSensorTables,
  mockBackfillSensorTriggerTargets
} from '../mocks/backfillSensors'
import {
  cancelMockManualBackfillBatch,
  createMockManualBackfillBatch,
  deleteMockManualBackfillBatch,
  getMockManualBackfillBatch,
  getMockManualBackfillTarget,
  listMockManualBackfillBatches,
  listMockManualBackfillTargets
} from '../mocks/manualBackfills'
import type {
  AnalyzeRuntimeLogsPayload,
  ApplyAISQLPayload,
  CloneJobPayload,
  CreateDAGPayload,
  CreateSourcePayload,
  CreateTenantPayload,
  CreateUserPayload,
  ExcelUploadResult,
  GenerateAISQLPayload,
  JobPageQuery,
  JobPageResponse,
  LakehouseCatalogTable,
  LakehouseTableStructureDetail,
  LineageMapQuery,
  LoginPayload,
  LoginResponse,
  ManagedUser,
  RunDAGPayload,
  SaveDAGGraphPayload,
  SourceTablePage,
  SourceTablePageQuery,
  TenantSummary,
  UpdateArtifactsPayload,
  UpdateDAGPayload,
  UpdateJobPayload,
  UpdateSourcePayload,
  UpdateTenantPayload,
  UpdateUserPayload,
  UsableSource,
  UsableSourceTable,
  UsableSourceTableDetail
} from './client'
import { flinkDeploymentHasComponentMetrics } from '../utils/flinkComponentMetrics'
import { buildMockJobObservability } from '../mocks/jobObservability'
import { buildMockLineageMap } from './mockLineage'

interface StreamOptions {
  signal?: AbortSignal
  onChunk?: (chunk: string) => void
}

interface MockMembership {
  tenantId: string
  role: TenantRole
}

interface MockUser {
  id: string
  username: string
  displayName: string
  password: string
  globalRole: GlobalRole
  lastLoginAt?: string
  sessionNeverExpires?: boolean
  createdAt: string
  memberships: MockMembership[]
}

interface MockSource extends SourceInstance {
  tenantId: string
  password: string
  connectionUri?: string
}

interface MockTable extends SourceTable {
  tenantId: string
}

interface MockJob extends SyncJob {
  tenantId: string
}

interface MockDAG extends DAGWorkflow {
  tenantId: string
}

interface MockStoredArtifact extends ArtifactPreview {
  updatedAt: string
}

interface MockState {
  version: number
  tenants: TenantSummary[]
  users: MockUser[]
  sources: MockSource[]
  tables: MockTable[]
  jobs: MockJob[]
  jobRuns: JobRun[]
  jobReleases: JobRelease[]
  dags: MockDAG[]
  audits: OperationAudit[]
  artifacts: Record<string, MockStoredArtifact>
}

const LAKEHOUSE_SOURCE_ID = '__lakehouse__'
const MOCK_MODE_STORAGE_KEY = 'lakehouse-platform:mock-api-enabled'
const MOCK_STATE_STORAGE_KEY = 'lakehouse-platform:mock-state'
const MOCK_SESSION_STORAGE_KEY = 'lakehouse-platform:mock-session-user-id'
const MOCK_STATE_VERSION = 11
const DEFAULT_LATENCY_MS = 120
const BACKFILL_SENSOR_PAGE_SIZE_DEFAULT = 20
const BACKFILL_SENSOR_PAGE_SIZE_MAX = 100
const BACKFILL_SENSOR_OPTION_PAGE_SIZE_DEFAULT = 20
const BACKFILL_SENSOR_OPTION_PAGE_SIZE_MAX = 50
const BACKFILL_SENSOR_EVENT_PAGE_SIZE_DEFAULT = 20
const BACKFILL_SENSOR_EVENT_PAGE_SIZE_MAX = 100
const JOB_ACCELERATION_STORAGE_KEY = 'lakehouse-platform:mock-lakehouse-acceleration:v2'
const JOB_ACCELERATION_SYNC_MODE_LABEL = '常驻监听湖仓 snapshot，发现变化后刷新 ClickHouse 影子表并切换'
const JOB_ACCELERATION_CLUSTER_MACRO = '{cluster}'
const JOB_ACCELERATION_CLUSTER_OPTIONS = [JOB_ACCELERATION_CLUSTER_MACRO] as const

let memoryState: MockState | null = null
let backfillSensorsState = clone(mockBackfillSensors).map((sensor) => normalizeMockBackfillSensor(sensor))
let backfillSensorEventsState = clone(mockBackfillSensorEventRecords).map((event) =>
  toStoredMockBackfillSensorEvent({
    sensorId: event.summary.sensorId,
    ruleVersion: 1,
    snapshotId: event.detail.snapshotId,
    operation: event.detail.operation,
    status: event.summary.status,
    summary: event.summary.message,
    happenedAt: event.summary.happenedAt,
    timeWindow: buildMockBackfillSensorTimeWindowFromParts(
      event.summary.timeField,
      event.summary.granularity,
      event.summary.timeBucketValue
    ),
    triggerTarget: {
      type: event.triggerTarget.type,
      id: event.triggerTarget.id,
      name: event.triggerTarget.name
    }
  })
)

interface MockStoredBackfillSensorEvent extends BackfillSensorEvent {
  sensorId: string
  ruleVersion: number
}

type MockStoredBackfillSensor = BackfillSensor & {
  ruleVersion: number
}

type RawMockBackfillSensorEventTimeWindow = Partial<BackfillSensorEventTimeWindow> & {
  bucketValue?: string
  startTime?: string
  endTime?: string
  windowStart?: string
  windowEnd?: string
}

type RawMockBackfillSensorEventTriggerTarget = Partial<BackfillSensorEventTriggerTargetDetail> & {
  label?: string
  displayName?: string
}

type RawMockBackfillSensorEvent = Partial<BackfillSensorEvent> & {
  sensorId?: string
  ruleVersion?: number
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
  window?: RawMockBackfillSensorEventTimeWindow
  businessTimeWindow?: RawMockBackfillSensorEventTimeWindow
  triggerTarget?: RawMockBackfillSensorEventTriggerTarget
  triggerTargetInfo?: RawMockBackfillSensorEventTriggerTarget
  trigger?: RawMockBackfillSensorEventTriggerTarget
  timeWindow?: RawMockBackfillSensorEventTimeWindow
}

type RawMockBackfillSensor = Partial<BackfillSensor> & {
  ruleVersion?: number
  rangeType?: BackfillSensorIncomingRangeType
  partitionField?: string
  recentPartitionCount?: number
  partitionValues?: string
  partitionStart?: string
  partitionEnd?: string
}

function listMockBackfillSensorTables(): Promise<BackfillSensorTableSummary[]>
function listMockBackfillSensorTables(
  page: number,
  pageSize: number,
  query?: BackfillSensorOptionPageQuery
): Promise<BackfillSensorTablePage>
async function listMockBackfillSensorTables(page?: number, pageSize?: number, query: BackfillSensorOptionPageQuery = {}) {
  await wait()
  if (typeof page !== 'number' || typeof pageSize !== 'number') {
    return clone(collectAllMockBackfillItems((nextPage, nextPageSize) =>
      buildMockBackfillSensorTablePage(nextPage, nextPageSize, query)
    ))
  }
  return clone(buildMockBackfillSensorTablePage(page, pageSize, query))
}

function listMockBackfillSensorTriggerTargets(type: BackfillSensorTriggerType): Promise<BackfillSensorTriggerTarget[]>
function listMockBackfillSensorTriggerTargets(
  type: BackfillSensorTriggerType,
  page: number,
  pageSize: number,
  query?: BackfillSensorOptionPageQuery
): Promise<BackfillSensorTriggerTargetPage>
async function listMockBackfillSensorTriggerTargets(
  type: BackfillSensorTriggerType,
  page?: number,
  pageSize?: number,
  query: BackfillSensorOptionPageQuery = {}
) {
  await wait()
  if (type !== 'job' && type !== 'dag') {
    throw new Error('触发对象类型不合法')
  }
  if (typeof page !== 'number' || typeof pageSize !== 'number') {
    return clone(collectAllMockBackfillItems((nextPage, nextPageSize) =>
      buildMockBackfillSensorTriggerTargetPage(type, nextPage, nextPageSize, query)
    ))
  }
  return clone(buildMockBackfillSensorTriggerTargetPage(type, page, pageSize, query))
}

function listMockBackfillSensorEvents(id: string): Promise<BackfillSensorEvent[]>
function listMockBackfillSensorEvents(id: string, page: number, pageSize: number): Promise<BackfillSensorEventPage>
async function listMockBackfillSensorEvents(id: string, page?: number, pageSize?: number) {
  await wait()
  requireMockBackfillSensor(id)
  if (typeof page !== 'number' || typeof pageSize !== 'number') {
    return clone(buildMockBackfillSensorEventPage(id, 1, BACKFILL_SENSOR_EVENT_PAGE_SIZE_MAX).items)
  }
  return clone(buildMockBackfillSensorEventPage(id, page, pageSize))
}

export const isMockApiEnabled = resolveMockMode()

export const mockApi = {
  async login(payload: LoginPayload) {
    const cleanUsername = payload.username.trim().toLowerCase()
    const user = mutateState((state) => {
      const found = state.users.find((item) => item.username.toLowerCase() === cleanUsername)
      if (!found || found.password !== payload.password) {
        throw new Error('账号或密码错误')
      }
      found.lastLoginAt = isoNow()
      return found
    })
    await wait()
    persistSessionUserId(user.id)
    return clone(buildLoginResponse(user))
  },

  async currentUser() {
    await wait()
    return clone(buildAuthContext(requireCurrentUser()))
  },

  async getDashboard() {
    await wait()
    const jobs = listScopedJobs()
    const sources = listScopedSources()
    const releases = listScopedJobReleases()
    const tables = listScopedTables()
    return {
      sourceCount: sources.length,
      tableCount: tables.length,
      jobCount: jobs.length,
      publishedJobs: jobs.filter((job) => job.status === 'published').length,
      scheduledJobs: jobs.filter((job) => job.schedule.enabled).length,
      releaseCount: releases.length,
      aiUsageCount: 17
    } satisfies DashboardSummary
  },

  async getLineageMap(query: LineageMapQuery = {}) {
    await wait()
    return clone(buildMockLineageMap(listScopedJobs(), query, scopedTenants()))
  },

  async listTenants() {
    await wait()
    ensureSuperAdmin()
    return clone(getState().tenants.map((tenant) => decorateTenantSummary(tenant)))
  },

  async createTenant(payload: CreateTenantPayload) {
    ensureSuperAdmin()
    const tenant = mutateState((state) => {
      const code = payload.code.trim()
      const name = payload.name.trim()
      if (!code || !name) {
        throw new Error('租户编码和名称不能为空')
      }
      if (state.tenants.some((item) => item.code.toLowerCase() === code.toLowerCase())) {
        throw new Error(`租户编码已存在：${code}`)
      }
      const next: TenantSummary = {
        id: localId('tenant'),
        code,
        name,
        description: payload.description.trim(),
        builtIn: false,
        memberCount: 0,
        sourceCount: 0,
        jobCount: 0
      }
      state.tenants.unshift(next)
      recordAudit(state, {
        method: 'POST',
        path: '/admin/tenants',
        action: 'create_tenant',
        resourceType: 'tenant',
        resourceId: next.id,
        request: payload,
        platformLevel: true
      })
      return decorateTenantSummary(next, state)
    })
    await wait()
    return clone(tenant)
  },

  async updateTenant(id: string, payload: UpdateTenantPayload) {
    ensureSuperAdmin()
    const tenant = mutateState((state) => {
      const current = state.tenants.find((item) => item.id === id)
      if (!current) {
        throw new Error('租户不存在')
      }
      current.name = payload.name.trim() || current.name
      current.description = payload.description.trim()
      recordAudit(state, {
        method: 'PUT',
        path: `/admin/tenants/${id}`,
        action: 'update_tenant',
        resourceType: 'tenant',
        resourceId: id,
        request: payload,
        platformLevel: true
      })
      return decorateTenantSummary(current, state)
    })
    await wait()
    return clone(tenant)
  },

  async deleteTenant(id: string) {
    ensureSuperAdmin()
    mutateState((state) => {
      const current = state.tenants.find((item) => item.id === id)
      if (!current) {
        throw new Error('租户不存在')
      }
      if (current.builtIn) {
        throw new Error('内置租户不能删除')
      }
      if (state.sources.some((item) => item.tenantId === id) || state.jobs.some((item) => item.tenantId === id)) {
        throw new Error('该租户下仍存在数据源或任务，请先清理资源')
      }
      if (state.users.some((item) => item.memberships.some((membership) => membership.tenantId === id))) {
        throw new Error('该租户下仍有关联账号，请先调整成员关系')
      }
      state.tenants = state.tenants.filter((item) => item.id !== id)
      recordAudit(state, {
        method: 'DELETE',
        path: `/admin/tenants/${id}`,
        action: 'delete_tenant',
        resourceType: 'tenant',
        resourceId: id,
        platformLevel: true
      })
    })
    await wait()
  },

  async listUsers() {
    await wait()
    const currentUser = requireCurrentUser()
    const tenantId = currentTenantId()
    const users = getState().users.filter((user) => {
      if (currentUser.globalRole === 'super_admin') {
        return true
      }
      return user.memberships.some((membership) => membership.tenantId === tenantId)
    })
    return clone(users.map((user) => toManagedUser(user, currentUser.globalRole === 'super_admin' ? undefined : tenantId)))
  },

  async createUser(payload: CreateUserPayload) {
    const currentUser = requireCurrentUser()
    const user = mutateState((state) => {
      const username = payload.username.trim()
      const displayName = payload.displayName.trim()
      const password = payload.password
      if (!username || !displayName || !password) {
        throw new Error('账号、显示名称和密码不能为空')
      }
      if (state.users.some((item) => item.username.toLowerCase() === username.toLowerCase())) {
        throw new Error(`账号已存在：${username}`)
      }
      const memberships = sanitizeMemberships(payload.memberships, currentUser)
      const next: MockUser = {
        id: localId('user'),
        username,
        displayName,
        password,
        globalRole: currentUser.globalRole === 'super_admin' ? payload.globalRole : 'user',
        sessionNeverExpires: payload.sessionNeverExpires || false,
        createdAt: isoNow(),
        memberships
      }
      state.users.unshift(next)
      recordAudit(state, {
        method: 'POST',
        path: '/admin/users',
        action: 'create_user',
        resourceType: 'user',
        resourceId: next.id,
        request: payload,
        platformLevel: true
      })
      return toManagedUser(next)
    })
    await wait()
    return clone(user)
  },

  async updateUser(id: string, payload: UpdateUserPayload) {
    const currentUser = requireCurrentUser()
    const user = mutateState((state) => {
      const next = state.users.find((item) => item.id === id)
      if (!next) {
        throw new Error('账号不存在')
      }
      next.displayName = payload.displayName.trim() || next.displayName
      if (payload.password?.trim()) {
        next.password = payload.password
      }
      if (currentUser.globalRole === 'super_admin') {
        next.globalRole = payload.globalRole
      }
      next.sessionNeverExpires = payload.sessionNeverExpires || false
      next.memberships = sanitizeMemberships(payload.memberships, currentUser)
      recordAudit(state, {
        method: 'PUT',
        path: `/admin/users/${id}`,
        action: 'update_user',
        resourceType: 'user',
        resourceId: id,
        request: payload,
        platformLevel: true
      })
      return toManagedUser(next)
    })
    await wait()
    return clone(user)
  },

  async deleteUser(id: string) {
    const currentUser = requireCurrentUser()
    mutateState((state) => {
      if (currentUser.id === id) {
        throw new Error('不能删除当前登录账号')
      }
      const target = state.users.find((item) => item.id === id)
      if (!target) {
        throw new Error('账号不存在')
      }
      if (target.globalRole === 'super_admin' && state.users.filter((item) => item.globalRole === 'super_admin').length <= 1) {
        throw new Error('至少需要保留一个超级管理员')
      }
      state.users = state.users.filter((item) => item.id !== id)
      recordAudit(state, {
        method: 'DELETE',
        path: `/admin/users/${id}`,
        action: 'delete_user',
        resourceType: 'user',
        resourceId: id,
        platformLevel: true
      })
    })
    await wait()
  },

  async listOperationAudits(page = 1, pageSize = 20, query: OperationAuditQuery = {}) {
    await wait()
    const currentUser = requireCurrentUser()
    const tenantId = currentTenantId()
    let items = [...getState().audits]
    if (currentUser.globalRole !== 'super_admin') {
      items = items.filter((item) => item.tenantId === tenantId)
    }
    const keyword = query.q?.trim().toLowerCase()
    if (keyword) {
      items = items.filter((item) =>
        [item.username, item.displayName, item.action, item.path, item.resourceType, item.resourceId]
          .some((value) => value.toLowerCase().includes(keyword))
      )
    }
    if (query.method) {
      items = items.filter((item) => item.method === query.method)
    }
    if (typeof query.success === 'boolean') {
      items = items.filter((item) => item.success === query.success)
    }
    if (query.tenantId?.trim()) {
      items = items.filter((item) => item.tenantId === query.tenantId?.trim())
    }
    if (query.userId?.trim()) {
      items = items.filter((item) => item.userId === query.userId?.trim())
    }
    if (query.resourceType?.trim()) {
      items = items.filter((item) => item.resourceType === query.resourceType?.trim())
    }
    items.sort((left, right) => right.createdAt.localeCompare(left.createdAt))
    const auditPage = pageSlice(items, page, pageSize)
    return clone({
      ...auditPage,
      items: auditPage.items.map((item) => toOperationAuditListSummary(item))
    })
  },

  async getOperationAudit(id: string) {
    await wait()
    const currentUser = requireCurrentUser()
    const tenantId = currentTenantId()
    const audit = getState().audits.find((item) => item.id === id)
    if (!audit || (currentUser.globalRole !== 'super_admin' && audit.tenantId !== tenantId)) {
      throw new Error('审计记录不存在')
    }
    return clone(audit)
  },

  async listSources() {
    await wait()
    return clone(listScopedSources().map((source) => toSourceListSummary(source)))
  },

  async getSource(id: string) {
    await wait()
    const source = listScopedSources().find((item) => item.id === id)
    if (!source) {
      throw new Error('数据源不存在')
    }
    return clone(source)
  },

  async createSource(payload: CreateSourcePayload) {
    const source = mutateState((state) => {
      const now = isoNow()
      const tenantId = currentTenantId()
      const next: MockSource = {
        id: localId('source'),
        tenantId,
        name: payload.name.trim(),
        type: payload.type,
        protocol: normalizeSourceProtocol(payload.type, payload.protocol),
        host: payload.host.trim(),
        port: payload.port,
        databaseName: payload.databaseName.trim(),
        databases: payload.databaseName.trim() ? [payload.databaseName.trim()] : [],
        username: payload.username.trim(),
        password: payload.password,
        connectionUri: payload.connectionUri?.trim(),
        connectionOptions: payload.connectionOptions?.trim(),
        brokers: payload.brokers?.trim(),
        topic: payload.topic?.trim(),
        consumerGroup: payload.consumerGroup?.trim(),
        securityProtocol: payload.securityProtocol,
        status: 'ready',
        lastTestedAt: now,
        createdAt: now
      }
      state.sources.unshift(next)
      seedTablesForNewSource(state, next)
      recordAudit(state, {
        method: 'POST',
        path: '/sources',
        action: 'create_source',
        resourceType: 'source',
        resourceId: next.id,
        request: payload
      })
      return toSourceInstance(next)
    })
    await wait()
    return clone(source)
  },

  async uploadExcelSource(file: File) {
    const result = mutateState((state) => {
      const tenantId = currentTenantId()
      const now = isoNow()
      const fileBase = file.name.replace(/\.[^.]+$/, '').trim() || 'excel_import'
      const sourceId = localId('source')
      const source: MockSource = {
        id: sourceId,
        tenantId,
        name: `${fileBase} Excel`,
        type: 'excel',
        host: 'upload.local',
        port: 0,
        databaseName: slugify(fileBase),
        databases: [slugify(fileBase)],
        username: '',
        password: '',
        status: 'ready',
        lastTestedAt: now,
        createdAt: now
      }
      const tables = createExcelTables(source, fileBase, tenantId)
      state.sources.unshift(source)
      state.tables.unshift(...tables)
      recordAudit(state, {
        method: 'POST',
        path: '/sources/excel',
        action: 'upload_excel_source',
        resourceType: 'source',
        resourceId: source.id,
        request: { fileName: file.name }
      })
      return {
        source: toSourceInstance(source),
        tables: tables.map((table) => toSourceTable(table))
      } satisfies ExcelUploadResult
    })
    await wait()
    return clone(result)
  },

  async updateSource(id: string, payload: UpdateSourcePayload) {
    const source = mutateState((state) => {
      const current = state.sources.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('数据源不存在')
      }
      current.name = payload.name.trim() || current.name
      current.type = payload.type
      current.protocol = normalizeSourceProtocol(payload.type, payload.protocol)
      current.host = payload.host.trim()
      current.port = payload.port
      current.databaseName = payload.databaseName.trim()
      current.databases = payload.databaseName.trim() ? [payload.databaseName.trim()] : current.databases
      current.username = payload.username.trim()
      current.connectionUri = payload.connectionUri?.trim()
      current.connectionOptions = payload.connectionOptions?.trim()
      current.brokers = payload.brokers?.trim()
      current.topic = payload.topic?.trim()
      current.consumerGroup = payload.consumerGroup?.trim()
      current.securityProtocol = payload.securityProtocol
      if (payload.password?.trim()) {
        current.password = payload.password
      }
      current.lastTestedAt = isoNow()
      recordAudit(state, {
        method: 'PUT',
        path: `/sources/${id}`,
        action: 'update_source',
        resourceType: 'source',
        resourceId: id,
        request: payload
      })
      return toSourceInstance(current)
    })
    await wait()
    return clone(source)
  },

  async deleteSource(id: string) {
    mutateState((state) => {
      const current = state.sources.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('数据源不存在')
      }
      if (state.jobs.some((job) => job.tenantId === currentTenantId() && (job.sourceId === id || job.targetSourceId === id))) {
        throw new Error('该数据源仍被同步任务引用，无法删除')
      }
      state.sources = state.sources.filter((item) => item.id !== id)
      state.tables = state.tables.filter((item) => item.sourceId !== id)
      recordAudit(state, {
        method: 'DELETE',
        path: `/sources/${id}`,
        action: 'delete_source',
        resourceType: 'source',
        resourceId: id
      })
    })
    await wait()
  },

  async testSource(id: string) {
    const source = mutateState((state) => {
      const current = state.sources.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('数据源不存在')
      }
      current.lastTestedAt = isoNow()
      current.status = 'ready'
      recordAudit(state, {
        method: 'POST',
        path: `/sources/${id}/test`,
        action: 'test_source',
        resourceType: 'source',
        resourceId: id
      })
      return toSourceInstance(current)
    })
    await wait()
    return clone(source)
  },

  async discoverSource(id: string, databaseNames?: string[]) {
    const discoveredCount = mutateState((state) => {
      const source = state.sources.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!source) {
        throw new Error('数据源不存在')
      }
      if (!state.tables.some((item) => item.sourceId === id)) {
        seedTablesForNewSource(state, source)
      }
      const cleanDatabases = (databaseNames ?? []).map((item) => item.trim()).filter(Boolean)
      const nextTables = state.tables
        .filter((table) => table.sourceId === id)
        .filter((table) => cleanDatabases.length === 0 || cleanDatabases.includes(table.databaseName))
        .map((table) => {
          table.lastDiscoveredAt = isoNow()
          return table
        })
      recordAudit(state, {
        method: 'POST',
        path: `/sources/${id}/discover`,
        action: 'discover_source',
        resourceType: 'source',
        resourceId: id,
        request: { databaseNames: cleanDatabases }
      })
      return nextTables.length
    })
    await wait()
    return { discoveredCount }
  },

  async listSourceTables(
    id: string,
    page = 1,
    pageSize = 20,
    query: SourceTablePageQuery = {}
  ): Promise<SourceTablePage> {
    await wait()
    const normalizedPage = Math.max(1, Math.trunc(page) || 1)
    const normalizedPageSize = Math.min(100, Math.max(1, Math.trunc(pageSize) || 20))
    const allTables = listScopedTables()
      .filter((table) => table.sourceId === id)
      .sort((left, right) => (
        left.databaseName.localeCompare(right.databaseName)
        || left.tableName.localeCompare(right.tableName)
      ))
    const databaseNames = Array.from(new Set(
      allTables.map((table) => table.databaseName).filter(Boolean)
    )).sort((left, right) => left.localeCompare(right))
    const database = query.database?.trim() ?? ''
    const keyword = query.query?.trim().toLocaleLowerCase() ?? ''
    const filtered = allTables.filter((table) => {
      if (database && table.databaseName !== database) {
        return false
      }
      if (!keyword) {
        return true
      }
      return table.tableName.toLocaleLowerCase().includes(keyword)
        || `${table.databaseName}.${table.tableName}`.toLocaleLowerCase().includes(keyword)
    })
    const offset = (normalizedPage - 1) * normalizedPageSize
    return clone({
      items: filtered.slice(offset, offset + normalizedPageSize),
      total: filtered.length,
      page: normalizedPage,
      pageSize: normalizedPageSize,
      databaseNames
    })
  },

  async listJobs() {
    await wait()
    return clone(listScopedJobs().sort((left, right) => right.updatedAt.localeCompare(left.updatedAt)).map(toJobListSummary))
  },

  async listJobsPage(page = 1, pageSize = 20, query: JobPageQuery = {}) {
    await wait()
    let items = listScopedJobs()
    if (!query.includeBackfillClones) {
      items = items.filter((job) => job.cloneKind !== 'manual_backfill')
    }
    const keyword = query.query?.trim().toLowerCase()
    if (keyword) {
      items = items.filter((job) =>
        [job.id, job.name, job.sourceDatabase, job.sourceTable, job.targetDatabase, job.targetTable]
          .some((value) => value.toLowerCase().includes(keyword))
      )
    }
    if (query.syncMode) {
      items = items.filter((job) => job.syncMode === query.syncMode)
    }
    if (query.lastRunStatus) {
      items = items.filter((job) => job.lastRun?.status === query.lastRunStatus)
    }
    items.sort((left, right) => right.updatedAt.localeCompare(left.updatedAt))
    const result = pageSlice(items, page, pageSize)
    return clone({
      ...result,
      items: result.items.map(toJobListSummary)
    })
  },

  async listUsableSources() {
    await wait()
    return clone(
      listScopedSources()
        .map((source) => ({
          id: source.id,
          name: source.name,
          type: source.type,
          databaseName: source.databaseName,
          databases: source.databases,
          scope: 'tenant_private'
        } satisfies UsableSource))
    )
  },

  async listLakehouseCatalogTables() {
    await wait()
    return clone(buildLakehouseCatalogTables())
  },

  async getLakehouseTableStructure(catalog: string, database: string, table: string) {
    await wait()
    return clone(buildMockLakehouseTableStructure(catalog, database, table))
  },

  async listLakehouseAssets(query: LakehouseAssetListQuery = {}) {
    await wait()
    return clone(listMockLakehouseAssetPage(query, buildLakehouseCatalogTables(), listScopedJobs()))
  },

  async getLakehouseAssetOverview() {
    await wait()
    return clone(getMockLakehouseAssetOverview(buildLakehouseCatalogTables(), listScopedJobs()))
  },

  async getLakehouseAsset(id: string) {
    await wait()
    return clone(getMockLakehouseAsset(id, buildLakehouseCatalogTables(), listScopedJobs()))
  },

  async getJobAcceleration(id: string) {
    await wait()
    const job = findScopedJob(id)
    const asset = resolveMockJobAccelerationAsset(job)
    const recommendedConfig = buildMockJobAccelerationRecommendedConfig(asset)
    const config = readMockJobAccelerationConfig(asset.id) ?? buildMockJobAccelerationCurrentConfig(asset)
    return clone(buildMockJobAccelerationDetail(job, asset, config, recommendedConfig))
  },

  async previewJobAcceleration(id: string, payload: JobAccelerationPreviewPayload) {
    await wait()
    const job = findScopedJob(id)
    const asset = resolveMockJobAccelerationAsset(job)
    const config = normalizeMockJobAccelerationConfig(payload, asset)
    return clone(buildMockJobAccelerationPreview(asset, config))
  },

  async updateJobAcceleration(id: string, payload: UpdateJobAccelerationPayload) {
    const job = findScopedJob(id)
    const asset = resolveMockJobAccelerationAsset(job)
    const config = normalizeMockJobAccelerationConfig(payload, asset)
    persistMockJobAccelerationConfig(asset.id, config)
    const recommendedConfig = buildMockJobAccelerationRecommendedConfig(asset)
    await wait()
    return clone(buildMockJobAccelerationDetail(job, asset, config, recommendedConfig))
  },

  async updateJobAccelerationArtifacts(id: string, payload: UpdateArtifactsPayload) {
    await wait()
    const job = findScopedJob(id)
    job.sqlMode = 'custom'
    job.sqlOverride = payload.sql
    job.flinkDeploymentOverride = payload.flinkDeploymentYaml
    job.cronJobOverride = payload.cronJobYaml
    job.componentMetricsEnabled = flinkDeploymentHasComponentMetrics(payload.flinkDeploymentYaml)
    job.updatedAt = isoNow()
    const artifact = buildMockAccelerationArtifactPreview(job)
    getState().artifacts[id] = {
      sql: artifact.sql,
      flinkDeploymentYaml: artifact.flinkDeploymentYaml,
      cronJobYaml: artifact.cronJobYaml,
      resources: artifact.resources,
      updatedAt: job.updatedAt
    }
    return clone(artifact)
  },

  async applyJobAcceleration(id: string) {
    await wait()
    const job = findScopedJob(id)
    job.status = 'published'
    job.updatedAt = isoNow()
    return this.getJobAcceleration(id)
  },

  async updateLakehouseAssetAcceleration(id: string, payload: UpdateJobAccelerationPayload) {
    const asset = getMockLakehouseAsset(id, buildLakehouseCatalogTables(), listScopedJobs())
    const config = normalizeMockJobAccelerationConfig(payload, asset)
    let job = findMockAccelerationJobForAsset(asset)
    if (!job) {
      job = await this.createJob({
        jobType: 'acceleration',
        name: `${asset.path} 加速`,
        sourceId: LAKEHOUSE_SOURCE_ID,
        sourceCatalog: asset.catalog,
        sourceDatabase: asset.database,
        sourceTable: asset.table,
        targetSourceId: config.targetSourceId,
        targetCatalog: '',
        targetDatabase: asset.database,
        targetTable: asset.table,
        syncMode: 'incremental',
        sqlMode: 'custom',
        schedule: { enabled: false, cron: '' }
      })
    }
    const detail = await this.updateJobAcceleration(job.id, config)
    if (config.enabled) {
      await this.releaseJob(job.id)
      return this.getJobAcceleration(job.id)
    }
    return detail
  },

  async listBackfillSensors(page = 1, pageSize = 20, query: BackfillSensorPageQuery = {}) {
    await wait()
    const [safePage, safePageSize] = normalizeMockBackfillSensorPage(page, pageSize)
    let items = backfillSensorsState
    const keyword = query.query?.trim().toLowerCase()
    if (keyword) {
      items = items.filter((sensor) =>
        [
          sensor.name,
          sensor.catalog,
          sensor.database,
          sensor.table,
          sensor.timeField,
          sensor.triggerTargetId,
          sensor.triggerTargetName,
          sensor.lastResult
        ].some((value) => value.toLowerCase().includes(keyword))
      )
    }
    if (query.status) {
      items = items.filter((sensor) => sensor.status === query.status)
    }
    const slice = pageSlice(items, safePage, safePageSize)
    return clone({
      ...slice,
      items: slice.items.map(toMockBackfillSensorSummary)
    } satisfies BackfillSensorPage)
  },

  async getBackfillSensor(id: string) {
    await wait()
    return clone(requireMockBackfillSensor(id))
  },

  async createBackfillSensor(payload: BackfillSensorUpsertPayload) {
    const normalized = normalizeMockBackfillSensorPayload(payload)
    assertMockBackfillSensorRangeInput(normalized)
    const table = requireMockBackfillSensorTableDetail(normalized.tableId)
    const timeField = requireMockBackfillSensorTimeField(table, normalized.timeField, normalized.granularity)
    assertMockBackfillSensorExactGranularity(table, timeField, normalized.granularity)
    const strategy = resolveMockBackfillSensorStrategy(table, timeField, normalized.granularity)
    const triggerTarget = resolveMockBackfillSensorTriggerTarget(normalized.triggerType, normalized.triggerTargetId)
    const now = isoNow()
    const sensor = normalizeMockBackfillSensor({
      id: localId('bfs'),
      ruleVersion: 1,
      name: normalized.name.trim(),
      tableId: table.id,
      catalog: table.catalog,
      database: table.database,
      table: table.table,
      timeField: timeField.name,
      granularity: normalized.granularity,
      strategy,
      isTimePartitionKey: timeField.isPartitionKey,
      partitionTransform: timeField.partitionTransform,
      rangeType: normalized.rangeType,
      recentWindowCount: normalized.recentWindowCount ?? 3,
      specificTimeValues: [...(normalized.specificTimeValues ?? [])],
      timeRangeStart: normalized.timeRangeStart,
      timeRangeEnd: normalized.timeRangeEnd,
      triggerType: normalized.triggerType,
      triggerTargetId: triggerTarget.id,
      triggerTargetName: triggerTarget.name,
      status: 'paused',
      lastScanAt: '无',
      lastEventAt: '无',
      lastResult: '草稿已保存',
      eventCount: 0,
      scanIntervalValue: normalized.scanIntervalValue,
      scanIntervalUnit: normalized.scanIntervalUnit,
      scanIntervalSeconds: normalized.scanIntervalSeconds,
      createdAt: now,
      updatedAt: now
    })
    backfillSensorsState = [sensor, ...backfillSensorsState]
    await wait()
    return clone(sensor)
  },

  async updateBackfillSensor(id: string, payload: BackfillSensorUpsertPayload) {
    const existing = requireMockBackfillSensor(id)
    const normalized = normalizeMockBackfillSensorPayload(payload)
    assertMockBackfillSensorRangeInput(normalized)
    const table = requireMockBackfillSensorTableDetail(normalized.tableId)
    const timeField = requireMockBackfillSensorTimeField(table, normalized.timeField, normalized.granularity)
    assertMockBackfillSensorExactGranularity(table, timeField, normalized.granularity)
    const strategy = resolveMockBackfillSensorStrategy(table, timeField, normalized.granularity)
    const triggerTarget = resolveMockBackfillSensorTriggerTarget(normalized.triggerType, normalized.triggerTargetId)
    const candidate = normalizeMockBackfillSensor({
      ...existing,
      id,
      ruleVersion: existing.ruleVersion,
      name: normalized.name.trim(),
      tableId: table.id,
      catalog: table.catalog,
      database: table.database,
      table: table.table,
      timeField: timeField.name,
      granularity: normalized.granularity,
      strategy,
      isTimePartitionKey: timeField.isPartitionKey,
      partitionTransform: timeField.partitionTransform,
      rangeType: normalized.rangeType,
      recentWindowCount: normalized.recentWindowCount ?? 3,
      specificTimeValues: [...(normalized.specificTimeValues ?? [])],
      timeRangeStart: normalized.timeRangeStart,
      timeRangeEnd: normalized.timeRangeEnd,
      triggerType: normalized.triggerType,
      triggerTargetId: triggerTarget.id,
      triggerTargetName: triggerTarget.name,
      scanIntervalValue: normalized.scanIntervalValue,
      scanIntervalUnit: normalized.scanIntervalUnit,
      scanIntervalSeconds: normalized.scanIntervalSeconds,
      updatedAt: isoNow()
    })
    const updated = mockBackfillSensorSemanticsChanged(existing, candidate)
      ? normalizeMockBackfillSensor({
          ...candidate,
          ruleVersion: existing.ruleVersion + 1,
          lastScanAt: '无',
          lastEventAt: '无',
          lastResult: '规则语义已更新，等待重新扫描',
          eventCount: 0
        })
      : candidate
    backfillSensorsState = backfillSensorsState.map((sensor) => (sensor.id === id ? updated : sensor))
    await wait()
    return clone(updated)
  },

  async setBackfillSensorStatus(id: string, status: BackfillSensorStatus) {
    if (status !== 'active' && status !== 'paused') {
      throw new Error('感知任务状态不合法')
    }
    const updated = normalizeMockBackfillSensor({
      ...requireMockBackfillSensor(id),
      status,
      lastResult: status === 'active' ? '等待下次扫描' : '已暂停',
      updatedAt: isoNow()
    })
    backfillSensorsState = backfillSensorsState.map((sensor) => (sensor.id === id ? updated : sensor))
    await wait()
    return clone(updated)
  },

  async runBackfillSensor(id: string) {
    const current = requireMockBackfillSensor(id)
    const now = new Date()
    const nowIso = now.toISOString()
    const bucketValue = nextMockBackfillSensorBucket(current, now)
    const updated = normalizeMockBackfillSensor({
      ...current,
      lastScanAt: formatMockBackfillSensorDisplayTime(now),
      lastEventAt: formatMockBackfillSensorDisplayTime(now),
      lastResult: `手动感知完成，已检查时间窗口 ${bucketValue}`,
      eventCount: current.eventCount + 1,
      updatedAt: nowIso
    })
    const nextEvent = toStoredMockBackfillSensorEvent({
      id: localId('bsevt'),
      sensorId: current.id,
      ruleVersion: current.ruleVersion,
      snapshotId: '',
      operation: 'manual_run',
      status: 'triggered',
      summary: `手动感知完成，已检查时间窗口 ${bucketValue}`,
      happenedAt: nowIso,
      triggerTarget: {
        type: current.triggerType,
        id: current.triggerTargetId,
        name: current.triggerTargetName
      },
      timeWindow: buildMockBackfillSensorTimeWindow(current, bucketValue)
    })
    backfillSensorsState = backfillSensorsState.map((sensor) => (sensor.id === id ? updated : sensor))
    backfillSensorEventsState = [nextEvent, ...backfillSensorEventsState]
    await wait()
    return clone(updated)
  },

  listBackfillSensorTables: listMockBackfillSensorTables,

  async getBackfillSensorTable(id: string) {
    await wait()
    return clone(normalizeMockBackfillSensorTableDetail(requireMockBackfillSensorTableDetail(id)))
  },

  listBackfillSensorTriggerTargets: listMockBackfillSensorTriggerTargets,

  listBackfillSensorEvents: listMockBackfillSensorEvents,

  async listUsableSourceTables(id: string) {
    await wait()
    return clone(
      listScopedTables()
        .filter((table) => table.sourceId === id)
        .map((table) => ({
          id: table.id,
          databaseName: table.databaseName,
          tableName: table.tableName,
          primaryKey: table.primaryKey,
          updateColumn: table.updateColumn
        } satisfies UsableSourceTable))
    )
  },

  async getUsableSourceTable(id: string, tableId: string) {
    await wait()
    const table = listScopedTables().find((item) => item.sourceId === id && item.id === tableId)
    if (!table) {
      throw new Error('未找到源表')
    }
    return clone({
      id: table.id,
      sourceId: table.sourceId,
      databaseName: table.databaseName,
      tableName: table.tableName,
      primaryKey: table.primaryKey,
      updateColumn: table.updateColumn,
      columns: table.columns,
      scope: 'tenant_private'
    } satisfies UsableSourceTableDetail)
  },

  async createJob(payload: Partial<SyncJob>) {
    const job = mutateState((state) => {
      const now = isoNow()
      const table = payload.sourceTableId ? state.tables.find((item) => item.id === payload.sourceTableId) : undefined
      const source = payload.sourceId ? state.sources.find((item) => item.id === payload.sourceId) : undefined
      const next: MockJob = {
        id: localId('job'),
        tenantId: currentTenantId(),
        jobType: payload.jobType ?? (payload.syncMode === 'cdc' || payload.cdcYaml ? 'cdc_yaml' : 'sql_sync'),
        name: payload.name?.trim() || '未命名任务',
        runtimeName: slugify(payload.name?.trim() || 'job'),
        sourceId: payload.sourceId ?? '',
        sourceTableId: payload.sourceTableId ?? '',
        sourceCatalog: payload.sourceCatalog ?? (payload.sourceId === LAKEHOUSE_SOURCE_ID ? 'lakehouse' : ''),
        sourceDatabase: payload.sourceDatabase ?? table?.databaseName ?? source?.databaseName ?? '',
        sourceTable: payload.sourceTable ?? table?.tableName ?? '',
        targetSourceId: payload.targetSourceId ?? LAKEHOUSE_SOURCE_ID,
        targetCatalog: payload.targetCatalog ?? 'lakehouse',
        targetDatabase: payload.targetDatabase ?? 'default_database',
        targetTable: payload.targetTable ?? slugify(payload.name?.trim() || 'table'),
        syncMode: payload.syncMode ?? 'overwrite',
        sqlMode: payload.sqlMode ?? (payload.cdcYaml ? 'custom' : 'template'),
        status: 'draft',
        schedule: payload.schedule ? clone(payload.schedule) : { enabled: false, cron: '' },
        resources: payload.resources
          ? clone(payload.resources)
          : {
              jobManagerCpu: '500m',
              jobManagerMemory: '1024m',
              taskManagerCpu: '500m',
              taskManagerMemory: '1024m',
              taskManagerReplicas: 1,
              parallelism: 1
            },
        clickHouseSink: payload.clickHouseSink ? clone(payload.clickHouseSink) : { columnsSql: '' },
        incremental: payload.incremental ? clone(payload.incremental) : { enabled: false, conditions: [] },
        cdc: payload.cdc ? clone(payload.cdc) : undefined,
        cdcYaml: payload.cdcYaml ? clone(payload.cdcYaml) : undefined,
        sqlOverride: payload.sqlOverride ?? '',
        flinkDeploymentOverride: payload.flinkDeploymentOverride,
        cronJobOverride: payload.cronJobOverride,
        createdAt: now,
        updatedAt: now
      }
      state.jobs.unshift(next)
      recordAudit(state, {
        method: 'POST',
        path: '/jobs',
        action: 'create_job',
        resourceType: 'job',
        resourceId: next.id,
        request: payload
      })
      return toJob(next)
    })
    await wait()
    return clone(job)
  },

  async cloneJob(id: string, payload: CloneJobPayload) {
    const job = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      const now = isoNow()
      const baseName = payload.name?.trim() || `${current.name}-副本`
      const nextId = localId('job')
      const next: MockJob = {
        ...clone(current),
        id: nextId,
        name: baseName,
        runtimeName: slugify(baseName),
        status: 'draft',
        lastRun: undefined,
        createdAt: now,
        updatedAt: now,
        sqlOverride: payload.copySqlOverride ? current.sqlOverride : '',
        flinkDeploymentOverride: payload.copyFlinkDeploymentOverride ? current.flinkDeploymentOverride : '',
        cronJobOverride: payload.copyCronJobOverride ? current.cronJobOverride : '',
        componentMetricsEnabled: payload.copyFlinkDeploymentOverride
          ? flinkDeploymentHasComponentMetrics(current.flinkDeploymentOverride || '')
          : false,
        cdcYaml: current.cdcYaml ? { ...current.cdcYaml, id: undefined, jobId: undefined } : undefined
      }
      state.jobs.unshift(next)
      if (state.artifacts[current.id]) {
        state.artifacts[nextId] = {
          ...clone(state.artifacts[current.id]),
          updatedAt: now,
          sql: payload.copySqlOverride ? state.artifacts[current.id].sql : buildArtifactPreview(next).sql,
          flinkDeploymentYaml: payload.copyFlinkDeploymentOverride
            ? state.artifacts[current.id].flinkDeploymentYaml
            : buildArtifactPreview(next).flinkDeploymentYaml,
          cronJobYaml: payload.copyCronJobOverride
            ? state.artifacts[current.id].cronJobYaml
            : buildArtifactPreview(next).cronJobYaml
        }
      }
      recordAudit(state, {
        method: 'POST',
        path: `/jobs/${id}/clone`,
        action: 'clone_job',
        resourceType: 'job',
        resourceId: next.id,
        request: payload
      })
      return toJob(next)
    })
    await wait()
    return clone(job)
  },

  async getJob(id: string) {
    await wait()
    return clone(findScopedJob(id))
  },

  async getJobRuns(id: string) {
    await wait()
    const runs = getState().jobRuns
      .filter((run) => run.jobId === id)
      .sort((left, right) => right.triggeredAt.localeCompare(left.triggeredAt))
    return clone({
      recentRuns: runs,
      refreshedAt: isoNow()
    })
  },

  async getJobObservability(id: string) {
    await wait(140)
    return clone(buildMockJobObservability(findScopedJob(id)))
  },

  async jobRuntimeLogs(id: string) {
    await wait(180)
    const job = findScopedJob(id)
    const latestRun = latestJobRun(id)
    return clone({
      podName: `${artifactResources(job).jobManagerPodPrefix}-0`,
      container: 'main',
      content: buildRuntimeLogContent(job, latestRun),
      collectedAt: isoNow()
    } satisfies RuntimeLogSnapshot)
  },

  async analyzeJobRuntimeLogs(id: string, payload: AnalyzeRuntimeLogsPayload) {
    await wait(160)
    return clone(buildRuntimeLogAnalysis(findScopedJob(id), payload))
  },

  async diagnoseJob(id: string, payload: AnalyzeRuntimeLogsPayload) {
    await wait(160)
    return clone(buildDiagnosis(findScopedJob(id), payload))
  },

  async streamDiagnoseJob(id: string, payload: AnalyzeRuntimeLogsPayload, options: StreamOptions = {}) {
    const content = buildDiagnosis(findScopedJob(id), payload).summary
    return streamContent(content, options)
  },

  async streamJobRuntimeLogAnalysis(id: string, payload: AnalyzeRuntimeLogsPayload, options: StreamOptions = {}) {
    const content = buildRuntimeLogAnalysis(findScopedJob(id), payload).summary
    return streamContent(content, options)
  },

  async deleteJob(id: string) {
    mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      state.jobs = state.jobs.filter((item) => item.id !== id)
      state.jobRuns = state.jobRuns.filter((item) => item.jobId !== id)
      state.jobReleases = state.jobReleases.filter((item) => item.jobId !== id)
      delete state.artifacts[id]
      state.dags.forEach((dag) => {
        dag.nodes = (dag.nodes ?? []).filter((node) => node.jobId !== id)
        const validNodeIds = new Set((dag.nodes ?? []).map((node) => node.id))
        dag.edges = (dag.edges ?? []).filter(
          (edge) => validNodeIds.has(edge.upstreamNodeId) && validNodeIds.has(edge.downstreamNodeId)
        )
      })
      recordAudit(state, {
        method: 'DELETE',
        path: `/jobs/${id}`,
        action: 'delete_job',
        resourceType: 'job',
        resourceId: id
      })
    })
    await wait()
  },

  async updateJob(id: string, payload: UpdateJobPayload) {
    const job = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      const table = payload.sourceTableId ? state.tables.find((item) => item.id === payload.sourceTableId) : undefined
      current.name = payload.name.trim() || current.name
      current.runtimeName = slugify(current.name)
      current.sourceId = payload.sourceId ?? current.sourceId
      current.sourceTableId = payload.sourceTableId ?? current.sourceTableId
      current.sourceCatalog = payload.sourceCatalog
      current.sourceDatabase = payload.sourceDatabase || table?.databaseName || current.sourceDatabase
      current.sourceTable = payload.sourceTable || table?.tableName || current.sourceTable
      current.targetSourceId = payload.targetSourceId
      current.targetCatalog = payload.targetCatalog
      current.targetDatabase = payload.targetDatabase
      current.targetTable = payload.targetTable
      current.syncMode = payload.syncMode
      current.schedule = clone(payload.schedule)
      current.resources = clone(payload.resources)
      current.clickHouseSink = payload.clickHouseSink ? clone(payload.clickHouseSink) : current.clickHouseSink
      current.incremental = payload.incremental ? clone(payload.incremental) : current.incremental
      current.cdc = payload.cdc ? clone(payload.cdc) : current.cdc
      current.cdcYaml = payload.cdcYaml ? clone(payload.cdcYaml) : current.cdcYaml
      current.updatedAt = isoNow()
      recordAudit(state, {
        method: 'PUT',
        path: `/jobs/${id}`,
        action: 'update_job',
        resourceType: 'job',
        resourceId: id,
        request: payload
      })
      return toJob(current)
    })
    await wait()
    return clone(job)
  },

  async updateJobArtifacts(id: string, payload: UpdateArtifactsPayload) {
    const artifact = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      current.sqlMode = 'custom'
      current.sqlOverride = payload.sql
      current.flinkDeploymentOverride = payload.flinkDeploymentYaml
      current.cronJobOverride = payload.cronJobYaml
      current.componentMetricsEnabled = flinkDeploymentHasComponentMetrics(payload.flinkDeploymentYaml)
      current.updatedAt = isoNow()
      const resources = artifactResources(current)
      state.artifacts[id] = {
        sql: payload.sql,
        flinkDeploymentYaml: payload.flinkDeploymentYaml,
        cronJobYaml: payload.cronJobYaml,
        resources,
        updatedAt: isoNow()
      }
      recordAudit(state, {
        method: 'PUT',
        path: `/jobs/${id}/artifacts`,
        action: 'update_job_artifacts',
        resourceType: 'job',
        resourceId: id
      })
      return buildArtifactPreview(current)
    })
    await wait()
    return clone(artifact)
  },

  async resetJobArtifacts(id: string) {
    const artifact = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      current.sqlMode = 'template'
      current.sqlOverride = ''
      current.flinkDeploymentOverride = ''
      current.cronJobOverride = ''
      current.componentMetricsEnabled = false
      current.updatedAt = isoNow()
      delete state.artifacts[id]
      recordAudit(state, {
        method: 'DELETE',
        path: `/jobs/${id}/artifacts`,
        action: 'reset_job_artifacts',
        resourceType: 'job',
        resourceId: id
      })
      return buildArtifactPreview(current)
    })
    await wait()
    return clone(artifact)
  },

  async generateJobAISQL(id: string, payload: GenerateAISQLPayload) {
    await wait(180)
    const job = findScopedJob(id)
    const currentSql = payload.currentSql.trim() || buildArtifactPreview(job).sql
    const generatedSql = [
      '-- AI optimized SQL',
      `-- Job: ${job.name}`,
      `-- Prompt: ${payload.userPrompt.trim() || 'optimize default pipeline'}`,
      '',
      currentSql,
      '',
      '-- Suggested improvement:',
      '-- 1. Keep only required columns.',
      '-- 2. Normalize timestamps in one place.',
      '-- 3. Preserve deterministic ordering for downstream sinks.'
    ].join('\n')
    return clone({
      currentSql,
      generatedSql
    } satisfies AISQLSuggestion)
  },

  async applyJobAISQL(id: string, payload: ApplyAISQLPayload) {
    const artifact = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      current.sqlMode = 'custom'
      current.sqlOverride = payload.sql
      current.updatedAt = isoNow()
      const preview = buildArtifactPreview(current)
      state.artifacts[id] = {
        ...preview,
        sql: payload.sql,
        updatedAt: isoNow()
      }
      recordAudit(state, {
        method: 'PUT',
        path: `/jobs/${id}/ai-sql`,
        action: 'apply_ai_sql',
        resourceType: 'job',
        resourceId: id
      })
      return buildArtifactPreview(current)
    })
    await wait()
    return clone(artifact)
  },

  async flinkSQLAgentChat(id: string, payload: FlinkSQLAgentChatPayload): Promise<FlinkSQLAgentChatResult> {
    if (payload.message.includes('逐行确认完成：全部接受')) {
      return {
        conversationId: payload.conversationId || `mock-conv-${id}`,
        message: '已由 DSH 自动发布并完成运行监测，任务运行成功。',
        sql: '',
        warnings: []
      }
    }
    const generated = await this.generateJobAISQL(id, {
      userPrompt: payload.message,
      currentSql: payload.currentSql
    })
    return {
      conversationId: payload.conversationId || `mock-conv-${id}`,
      message: '已根据当前 SQL 生成修改，请逐行确认。',
      sql: generated.generatedSql,
      warnings: []
    }
  },

  async publishFlinkSQL(id: string, sql: string): Promise<JobRelease> {
    const current = findScopedJob(id)
    const artifact = buildArtifactPreview(current)
    await this.updateJobArtifacts(id, {
      sql,
      flinkDeploymentYaml: artifact.flinkDeploymentYaml,
      cronJobYaml: artifact.cronJobYaml
    })
    return this.releaseJob(id)
  },

  async previewJob(id: string) {
    await wait()
    return clone(buildArtifactPreview(findScopedJob(id)))
  },

  async releaseJob(id: string) {
    const release = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      current.status = 'published'
      current.updatedAt = isoNow()
      const artifact = buildArtifactPreview(current)
      const version = nextReleaseVersion(state, id)
      const nextRelease: JobRelease = {
        id: localId('release'),
        jobId: id,
        version,
        sql: artifact.sql,
        flinkDeploymentYaml: artifact.flinkDeploymentYaml,
        cronJobYaml: artifact.cronJobYaml,
        createdAt: isoNow()
      }
      state.jobReleases.unshift(nextRelease)
      const releasedRunStatus: JobRunStatus =
        current.jobType === 'cdc_yaml' || current.syncMode === 'cdc' ? 'running' : 'success'
      upsertLatestRun(state, current, releasedRunStatus, {
        message: 'Mock 发布完成，运行实例已就绪'
      })
      recordAudit(state, {
        method: 'POST',
        path: `/jobs/${id}/release`,
        action: 'release_job',
        resourceType: 'job',
        resourceId: id
      })
      return nextRelease
    })
    await wait(220)
    return clone(release)
  },

  async syncJobSchedule(id: string) {
    const artifact = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      current.updatedAt = isoNow()
      recordAudit(state, {
        method: 'POST',
        path: `/jobs/${id}/schedule/sync`,
        action: 'sync_job_schedule',
        resourceType: 'job',
        resourceId: id
      })
      return buildArtifactPreview(current)
    })
    await wait()
    return clone(artifact)
  },

  async deleteJobRuntime(id: string) {
    mutateState((state) => {
      const current = state.jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      upsertLatestRun(state, current, 'offline', {
        message: 'Mock 运行资源已清理'
      })
      // The real backend also fails a running DAG run when one of its job
      // runtimes is deleted. Keep the local mock on the same contract so the
      // DAG cancel action survives the next runtime poll instead of being
      // immediately rendered as running again.
      const now = isoNow()
      state.dags.forEach((dag) => {
        if (dag.tenantId !== currentTenantId() || !dag.lastRun || !['pending', 'running'].includes(dag.lastRun.status)) {
          return
        }
        const participates = (dag.lastNodeRuns ?? []).some(
          (nodeRun) => nodeRun.jobId === id && ['pending', 'running', 'deploying'].includes(nodeRun.status),
        )
        if (!participates) return
        dag.lastRun = {
          ...dag.lastRun,
          status: 'canceled',
          finishedAt: now,
          updatedAt: now,
          errorSummary: 'Mock DAG 运行已取消',
        }
        dag.lastNodeRuns = (dag.lastNodeRuns ?? []).map((nodeRun) => ({
          ...nodeRun,
          status: ['pending', 'running', 'deploying'].includes(nodeRun.status) ? 'canceled' : nodeRun.status,
          finishedAt: ['pending', 'running', 'deploying'].includes(nodeRun.status) ? now : nodeRun.finishedAt,
          updatedAt: now,
        }))
        dag.updatedAt = now
      })
      current.updatedAt = isoNow()
      recordAudit(state, {
        method: 'DELETE',
        path: `/jobs/${id}/runtime`,
        action: 'delete_job_runtime',
        resourceType: 'job',
        resourceId: id
      })
    })
    await wait()
  },

  async listJobReleases(jobId: string) {
    await wait()
    const state = getState()
    return clone(releasesForJob(state, jobId).map((release) => toJobReleaseListSummary(release)))
  },

  async rollbackJobRelease(jobId: string, releaseId: string) {
    const nextRelease = mutateState((state) => {
      const current = state.jobs.find((item) => item.id === jobId && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('任务不存在')
      }
      const release = state.jobReleases.find((item) => item.id === releaseId && item.jobId === jobId)
      if (!release) {
        throw new Error('历史版本不存在')
      }
      const releaseSQL = release.sql ?? ''
      const releaseFlinkDeploymentYaml = release.flinkDeploymentYaml ?? ''
      const releaseCronJobYaml = release.cronJobYaml ?? ''
      current.status = 'published'
      current.sqlMode = 'custom'
      current.sqlOverride = releaseSQL
      current.flinkDeploymentOverride = releaseFlinkDeploymentYaml
      current.cronJobOverride = releaseCronJobYaml
      current.updatedAt = isoNow()
      state.artifacts[jobId] = {
        sql: releaseSQL,
        flinkDeploymentYaml: releaseFlinkDeploymentYaml,
        cronJobYaml: releaseCronJobYaml,
        resources: artifactResources(current),
        updatedAt: isoNow()
      }
      const publishedRelease: JobRelease = {
        id: localId('release'),
        jobId,
        version: nextReleaseVersion(state, jobId),
        sql: releaseSQL,
        flinkDeploymentYaml: releaseFlinkDeploymentYaml,
        cronJobYaml: releaseCronJobYaml,
        createdAt: isoNow()
      }
      state.jobReleases.unshift(publishedRelease)
      upsertLatestRun(state, current, 'success', {
        message: `已回滚到版本 v${release.version}`
      })
      recordAudit(state, {
        method: 'POST',
        path: `/jobs/${jobId}/releases/${releaseId}/rollback`,
        action: 'rollback_job_release',
        resourceType: 'job_release',
        resourceId: releaseId
      })
      return publishedRelease
    })
    await wait(220)
    return clone(nextRelease)
  },

  async deleteJobRelease(jobId: string, releaseId: string) {
    mutateState((state) => {
      const exists = state.jobReleases.some((item) => item.id === releaseId && item.jobId === jobId)
      if (!exists) {
        throw new Error('历史版本不存在')
      }
      state.jobReleases = state.jobReleases.filter((item) => item.id !== releaseId)
      recordAudit(state, {
        method: 'DELETE',
        path: `/jobs/${jobId}/releases/${releaseId}`,
        action: 'delete_job_release',
        resourceType: 'job_release',
        resourceId: releaseId
      })
    })
    await wait()
  },

  async listDAGs() {
    await wait()
    return clone(listScopedDags().sort((left, right) => right.updatedAt.localeCompare(left.updatedAt)).map(toDagListSummary))
  },

  async listDAGsPage(page = 1, pageSize = 20, query = '') {
    await wait()
    const keyword = query.trim().toLowerCase()
    let items = listScopedDags()
    if (keyword) {
      items = items.filter((dag) =>
        [dag.id, dag.name, dag.description, dag.status, dag.schedule.cron]
          .some((value) => value?.toLowerCase().includes(keyword)) ||
        (dag.nodes ?? []).some((node) => node.jobId.toLowerCase().includes(keyword))
      )
    }
    items.sort((left, right) => right.updatedAt.localeCompare(left.updatedAt))
    const result = pageSlice(items, page, pageSize)
    return clone({
      ...result,
      items: result.items.map(toDagListSummary)
    })
  },

  async createDAG(payload: CreateDAGPayload) {
    const dag = mutateState((state) => {
      const now = isoNow()
      const next: MockDAG = {
        id: localId('dag'),
        tenantId: currentTenantId(),
        name: payload.name.trim(),
        description: payload.description.trim(),
        status: 'draft',
        schedule: clone(payload.schedule),
        nodes: [],
        edges: [],
        createdAt: now,
        updatedAt: now
      }
      state.dags.unshift(next)
      recordAudit(state, {
        method: 'POST',
        path: '/dags',
        action: 'create_dag',
        resourceType: 'dag',
        resourceId: next.id,
        request: payload
      })
      return toDag(next)
    })
    await wait()
    return clone(dag)
  },

  async getDAG(id: string) {
    await wait()
    return clone(findScopedDag(id))
  },

  async getDAGRuntime(id: string) {
    await wait()
    return clone(toDAGRuntimeSnapshot(findScopedDag(id)))
  },

  async updateDAG(id: string, payload: UpdateDAGPayload) {
    const dag = mutateState((state) => {
      const current = state.dags.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('DAG 不存在')
      }
      current.name = payload.name.trim() || current.name
      current.description = payload.description.trim()
      current.status = payload.status
      current.schedule = clone(payload.schedule)
      current.updatedAt = isoNow()
      recordAudit(state, {
        method: 'PUT',
        path: `/dags/${id}`,
        action: 'update_dag',
        resourceType: 'dag',
        resourceId: id,
        request: payload
      })
      return toDag(current)
    })
    await wait()
    return clone(dag)
  },

  async deleteDAG(id: string) {
    mutateState((state) => {
      const exists = state.dags.some((item) => item.id === id && item.tenantId === currentTenantId())
      if (!exists) {
        throw new Error('DAG 不存在')
      }
      state.dags = state.dags.filter((item) => item.id !== id)
      recordAudit(state, {
        method: 'DELETE',
        path: `/dags/${id}`,
        action: 'delete_dag',
        resourceType: 'dag',
        resourceId: id
      })
    })
    await wait()
  },

  async saveDAGGraph(id: string, payload: SaveDAGGraphPayload) {
    const dag = mutateState((state) => {
      const current = state.dags.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!current) {
        throw new Error('DAG 不存在')
      }
      current.nodes = payload.nodes.map((node) => {
        const existing = (current.nodes ?? []).find((item) => item.id === node.id)
        const job = state.jobs.find((item) => item.id === node.jobId && item.tenantId === currentTenantId())
        return {
          id: existing?.id ?? node.id,
          dagId: id,
          jobId: node.jobId,
          x: node.x,
          y: node.y,
          job: job ? toJob(job) : undefined,
          createdAt: existing?.createdAt ?? isoNow(),
          updatedAt: isoNow()
        } satisfies DAGNode
      })
      current.edges = payload.edges.map((edge) => {
        const existing = (current.edges ?? []).find((item) => item.id === edge.id)
        return {
          id: existing?.id ?? edge.id,
          dagId: id,
          upstreamNodeId: edge.upstreamNodeId,
          downstreamNodeId: edge.downstreamNodeId,
          createdAt: existing?.createdAt ?? isoNow(),
          updatedAt: isoNow()
        }
      })
      current.updatedAt = isoNow()
      recordAudit(state, {
        method: 'PUT',
        path: `/dags/${id}/graph`,
        action: 'save_dag_graph',
        resourceType: 'dag',
        resourceId: id,
        request: payload
      })
      return toDag(current)
    })
    await wait()
    return clone(dag)
  },

  async listManualBackfillTargets(
    type: ManualBackfillTargetType,
    page = 1,
    pageSize = 20,
    query: ManualBackfillTargetQuery = {}
  ) {
    await wait()
    return clone(listMockManualBackfillTargets(type, page, pageSize, query))
  },

  async getManualBackfillTarget(type: ManualBackfillTargetType, id: string) {
    await wait()
    return clone(getMockManualBackfillTarget(type, id))
  },

  async createManualBackfillBatch(payload: CreateManualBackfillBatchPayload) {
    await wait()
    return clone(createMockManualBackfillBatch(payload))
  },

  async listManualBackfillBatches(page = 1, pageSize = 20, query: ManualBackfillBatchQuery = {}) {
    await wait()
    return clone(listMockManualBackfillBatches(page, pageSize, query))
  },

  async getManualBackfillBatch(id: string) {
    await wait()
    return clone(getMockManualBackfillBatch(id))
  },

  async cancelManualBackfillBatch(id: string) {
    const detail = getMockManualBackfillBatch(id)
    const cloneJobIds = new Set(
      detail.instances
        .filter((instance) => instance.relatedTask?.type === 'job')
        .map((instance) => instance.relatedTask?.id ?? '')
        .filter(Boolean)
    )
    const cloneDAGIds = new Set(
      detail.instances
        .filter((instance) => instance.relatedTask?.type === 'dag')
        .map((instance) => instance.relatedTask?.id ?? '')
        .filter(Boolean)
    )
    const batch = cancelMockManualBackfillBatch(id)
    mutateState((state) => {
      state.jobs = state.jobs.filter((job) => !cloneJobIds.has(job.id))
      state.jobRuns = state.jobRuns.filter((run) => !cloneJobIds.has(run.jobId))
      state.jobReleases = state.jobReleases.filter((release) => !cloneJobIds.has(release.jobId))
      cloneJobIds.forEach((jobId) => delete state.artifacts[jobId])
      state.dags = state.dags.filter((dag) => !cloneDAGIds.has(dag.id))
      recordAudit(state, {
        method: 'POST',
        path: `/manual-backfills/${id}/cancel`,
        action: 'cancel_manual_backfill',
        resourceType: 'manual_backfill',
        resourceId: id
      })
    })
    await wait()
    return clone(batch)
  },

  async deleteManualBackfillBatch(id: string) {
    const detail = getMockManualBackfillBatch(id)
    const cloneJobIds = new Set(
      detail.instances
        .filter((instance) => instance.relatedTask?.type === 'job')
        .map((instance) => instance.relatedTask?.id ?? '')
        .filter(Boolean)
    )
    const cloneDAGIds = new Set(
      detail.instances
        .filter((instance) => instance.relatedTask?.type === 'dag')
        .map((instance) => instance.relatedTask?.id ?? '')
        .filter(Boolean)
    )
    deleteMockManualBackfillBatch(id)
    mutateState((state) => {
      state.jobs = state.jobs.filter((job) => !cloneJobIds.has(job.id))
      state.jobRuns = state.jobRuns.filter((run) => !cloneJobIds.has(run.jobId))
      state.jobReleases = state.jobReleases.filter((release) => !cloneJobIds.has(release.jobId))
      cloneJobIds.forEach((jobId) => delete state.artifacts[jobId])
      state.dags = state.dags.filter((dag) => !cloneDAGIds.has(dag.id))
      recordAudit(state, {
        method: 'DELETE',
        path: `/manual-backfills/${id}`,
        action: 'delete_manual_backfill',
        resourceType: 'manual_backfill',
        resourceId: id
      })
    })
    await wait()
  },

  async runDAGOnce(id: string, payload?: RunDAGPayload) {
    const run = mutateState((state) => {
      const dag = state.dags.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!dag) {
        throw new Error('DAG 不存在')
      }
      if (dag.status !== 'active') {
        throw new Error('只有启用状态的 DAG 才能运行')
      }
      if (dag.lastRun?.status === 'running') {
        const selectedNodeIds = new Set(resolveDagRunNodeIds(dag, payload?.startNodeId))
        const existingNodeRuns = new Map((dag.lastNodeRuns ?? []).map((item) => [item.dagNodeId, item]))
        const now = isoNow()
        dag.lastNodeRuns = (dag.nodes ?? []).map((node) => {
          const existing = existingNodeRuns.get(node.id)
          if (!selectedNodeIds.has(node.id)) {
            return existing ?? {
              id: localId('dag-node-run'),
              dagRunId: dag.lastRun?.id ?? 'pending',
              resourceScope: currentTenantId(),
              dagNodeId: node.id,
              jobId: node.jobId,
              status: 'bypassed',
              finishedAt: now,
              createdAt: now,
              updatedAt: now
            } satisfies DAGNodeRun
          }
          return {
            id: existing?.id ?? localId('dag-node-run'),
            dagRunId: dag.lastRun?.id ?? 'pending',
            resourceScope: currentTenantId(),
            dagNodeId: node.id,
            jobId: node.jobId,
            jobRunId: undefined,
            status: 'pending',
            startedAt: undefined,
            finishedAt: undefined,
            errorSummary: '',
            createdAt: existing?.createdAt ?? now,
            updatedAt: now
          } satisfies DAGNodeRun
        })
        dag.lastRun.updatedAt = now
        dag.updatedAt = now
        recordAudit(state, {
          method: 'POST',
          path: `/dags/${id}/run`,
          action: 'restart_running_dag',
          resourceType: 'dag',
          resourceId: id,
          request: payload
        })
        return dag.lastRun
      }
      const selectedNodeIds = resolveDagRunNodeIds(dag, payload?.startNodeId)
      const nodeRuns = selectedNodeIds.map((nodeId, index) => {
        const node = (dag.nodes ?? []).find((item) => item.id === nodeId)
        const job = node ? state.jobs.find((item) => item.id === node.jobId) : undefined
        return {
          id: localId('dag-node-run'),
          dagRunId: 'pending',
          resourceScope: currentTenantId(),
          dagNodeId: nodeId,
          jobId: node?.jobId ?? '',
          jobRunId: job?.lastRun?.id,
          status: index === selectedNodeIds.length - 1 && job?.lastRun?.status === 'failed' ? 'failed' : 'success',
          startedAt: isoNow(),
          finishedAt: isoNow(),
          errorSummary: index === selectedNodeIds.length - 1 && job?.lastRun?.status === 'failed' ? job.lastRun.errorSummary : '',
          createdAt: isoNow(),
          updatedAt: isoNow()
        } satisfies DAGNodeRun
      })
      const status = nodeRuns.some((item) => item.status === 'failed') ? 'failed' : 'success'
      const nextRun: DAGRun = {
        id: localId('dag-run'),
        dagId: id,
        resourceScope: currentTenantId(),
        runKey: `dag-${Date.now()}`,
        status,
        triggeredAt: isoNow(),
        startedAt: isoNow(),
        finishedAt: isoNow(),
        errorSummary: nodeRuns.find((item) => item.status === 'failed')?.errorSummary,
        createdAt: isoNow(),
        updatedAt: isoNow()
      }
      nodeRuns.forEach((item) => {
        item.dagRunId = nextRun.id
      })
      dag.lastRun = nextRun
      dag.lastNodeRuns = nodeRuns
      dag.updatedAt = isoNow()
      recordAudit(state, {
        method: 'POST',
        path: `/dags/${id}/run`,
        action: 'run_dag_once',
        resourceType: 'dag',
        resourceId: id,
        request: payload
      })
      return nextRun
    })
    await wait(200)
    return clone(run)
  }
}

function toCanonicalMockBackfillSensorRangeType(rangeType: BackfillSensorIncomingRangeType = 'recent_windows'): BackfillSensorCanonicalRangeType {
  switch (rangeType) {
    case 'recent_partitions':
      return 'recent_windows'
    case 'partition_values':
      return 'specific_times'
    case 'partition_range':
      return 'time_range'
    default:
      return rangeType
  }
}

function normalizeMockBackfillSpecificTimes(values?: string[], legacyValue?: string) {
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

function normalizeMockBackfillSensor(sensor: RawMockBackfillSensor): MockStoredBackfillSensor {
  const canonicalRangeType = toCanonicalMockBackfillSensorRangeType(sensor.rangeType)
  const specificTimeValues = normalizeMockBackfillSpecificTimes(sensor.specificTimeValues, sensor.partitionValues)
  const timeField = sensor.timeField?.trim() || sensor.partitionField?.trim() || ''
  const recentWindowCount = Number(sensor.recentWindowCount ?? sensor.recentPartitionCount ?? 3) || 3
  const timeRangeStart = sensor.timeRangeStart ?? sensor.partitionStart ?? ''
  const timeRangeEnd = sensor.timeRangeEnd ?? sensor.partitionEnd ?? ''
  const granularity = sensor.granularity ?? ('day' as BackfillSensorGranularity)
  const derivedInterval = deriveBackfillSensorInterval(sensor.scanIntervalSeconds || 3600)
  const scanIntervalValue = Number(sensor.scanIntervalValue ?? derivedInterval.value) || derivedInterval.value
  const scanIntervalUnit = sensor.scanIntervalUnit ?? derivedInterval.unit
  const scanIntervalSeconds = sensor.scanIntervalSeconds || backfillSensorIntervalSeconds(scanIntervalValue, scanIntervalUnit)

  return {
    ...sensor,
    ruleVersion: Number(sensor.ruleVersion ?? 1) || 1,
    id: String(sensor.id ?? '').trim(),
    name: String(sensor.name ?? '').trim(),
    cronJobName: String(sensor.cronJobName ?? '').trim() || buildMockBackfillSensorCronJobName(String(sensor.id ?? '').trim()),
    tableId: String(sensor.tableId ?? '').trim(),
    catalog: String(sensor.catalog ?? '').trim(),
    database: String(sensor.database ?? '').trim(),
    table: String(sensor.table ?? '').trim(),
    timeField,
    granularity,
    strategy: sensor.strategy ?? (sensor.isTimePartitionKey ? 'partition' : 'data_files'),
    isTimePartitionKey: Boolean(sensor.isTimePartitionKey),
    partitionTransform: sensor.partitionTransform?.trim() || undefined,
    rangeType: canonicalRangeType,
    rangeSummary: buildBackfillSensorRangeSummary({
      rangeType: canonicalRangeType,
      granularity,
      recentWindowCount,
      specificTimeValues,
      timeRangeStart,
      timeRangeEnd
    }),
    recentWindowCount,
    specificTimeValues,
    timeRangeStart,
    timeRangeEnd,
    triggerType: sensor.triggerType ?? ('job' as BackfillSensorTriggerType),
    triggerTargetId: String(sensor.triggerTargetId ?? '').trim(),
    triggerTargetName: String(sensor.triggerTargetName ?? '').trim(),
    status: sensor.status ?? 'paused',
    lastScanAt: sensor.lastScanAt || '无',
    lastEventAt: sensor.lastEventAt || '无',
    lastResult: sensor.lastResult || '尚未扫描',
    eventCount: sensor.eventCount ?? 0,
    scanIntervalValue,
    scanIntervalUnit,
    scanIntervalSeconds,
    scanIntervalLabel: sensor.scanIntervalLabel || backfillSensorIntervalLabel(scanIntervalValue, scanIntervalUnit),
    createdAt: sensor.createdAt ?? '',
    updatedAt: sensor.updatedAt ?? ''
  }
}

function buildMockBackfillSensorCronJobName(sensorId: string) {
  return trimMockBackfillK8sToken(normalizeMockBackfillK8sName(`backfill-sensor-${shortMockBackfillK8sSuffix(sensorId)}`), 52)
}

function normalizeMockBackfillK8sName(value: string) {
  const normalized = value
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
  if (!normalized) {
    return 'lakehouse-job'
  }
  if (normalized.length > 53) {
    return normalized.slice(0, 53)
  }
  return normalized
}

function shortMockBackfillK8sSuffix(value: string) {
  const cleaned = value.toLowerCase().replace(/[^a-z0-9]+/g, '')
  if (!cleaned) {
    return 'runtime'
  }
  if (cleaned.length > 8) {
    return cleaned.slice(-8)
  }
  return cleaned
}

function trimMockBackfillK8sToken(value: string, maxLen: number) {
  const trimmed = value.replace(/^-+|-+$/g, '')
  if (maxLen <= 0 || trimmed.length <= maxLen) {
    return trimmed
  }
  return trimmed.slice(0, maxLen).replace(/-+$/g, '')
}

function toMockBackfillSensorSummary(sensor: MockStoredBackfillSensor): BackfillSensorSummary {
  return {
    id: sensor.id,
    name: sensor.name,
    cronJobName: sensor.cronJobName,
    tableId: sensor.tableId,
    catalog: sensor.catalog,
    database: sensor.database,
    table: sensor.table,
    timeField: sensor.timeField,
    granularity: sensor.granularity,
    rangeSummary: sensor.rangeSummary,
    triggerType: sensor.triggerType,
    triggerTargetId: sensor.triggerTargetId,
    triggerTargetName: sensor.triggerTargetName,
    status: sensor.status,
    lastScanAt: sensor.lastScanAt,
    lastEventAt: sensor.lastEventAt,
    lastResult: sensor.lastResult,
    eventCount: sensor.eventCount,
    scanIntervalValue: sensor.scanIntervalValue,
    scanIntervalUnit: sensor.scanIntervalUnit,
    scanIntervalSeconds: sensor.scanIntervalSeconds,
    scanIntervalLabel: sensor.scanIntervalLabel
  }
}

function mockBackfillSensorSemanticsChanged(existing: MockStoredBackfillSensor, next: MockStoredBackfillSensor) {
	return existing.tableId !== next.tableId
		|| existing.timeField !== next.timeField
		|| existing.granularity !== next.granularity
    || existing.strategy !== next.strategy
    || existing.isTimePartitionKey !== next.isTimePartitionKey
    || existing.partitionTransform !== next.partitionTransform
    || existing.rangeType !== next.rangeType
    || existing.recentWindowCount !== next.recentWindowCount
    || JSON.stringify(existing.specificTimeValues) !== JSON.stringify(next.specificTimeValues)
		|| (existing.timeRangeStart ?? '') !== (next.timeRangeStart ?? '')
		|| (existing.timeRangeEnd ?? '') !== (next.timeRangeEnd ?? '')
		|| existing.triggerType !== next.triggerType
		|| existing.triggerTargetId !== next.triggerTargetId
		|| existing.scanIntervalValue !== next.scanIntervalValue
		|| existing.scanIntervalUnit !== next.scanIntervalUnit
		|| existing.scanIntervalSeconds !== next.scanIntervalSeconds
}

function normalizeMockBackfillSensorEvent(event: RawMockBackfillSensorEvent): BackfillSensorEvent {
  const timeField = event.timeField?.trim() || event.partitionField?.trim() || ''
  const timeBucketValue = event.timeBucketValue?.trim() || event.partitionValue?.trim() || ''
  const rawWindow = event.timeWindow ?? event.window ?? event.businessTimeWindow
  const normalizedWindow = normalizeMockBackfillSensorTimeWindow(rawWindow)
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
    }
  }
}

function toStoredMockBackfillSensorEvent(event: RawMockBackfillSensorEvent): MockStoredBackfillSensorEvent {
  return {
    sensorId: String(event.sensorId ?? '').trim(),
    ruleVersion: Number(event.ruleVersion ?? 1) || 1,
    ...normalizeMockBackfillSensorEvent(event)
  }
}

function stripStoredMockBackfillSensorEvent(event: MockStoredBackfillSensorEvent): BackfillSensorEvent {
  const { sensorId: _sensorId, ruleVersion: _ruleVersion, ...rest } = event
  return rest
}

function normalizeMockBackfillSensorTimeWindow(window?: RawMockBackfillSensorEventTimeWindow) {
  if (!window) {
    return undefined
  }
  return {
    field: window.field?.trim() || '',
    granularity: window.granularity,
    value: window.value?.trim() || window.bucketValue?.trim() || '',
    start: typeof window.start === 'string' ? window.start.trim() : '',
    end: typeof window.end === 'string' ? window.end.trim() : ''
  }
}

function normalizeMockBackfillSensorTableFieldOption(option: BackfillSensorTableFieldOption): BackfillSensorTableFieldOption {
  return {
    ...option,
    partitionTransform: option.partitionTransform?.trim() || undefined,
    supportedGranularities: [...(option.supportedGranularities ?? [])],
    partitionStrategyGranularities: [...(option.partitionStrategyGranularities ?? [])],
    dataFileStrategyGranularities: [...(option.dataFileStrategyGranularities ?? [])]
  }
}

function normalizeMockBackfillSensorTableSummary(table: BackfillSensorTableSummary): BackfillSensorTableSummary {
  return {
    ...table
  }
}

function normalizeMockBackfillSensorPage(page: number, pageSize: number) {
  if (page < 1) {
    page = 1
  }
  if (pageSize < 1) {
    pageSize = BACKFILL_SENSOR_PAGE_SIZE_DEFAULT
  }
  if (pageSize > BACKFILL_SENSOR_PAGE_SIZE_MAX) {
    pageSize = BACKFILL_SENSOR_PAGE_SIZE_MAX
  }
  return [page, pageSize] as const
}

function normalizeMockBackfillSensorOptionPage(page: number, pageSize: number) {
  if (page < 1) {
    page = 1
  }
  if (pageSize < 1) {
    pageSize = BACKFILL_SENSOR_OPTION_PAGE_SIZE_DEFAULT
  }
  if (pageSize > BACKFILL_SENSOR_OPTION_PAGE_SIZE_MAX) {
    pageSize = BACKFILL_SENSOR_OPTION_PAGE_SIZE_MAX
  }
  return [page, pageSize] as const
}

function normalizeMockBackfillSensorEventPage(page: number, pageSize: number) {
  if (page < 1) {
    page = 1
  }
  if (pageSize < 1) {
    pageSize = BACKFILL_SENSOR_EVENT_PAGE_SIZE_DEFAULT
  }
  if (pageSize > BACKFILL_SENSOR_EVENT_PAGE_SIZE_MAX) {
    pageSize = BACKFILL_SENSOR_EVENT_PAGE_SIZE_MAX
  }
  return [page, pageSize] as const
}

function buildMockBackfillSensorTablePage(
  page: number,
  pageSize: number,
  query: BackfillSensorOptionPageQuery = {}
): BackfillSensorTablePage {
  const [safePage, safePageSize] = normalizeMockBackfillSensorOptionPage(page, pageSize)
  const filtered = filterMockBackfillSensorTables(query)
  const slice = pageSlice(filtered, safePage, safePageSize)
  return {
    ...slice,
    page: safePage,
    pageSize: safePageSize,
    items: slice.items.map(normalizeMockBackfillSensorTableSummary)
  }
}

function filterMockBackfillSensorTables(query: BackfillSensorOptionPageQuery) {
  const keyword = query.query?.trim().toLowerCase()
  if (!keyword) {
    return mockBackfillSensorTables
  }
  return mockBackfillSensorTables.filter((table) =>
    [table.catalog, table.database, table.table].some((value) => value.toLowerCase().includes(keyword))
  )
}

function buildMockBackfillSensorTriggerTargetPage(
  type: BackfillSensorTriggerType,
  page: number,
  pageSize: number,
  query: BackfillSensorOptionPageQuery = {}
): BackfillSensorTriggerTargetPage {
  const [safePage, safePageSize] = normalizeMockBackfillSensorOptionPage(page, pageSize)
  const filtered = filterMockBackfillSensorTriggerTargets(type, query)
  const slice = pageSlice(filtered, safePage, safePageSize)
  return {
    ...slice,
    page: safePage,
    pageSize: safePageSize,
    items: slice.items.map((target) => ({ ...target }))
  }
}

function filterMockBackfillSensorTriggerTargets(type: BackfillSensorTriggerType, query: BackfillSensorOptionPageQuery) {
  const items = listLiveMockBackfillSensorTriggerTargets(type)
  const keyword = query.query?.trim().toLowerCase()
  if (!keyword) {
    return items
  }
  return items.filter((target) => [target.id, target.name].some((value) => value.toLowerCase().includes(keyword)))
}

function buildMockBackfillSensorEventPage(id: string, page: number, pageSize: number): BackfillSensorEventPage {
  const [safePage, safePageSize] = normalizeMockBackfillSensorEventPage(page, pageSize)
  const sensor = requireMockBackfillSensor(id)
  const items = backfillSensorEventsState
    .filter((event) => event.sensorId === id && event.ruleVersion === sensor.ruleVersion)
    .sort((left, right) => {
      const happenedAtOrder = right.happenedAt.localeCompare(left.happenedAt)
      if (happenedAtOrder !== 0) {
        return happenedAtOrder
      }
      return right.id.localeCompare(left.id)
    })
  const slice = pageSlice(items, safePage, safePageSize)
  return {
    ...slice,
    page: safePage,
    pageSize: safePageSize,
    items: slice.items.map(stripStoredMockBackfillSensorEvent)
  }
}

function collectAllMockBackfillItems<T>(
  buildPage: (page: number, pageSize: number) => { items: T[]; total: number }
): T[] {
  const items: T[] = []
  let page = 1
  while (true) {
    const result = buildPage(page, BACKFILL_SENSOR_OPTION_PAGE_SIZE_MAX)
    items.push(...result.items)
    if (result.items.length === 0 || items.length >= result.total) {
      return items
    }
    page += 1
  }
}

function nextMockBackfillSensorBucket(sensor: BackfillSensor, now: Date) {
  if (sensor.rangeType === 'specific_times' && sensor.specificTimeValues.length) {
    return sensor.specificTimeValues[sensor.specificTimeValues.length - 1]
  }
  if (sensor.rangeType === 'time_range') {
    return sensor.timeRangeEnd?.trim() || sensor.timeRangeStart?.trim() || formatMockBackfillBucket(sensor.granularity, now)
  }
  return formatMockBackfillBucket(sensor.granularity, now)
}

function buildMockBackfillSensorTimeWindow(sensor: BackfillSensor, value: string) {
  return buildMockBackfillSensorTimeWindowFromParts(sensor.timeField, sensor.granularity, value)
}

function buildMockBackfillSensorTimeWindowFromParts(
  field: string,
  granularity: BackfillSensorGranularity,
  value: string
) {
  const trimmed = value.trim()
  if (!trimmed) {
    return undefined
  }
  const range = deriveMockBackfillWindowRange(trimmed, granularity)
  return {
    field,
    granularity,
    value: trimmed,
    start: range?.start ?? '',
    end: range?.end ?? ''
  }
}

function deriveMockBackfillWindowRange(value: string, granularity: BackfillSensorGranularity) {
  const trimmed = value.trim()
  if (!trimmed) return null

  if (granularity === 'month') {
    const match = /^(\d{4})-(\d{2})$/.exec(trimmed)
    if (!match) return null
    const start = new Date(Number(match[1]), Number(match[2]) - 1, 1, 0, 0, 0)
    const end = new Date(Number(match[1]), Number(match[2]), 1, 0, 0, 0)
    return { start: formatMockBackfillSensorDisplayTime(start), end: formatMockBackfillSensorDisplayTime(end) }
  }

  if (granularity === 'day') {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(trimmed)
    if (!match) return null
    const start = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]), 0, 0, 0)
    const end = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]) + 1, 0, 0, 0)
    return { start: formatMockBackfillSensorDisplayTime(start), end: formatMockBackfillSensorDisplayTime(end) }
  }

  const match = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2})(?::(\d{2}))?(?::(\d{2}))?/.exec(trimmed)
  if (!match) return null
  const start = new Date(
    Number(match[1]),
    Number(match[2]) - 1,
    Number(match[3]),
    Number(match[4]),
    Number(match[5] ?? '0'),
    Number(match[6] ?? '0')
  )
  const end = new Date(start)
  end.setHours(end.getHours() + 1)
  return { start: formatMockBackfillSensorDisplayTime(start), end: formatMockBackfillSensorDisplayTime(end) }
}

function formatMockBackfillBucket(granularity: BackfillSensorGranularity, value: Date) {
  const year = value.getFullYear()
  const month = String(value.getMonth() + 1).padStart(2, '0')
  if (granularity === 'month') {
    return `${year}-${month}`
  }
  const day = String(value.getDate()).padStart(2, '0')
  if (granularity === 'day') {
    return `${year}-${month}-${day}`
  }
  const hour = String(value.getHours()).padStart(2, '0')
  return `${year}-${month}-${day} ${hour}:00:00`
}

function normalizeMockBackfillSensorTableDetail(table: BackfillSensorTableDetail): BackfillSensorTableDetail {
  return {
    ...table,
    partitionFields: [...(table.partitionFields ?? [])],
    timeFields: (table.timeFields ?? []).map(normalizeMockBackfillSensorTableFieldOption)
  }
}

function normalizeMockBackfillSensorPayload(payload: BackfillSensorUpsertPayload): BackfillSensorUpsertPayload {
  const specificTimeValues = normalizeMockBackfillSpecificTimes(payload.specificTimeValues)
  const timeField = payload.timeField.trim()
  const recentWindowCount = Number(payload.recentWindowCount ?? 3) || 3
  const timeRangeStart = (payload.timeRangeStart ?? '').trim()
  const timeRangeEnd = (payload.timeRangeEnd ?? '').trim()

  return {
    ...payload,
    name: payload.name.trim(),
    tableId: payload.tableId.trim(),
    timeField,
    rangeType: toCanonicalMockBackfillSensorRangeType(payload.rangeType),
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

function requireMockBackfillSensor(id: string) {
  const sensor = backfillSensorsState.find((item) => item.id === id)
  if (!sensor) {
    throw new Error('感知任务不存在')
  }
  return sensor
}

function requireMockBackfillSensorTableDetail(id: string) {
  const table = mockBackfillSensorTableDetails.find((item) => item.id === id)
  if (!table) {
    throw new Error('未找到湖仓表')
  }
  return normalizeMockBackfillSensorTableDetail(table)
}

function requireMockBackfillSensorTimeField(
  table: BackfillSensorTableDetail,
  fieldName: string,
  granularity: BackfillSensorGranularity
) {
  const timeField = table.timeFields.find((field) => field.name === fieldName.trim())
  if (!timeField) {
    throw new Error('业务时间字段不存在或不可用于回溯感知')
  }
  if (!timeField.supportedGranularities.includes(granularity)) {
    throw new Error(`字段“${timeField.name}”不支持该粒度`)
  }
  return timeField
}

function assertMockBackfillSensorExactGranularity(
  table: BackfillSensorTableDetail,
  field: BackfillSensorTableFieldOption,
  granularity: BackfillSensorGranularity
) {
  const exactGranularities = new Set<BackfillSensorGranularity>([
    ...(field.partitionStrategyGranularities ?? []),
    ...(field.dataFileStrategyGranularities ?? [])
  ])
  if (exactGranularities.has(granularity)) {
    return
  }
  if (table.dataFileStrategyReason?.trim()) {
    throw new Error(table.dataFileStrategyReason.trim())
  }
  throw new Error(`字段“${field.name}”当前无法稳定感知 ${mockBackfillGranularityLabel(granularity)} 粒度`)
}

function resolveMockBackfillSensorStrategy(
  table: BackfillSensorTableDetail,
  field: BackfillSensorTableFieldOption,
  granularity: BackfillSensorGranularity
) {
  if (field.dataFileStrategyGranularities?.includes(granularity)) {
    return 'data_files' as const
  }
  if (field.partitionStrategyGranularities.includes(granularity)) {
    return 'partition' as const
  }
  if (table.dataFileStrategyReason?.trim()) {
    throw new Error(table.dataFileStrategyReason.trim())
  }
  throw new Error(`字段“${field.name}”当前无法稳定感知 ${mockBackfillGranularityLabel(granularity)} 粒度`)
}

function mockBackfillGranularityLabel(granularity: BackfillSensorGranularity) {
  switch (granularity) {
    case 'month':
      return '月'
    case 'hour':
      return '小时'
    default:
      return '天'
  }
}

function assertMockBackfillSensorRangeInput(payload: BackfillSensorUpsertPayload) {
  switch (payload.rangeType) {
    case 'recent_windows':
      if (Number(payload.recentWindowCount ?? 0) > BACKFILL_SENSOR_MAX_WINDOWS) {
        throw new Error(`最近时间窗口数量不能超过 ${BACKFILL_SENSOR_MAX_WINDOWS}`)
      }
      return
    case 'specific_times':
      if (!payload.specificTimeValues?.length) {
        throw new Error('请至少填写一个业务时间值')
      }
      if (payload.specificTimeValues.length > BACKFILL_SENSOR_MAX_WINDOWS) {
        throw new Error(`业务时间值数量不能超过 ${BACKFILL_SENSOR_MAX_WINDOWS}`)
      }
      return
    case 'time_range': {
      if (!payload.timeRangeStart || !payload.timeRangeEnd) {
        throw new Error('请完整填写业务时间范围')
      }
      const start = parseMockBackfillRangeBucket(payload.timeRangeStart, payload.granularity)
      const end = parseMockBackfillRangeBucket(payload.timeRangeEnd, payload.granularity)
      if (!start || !end) {
        throw new Error(mockBackfillRangeInvalidMessage(payload.granularity))
      }
      if (start.getTime() > end.getTime()) {
        throw new Error('业务时间范围结束值不能早于开始值')
      }
      if (countMockBackfillRangeWindows(start, end, payload.granularity) > BACKFILL_SENSOR_MAX_WINDOWS) {
        throw new Error(`时间窗口数量不能超过 ${BACKFILL_SENSOR_MAX_WINDOWS}`)
      }
      return
    }
    default:
      throw new Error('感知范围类型不合法')
  }
}

function mockBackfillRangeInvalidMessage(granularity: BackfillSensorGranularity) {
  if (granularity === 'month') {
    return '请按 YYYY-MM 这样的月份格式填写业务时间'
  }
  if (granularity === 'hour') {
    return '请按 YYYY-MM-DD HH:00:00 这样的整点格式填写业务时间'
  }
  return '请按 YYYY-MM-DD 这样的日期格式填写业务时间'
}

function parseMockBackfillRangeBucket(value: string, granularity: BackfillSensorGranularity) {
  const trimmed = value.trim()
  if (!trimmed) {
    return null
  }

  if (granularity === 'month') {
    const matched = /^(\d{4})-(\d{2})$/.exec(trimmed)
    if (!matched) {
      return null
    }
    const year = Number(matched[1])
    const month = Number(matched[2])
    if (!Number.isInteger(year) || month < 1 || month > 12) {
      return null
    }
    return new Date(Date.UTC(year, month - 1, 1, 0, 0, 0, 0))
  }

  if (granularity === 'hour') {
    const matched = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})$/.exec(trimmed)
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
    return parseMockBackfillRangeCalendarValue(year, month, day, hour)
  }

  const matched = /^(\d{4})-(\d{2})-(\d{2})$/.exec(trimmed)
  if (!matched) {
    return null
  }
  const year = Number(matched[1])
  const month = Number(matched[2])
  const day = Number(matched[3])
  return parseMockBackfillRangeCalendarValue(year, month, day)
}

function parseMockBackfillRangeCalendarValue(year: number, month: number, day: number, hour = 0) {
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
  return date
}

function countMockBackfillRangeWindows(start: Date, end: Date, granularity: BackfillSensorGranularity) {
  const cursor = new Date(start.getTime())
  let count = 0
  while (cursor.getTime() <= end.getTime()) {
    count += 1
    if (count > BACKFILL_SENSOR_MAX_WINDOWS) {
      return count
    }
    if (granularity === 'month') {
      cursor.setUTCMonth(cursor.getUTCMonth() + 1)
      continue
    }
    if (granularity === 'hour') {
      cursor.setUTCHours(cursor.getUTCHours() + 1)
      continue
    }
    cursor.setUTCDate(cursor.getUTCDate() + 1)
  }
  return count
}

function listLiveMockBackfillSensorTriggerTargets(type: BackfillSensorTriggerType): BackfillSensorTriggerTarget[] {
  const fallbackItems = mockBackfillSensorTriggerTargets[type] ?? []
  switch (type) {
    case 'dag':
      return mergeMockBackfillTriggerTargets(
        listScopedDags()
          .sort((left, right) => right.updatedAt.localeCompare(left.updatedAt))
          .map((dag) => ({
            id: dag.id,
            name: dag.name.trim() || dag.id
          })),
        fallbackItems
      )
    case 'job':
      return mergeMockBackfillTriggerTargets(
        listScopedJobs()
          .sort((left, right) => right.updatedAt.localeCompare(left.updatedAt))
          .map((job) => ({
            id: job.id,
            name: job.name.trim() || job.id
          })),
        fallbackItems
      )
    default:
      return mergeMockBackfillTriggerTargets([], fallbackItems)
  }
}

function mergeMockBackfillTriggerTargets(
  primaryItems: BackfillSensorTriggerTarget[],
  fallbackItems: BackfillSensorTriggerTarget[]
) {
  const merged = new Map<string, BackfillSensorTriggerTarget>()
  for (const item of [...primaryItems, ...fallbackItems]) {
    const id = String(item.id ?? '').trim()
    if (!id || merged.has(id)) {
      continue
    }
    const name = String(item.name ?? item.id ?? '').trim() || id
    merged.set(id, { id, name })
  }
  return [...merged.values()]
}

function resolveMockBackfillSensorTriggerTarget(type: BackfillSensorTriggerType, id: string): BackfillSensorTriggerTarget {
  const target = listLiveMockBackfillSensorTriggerTargets(type).find((item) => item.id === id.trim())
  if (!target) {
    throw new Error('触发对象不存在或当前租户不可用')
  }
  return target
}

function formatMockBackfillSensorDisplayTime(value: Date) {
  const year = value.getFullYear()
  const month = String(value.getMonth() + 1).padStart(2, '0')
  const day = String(value.getDate()).padStart(2, '0')
  const hours = String(value.getHours()).padStart(2, '0')
  const minutes = String(value.getMinutes()).padStart(2, '0')
  const seconds = String(value.getSeconds()).padStart(2, '0')
  return `${year}-${month}-${day} ${hours}:${minutes}:${seconds}`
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
  return formatMockBackfillSensorDisplayTime(parsed)
}

function resolveMockMode() {
  // 兼容生产前端原有的 VITE_USE_MOCK，以及 Vben 入口使用的 VITE_LAKEHOUSE_MOCK。
  const envValue =
    normalizeToggleValue(import.meta.env.VITE_USE_MOCK) ??
    normalizeToggleValue(import.meta.env.VITE_LAKEHOUSE_MOCK)
  // Mock data is a development aid. A production bundle must never inherit a
  // browser's old localStorage flag (for example after the same localhost
  // port was previously used for a UI-only mock preview). Keep an explicit
  // build-time opt-in available, but only read query/localStorage toggles in
  // Vite development mode.
  if (!import.meta.env.DEV) {
    return envValue === true
  }
  if (typeof window === 'undefined') {
    return envValue ?? false
  }
  const params = new URLSearchParams(window.location.search)
  const queryValue = normalizeToggleValue(params.get('mock') ?? params.get('mockApi') ?? params.get('useMockApi'))
  if (queryValue !== null) {
    window.localStorage.setItem(MOCK_MODE_STORAGE_KEY, queryValue ? '1' : '0')
    return queryValue
  }
  // Do not silently inherit a stale mock flag from a previous UI regression
  // run. Normal local platform sessions must use the real API unless mock
  // mode is explicitly enabled in the URL or at build time.
  return envValue ?? false
}

function normalizeToggleValue(value: string | boolean | null | undefined) {
  if (value === true || value === false) {
    return value
  }
  const next = String(value ?? '').trim().toLowerCase()
  if (!next) {
    return null
  }
  if (['1', 'true', 'yes', 'on'].includes(next)) {
    return true
  }
  if (['0', 'false', 'no', 'off'].includes(next)) {
    return false
  }
  return null
}

function getState() {
  if (memoryState) {
    return memoryState
  }
  if (typeof window === 'undefined') {
    memoryState = createSeedState()
    return memoryState
  }
  const raw = window.localStorage.getItem(MOCK_STATE_STORAGE_KEY)
  if (!raw) {
    memoryState = createSeedState()
    persistState()
    return memoryState
  }
  try {
    const parsed = JSON.parse(raw) as MockState
    if (parsed.version !== MOCK_STATE_VERSION || !isValidMockStateShape(parsed)) {
      throw new Error('mock state version mismatch')
    }
    memoryState = parsed
    ensureMockStateCompleteness(memoryState)
  } catch {
    memoryState = createSeedState()
    ensureMockStateCompleteness(memoryState)
    persistState()
  }
  return memoryState
}

function isValidMockStateShape(state: MockState) {
  if (
    !Array.isArray(state.tenants) ||
    !Array.isArray(state.users) ||
    !Array.isArray(state.sources) ||
    !Array.isArray(state.tables) ||
    !Array.isArray(state.jobs) ||
    !Array.isArray(state.jobRuns) ||
    !Array.isArray(state.jobReleases) ||
    !Array.isArray(state.dags) ||
    !Array.isArray(state.audits) ||
    typeof state.artifacts !== 'object' ||
    state.artifacts === null
  ) {
    return false
  }

  return state.tenants.length > 0 && state.users.length > 0
}

function ensureMockStateCompleteness(state: MockState) {
  const publishedJobs = state.jobs.filter((job) => job.status === 'published')
  for (const job of publishedJobs) {
    ensureStoredReleasesForJob(state, job.id)
  }
}

function persistState() {
  if (typeof window === 'undefined' || !memoryState) {
    return
  }
  window.localStorage.setItem(MOCK_STATE_STORAGE_KEY, JSON.stringify(memoryState))
}

function persistSessionUserId(userId: string) {
  if (typeof window === 'undefined') {
    return
  }
  window.localStorage.setItem(MOCK_SESSION_STORAGE_KEY, userId)
}

function mutateState<T>(mutator: (state: MockState) => T): T {
  const state = getState()
  const result = mutator(state)
  persistState()
  return result
}

function createSeedState(): MockState {
  const now = Date.now()
  const ts = (hoursAgo: number) => new Date(now - hoursAgo * 60 * 60 * 1000).toISOString()

  const tenants: TenantSummary[] = [
    {
      id: 'tenant-growth',
      code: 'growth',
      name: '增长业务',
      description: '负责投放转化与订单增长分析',
      builtIn: true,
      memberCount: 0,
      sourceCount: 0,
      jobCount: 0
    },
    {
      id: 'tenant-retail',
      code: 'retail',
      name: '零售供应链',
      description: '负责门店商品、库存和履约链路',
      builtIn: true,
      memberCount: 0,
      sourceCount: 0,
      jobCount: 0
    }
  ]

  const users: MockUser[] = [
    {
      id: 'user-admin',
      username: 'admin',
      displayName: '平台管理员',
      password: 'admin',
      globalRole: 'super_admin',
      lastLoginAt: ts(1),
      createdAt: ts(720),
      memberships: []
    },
    {
      id: 'user-growth-admin',
      username: 'growth_admin',
      displayName: '增长管理员',
      password: 'admin',
      globalRole: 'user',
      lastLoginAt: ts(5),
      createdAt: ts(660),
      memberships: [{ tenantId: 'tenant-growth', role: 'admin' }]
    },
    {
      id: 'user-retail-member',
      username: 'retail_member',
      displayName: '零售分析师',
      password: 'admin',
      globalRole: 'user',
      createdAt: ts(480),
      memberships: [{ tenantId: 'tenant-retail', role: 'member' }]
    }
  ]

  const sources: MockSource[] = [
    {
      id: 'source-growth-mysql',
      tenantId: 'tenant-growth',
      name: '增长 MySQL 主库',
      type: 'mysql',
      host: 'mysql-growth.internal',
      port: 3306,
      databaseName: 'growth_app',
      databases: ['growth_app'],
      username: 'growth_reader',
      password: 'secret',
      status: 'ready',
      lastTestedAt: ts(3),
      createdAt: ts(500)
    },
    {
      id: 'source-growth-clickhouse',
      tenantId: 'tenant-growth',
      name: '增长 ClickHouse',
      type: 'clickhouse',
      protocol: 'http',
      host: 'clickhouse-growth.internal',
      port: 8123,
      databaseName: 'analytics_growth',
      databases: ['analytics_growth'],
      username: 'growth_ck',
      password: 'secret',
      status: 'ready',
      lastTestedAt: ts(2),
      createdAt: ts(420)
    },
    {
      id: 'source-growth-kafka',
      tenantId: 'tenant-growth',
      name: '增长 Kafka 事件流',
      type: 'kafka',
      host: 'kafka-growth-1.internal',
      port: 9092,
      databaseName: 'kafka',
      databases: ['kafka'],
      username: 'growth_events_reader',
      password: 'secret',
      brokers: 'kafka-growth-1.internal:9092,kafka-growth-2.internal:9092',
      topic: 'growth.events',
      consumerGroup: 'lakehouse-growth-sync',
      securityProtocol: 'SASL_SSL',
      connectionOptions: 'sasl.mechanism=SCRAM-SHA-512\nauto.offset.reset=earliest',
      status: 'ready',
      lastTestedAt: ts(2.2),
      createdAt: ts(410)
    },
    {
      id: 'source-growth-mongodb',
      tenantId: 'tenant-growth',
      name: '增长 MongoDB 行为库',
      type: 'mongodb',
      protocol: 'mongodb',
      host: 'mongo-growth.internal',
      port: 27017,
      databaseName: 'growth_events',
      databases: ['growth_events'],
      username: 'growth_events',
      password: 'secret',
      connectionUri: 'mongodb://mongo-growth.internal:27017',
      connectionOptions: 'replicaSet=rs0',
      status: 'ready',
      lastTestedAt: ts(2.5),
      createdAt: ts(400)
    },
    {
      id: 'source-growth-mongodb-replica',
      tenantId: 'tenant-growth',
      name: '增长 MongoDB 实时副本',
      type: 'mongodb',
      protocol: 'mongodb',
      host: 'mongo-analytics.internal',
      port: 27017,
      databaseName: 'growth_events_cdc',
      databases: ['growth_events_cdc'],
      username: 'growth_events_cdc',
      password: 'secret',
      connectionUri: 'mongodb://mongo-analytics.internal:27017',
      connectionOptions: 'replicaSet=rs0',
      status: 'ready',
      lastTestedAt: ts(1.5),
      createdAt: ts(360)
    },
    {
      id: 'source-retail-mysql',
      tenantId: 'tenant-retail',
      name: '零售 MySQL 交易库',
      type: 'mysql',
      host: 'mysql-retail.internal',
      port: 3306,
      databaseName: 'retail_core',
      databases: ['retail_core'],
      username: 'retail_reader',
      password: 'secret',
      status: 'ready',
      lastTestedAt: ts(5),
      createdAt: ts(480)
    },
    {
      id: 'source-retail-mongodb',
      tenantId: 'tenant-retail',
      name: '零售 MongoDB 行为库',
      type: 'mongodb',
      protocol: 'mongodb',
      host: 'mongo-retail.internal',
      port: 27017,
      databaseName: 'retail_events',
      databases: ['retail_events'],
      username: 'retail_events',
      password: 'secret',
      connectionUri: 'mongodb://mongo-retail.internal:27017',
      connectionOptions: 'replicaSet=rs0',
      status: 'ready',
      lastTestedAt: ts(6),
      createdAt: ts(456)
    },
    {
      id: 'source-retail-mongodb-replica',
      tenantId: 'tenant-retail',
      name: '零售 MongoDB 实时副本',
      type: 'mongodb',
      protocol: 'mongodb',
      host: 'mongo-retail-analytics.internal',
      port: 27017,
      databaseName: 'retail_events_cdc',
      databases: ['retail_events_cdc'],
      username: 'retail_events_cdc',
      password: 'secret',
      connectionUri: 'mongodb://mongo-retail-analytics.internal:27017',
      connectionOptions: 'replicaSet=rs0',
      status: 'ready',
      lastTestedAt: ts(4),
      createdAt: ts(430)
    }
  ]

  const tables: MockTable[] = [
    buildTable({
      id: 'table-growth-orders',
      sourceId: 'source-growth-mysql',
      tenantId: 'tenant-growth',
      databaseName: 'growth_app',
      tableName: 'orders',
      primaryKey: 'order_id',
      updateColumn: 'updated_at',
      columns: [
        column('order_id', 'bigint', true, false),
        column('user_id', 'bigint'),
        column('pay_amount', 'decimal(18,2)'),
        column('status', 'varchar(32)'),
        column('updated_at', 'timestamp')
      ]
    }),
    buildTable({
      id: 'table-growth-customers',
      sourceId: 'source-growth-mysql',
      tenantId: 'tenant-growth',
      databaseName: 'growth_app',
      tableName: 'customers',
      primaryKey: 'customer_id',
      updateColumn: 'updated_at',
      columns: [
        column('customer_id', 'bigint', true, false),
        column('mobile', 'varchar(32)'),
        column('level', 'varchar(16)'),
        column('updated_at', 'timestamp')
      ]
    }),
    buildTable({
      id: 'table-growth-user-events',
      sourceId: 'source-growth-mongodb',
      tenantId: 'tenant-growth',
      databaseName: 'growth_events',
      tableName: 'user_events',
      primaryKey: '_id',
      updateColumn: 'event_time',
      columns: [
        column('_id', 'objectId', true, false),
        column('user_id', 'string'),
        column('event_name', 'string'),
        column('event_time', 'timestamp'),
        column('payload', 'json')
      ]
    }),
    buildTable({
      id: 'table-growth-campaign-touchpoints',
      sourceId: 'source-growth-mongodb',
      tenantId: 'tenant-growth',
      databaseName: 'growth_events',
      tableName: 'campaign_touchpoints',
      primaryKey: '_id',
      updateColumn: 'occurred_at',
      columns: [
        column('_id', 'objectId', true, false),
        column('campaign_id', 'string'),
        column('user_id', 'string'),
        column('channel', 'string'),
        column('occurred_at', 'timestamp')
      ]
    }),
    buildTable({
      id: 'table-retail-trade-order',
      sourceId: 'source-retail-mysql',
      tenantId: 'tenant-retail',
      databaseName: 'retail_core',
      tableName: 'trade_order',
      primaryKey: 'id',
      updateColumn: 'updated_at',
      columns: [
        column('id', 'bigint', true, false),
        column('store_id', 'bigint'),
        column('product_id', 'bigint'),
        column('pay_amount', 'decimal(18,2)'),
        column('updated_at', 'timestamp')
      ]
    }),
    buildTable({
      id: 'table-retail-trade-order-item',
      sourceId: 'source-retail-mysql',
      tenantId: 'tenant-retail',
      databaseName: 'retail_core',
      tableName: 'trade_order_item',
      primaryKey: 'id',
      updateColumn: 'updated_at',
      columns: [
        column('id', 'bigint', true, false),
        column('order_id', 'bigint'),
        column('sku_id', 'bigint'),
        column('quantity', 'int'),
        column('updated_at', 'timestamp')
      ]
    }),
    buildTable({
      id: 'table-retail-app-events',
      sourceId: 'source-retail-mongodb',
      tenantId: 'tenant-retail',
      databaseName: 'retail_events',
      tableName: 'app_events',
      primaryKey: '_id',
      updateColumn: 'event_time',
      columns: [
        column('_id', 'objectId', true, false),
        column('user_id', 'string'),
        column('event_name', 'string'),
        column('event_time', 'timestamp'),
        column('payload', 'json')
      ]
    }),
    buildTable({
      id: 'table-retail-user-sessions',
      sourceId: 'source-retail-mongodb',
      tenantId: 'tenant-retail',
      databaseName: 'retail_events',
      tableName: 'user_sessions',
      primaryKey: '_id',
      updateColumn: 'updated_at',
      columns: [
        column('_id', 'objectId', true, false),
        column('user_id', 'string'),
        column('device_id', 'string'),
        column('started_at', 'timestamp'),
        column('updated_at', 'timestamp')
      ]
    })
  ]

  const growthOrdersRun = buildJobRun({
    id: 'jobrun-growth-orders-success',
    jobId: 'job-growth-orders-ods',
    status: 'success',
    hoursAgo: 1,
    flinkJobName: 'growth-orders-ods',
    message: '订单增量同步完成，共写入 12,840 行'
  })
  const growthOrdersBackfillRunningRun = buildJobRun({
    id: 'jobrun-growth-orders-backfill-20260710-running',
    jobId: 'job-growth-orders-ods-backfill-20260710',
    status: 'running',
    hoursAgo: 0.1,
    flinkJobName: 'growth-orders-ods-backfill-20260710',
    message: '补数任务正在回填 2026-07-10 分区'
  })
  const growthOrdersBackfillFailedRun = buildJobRun({
    id: 'jobrun-growth-orders-backfill-20260709-failed',
    jobId: 'job-growth-orders-ods-backfill-20260709',
    status: 'failed',
    hoursAgo: 2,
    flinkJobName: 'growth-orders-ods-backfill-20260709',
    errorSummary: 'FlinkDeployment 运行失败，克隆任务已保留以便查看日志',
    message: 'TaskManager 执行回填 SQL 时退出，请查看任务运行日志'
  })
  const growthMetricsRun = buildJobRun({
    id: 'jobrun-growth-metrics-failed',
    jobId: 'job-growth-order-metrics',
    status: 'failed',
    hoursAgo: 4,
    flinkJobName: 'growth-order-metrics',
    errorSummary: '字段 order_date 在模板转换后为空，导致分桶字段校验失败',
    message: 'Iceberg sink rejected null partition value for order_date'
  })
  const growthExportRun = buildJobRun({
    id: 'jobrun-growth-export-success',
    jobId: 'job-growth-clickhouse-export',
    status: 'success',
    hoursAgo: 8,
    flinkJobName: 'growth-clickhouse-export',
    message: 'ClickHouse 导出完成'
  })
  const growthCdcRun = buildJobRun({
    id: 'jobrun-growth-orders-cdc-running',
    jobId: 'job-growth-orders-cdc',
    status: 'running',
    hoursAgo: 0.25,
    flinkJobName: 'growth-orders-cdc',
    message: 'CDC YAML 流任务正在持续消费 binlog'
  })
  const retailCdcRun = buildJobRun({
    id: 'jobrun-retail-cdc-running',
    jobId: 'job-retail-trade-cdc',
    status: 'running',
    hoursAgo: 0.5,
    flinkJobName: 'retail-trade-cdc',
    message: 'CDC 流任务正在持续消费 binlog'
  })
  const retailEventRun = buildJobRun({
    id: 'jobrun-retail-events-offline',
    jobId: 'job-retail-events-agg',
    status: 'offline',
    hoursAgo: 24,
    flinkJobName: 'retail-events-agg',
    message: '任务尚未重新发布'
  })

  const jobs: MockJob[] = [
    {
      id: 'job-growth-orders-ods',
      tenantId: 'tenant-growth',
      jobType: 'sql_sync',
      name: '增长订单入湖',
      runtimeName: 'growth-orders-ods',
      sourceId: 'source-growth-mysql',
      sourceTableId: 'table-growth-orders',
      sourceCatalog: '',
      sourceDatabase: 'growth_app',
      sourceTable: 'orders',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'ods',
      targetTable: 'orders_ods',
      syncMode: 'incremental',
      sqlMode: 'template',
      status: 'published',
      schedule: { enabled: true, cron: '0 */30 * * * *' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '1000m',
        taskManagerMemory: '2048m',
        taskManagerReplicas: 2,
        parallelism: 2
      },
      clickHouseSink: { columnsSql: '' },
      incremental: {
        enabled: true,
        conditions: [{ field: 'updated_at', logic: 'AND' }]
      },
      lastRun: growthOrdersRun,
      createdAt: ts(360),
      updatedAt: ts(1)
    },
    {
      id: 'job-growth-order-metrics',
      tenantId: 'tenant-growth',
      jobType: 'sql_sync',
      name: '增长订单指标汇总',
      runtimeName: 'growth-order-metrics',
      sourceId: LAKEHOUSE_SOURCE_ID,
      sourceTableId: 'lakehouse-ods-orders-ods',
      sourceCatalog: 'lakehouse',
      sourceDatabase: 'ods',
      sourceTable: 'orders_ods',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'ads',
      targetTable: 'order_metrics',
      syncMode: 'overwrite',
      sqlMode: 'custom',
      status: 'published',
      schedule: { enabled: true, cron: '0 0 * * * *' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '1000m',
        taskManagerMemory: '2048m',
        taskManagerReplicas: 1,
        parallelism: 1
      },
      clickHouseSink: { columnsSql: '' },
      incremental: { enabled: false, conditions: [] },
      sqlOverride: [
        'INSERT INTO lakehouse.ads.order_metrics',
        'SELECT',
        '  DATE_FORMAT(updated_at, \'yyyy-MM-dd\') AS order_date,',
        '  COUNT(*) AS order_count,',
        '  SUM(pay_amount) AS total_amount',
        'FROM lakehouse.ods.orders_ods',
        'GROUP BY DATE_FORMAT(updated_at, \'yyyy-MM-dd\');'
      ].join('\n'),
      lastRun: growthMetricsRun,
      createdAt: ts(336),
      updatedAt: ts(4)
    },
    {
      id: 'job-growth-clickhouse-export',
      tenantId: 'tenant-growth',
      jobType: 'sql_sync',
      name: '增长指标导出 ClickHouse',
      runtimeName: 'growth-clickhouse-export',
      sourceId: LAKEHOUSE_SOURCE_ID,
      sourceTableId: 'lakehouse-ads-order-metrics',
      sourceCatalog: 'lakehouse',
      sourceDatabase: 'ads',
      sourceTable: 'order_metrics',
      targetSourceId: 'source-growth-clickhouse',
      targetCatalog: '',
      targetDatabase: 'analytics_growth',
      targetTable: 'order_metrics_sink',
      syncMode: 'overwrite',
      sqlMode: 'custom',
      status: 'published',
      schedule: { enabled: true, cron: '0 15 * * * *' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '500m',
        taskManagerMemory: '1024m',
        taskManagerReplicas: 1,
        parallelism: 1
      },
      clickHouseSink: {
        columnsSql: 'order_date String, order_count UInt64, total_amount Decimal(18,2)'
      },
      incremental: { enabled: false, conditions: [] },
      sqlOverride: [
        'INSERT INTO default_catalog.default_database.ck_order_metrics_sink',
        'SELECT order_date, order_count, total_amount',
        'FROM lakehouse.ads.order_metrics;'
      ].join('\n'),
      lastRun: growthExportRun,
      createdAt: ts(320),
      updatedAt: ts(8)
    },
    {
      id: 'job-growth-order-metrics-acceleration',
      tenantId: 'tenant-growth',
      jobType: 'acceleration',
      name: '增长订单指标加速',
      runtimeName: 'growth-order-metrics-acceleration',
      sourceId: LAKEHOUSE_SOURCE_ID,
      sourceTableId: '',
      sourceCatalog: 'lakehouse',
      sourceDatabase: 'ads',
      sourceTable: 'order_metrics',
      targetSourceId: 'source-growth-clickhouse',
      targetCatalog: '',
      targetDatabase: 'ads',
      targetTable: 'order_metrics',
      syncMode: 'overwrite',
      sqlMode: 'template',
      status: 'published',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '500m',
        taskManagerMemory: '1024m',
        taskManagerReplicas: 1,
        parallelism: 2
      },
      clickHouseSink: { columnsSql: '' },
      incremental: { enabled: false, conditions: [] },
      sqlOverride: '',
      lastRun: {
        id: 'run-growth-order-metrics-acceleration',
        jobId: 'job-growth-order-metrics-acceleration',
        runKey: 'release:mock-acceleration',
        status: 'success',
        triggeredAt: ts(2),
        startedAt: ts(2),
        finishedAt: ts(1.9),
        flinkJobId: 'mock-acceleration-flink-job',
        flinkJobName: 'growth-order-metrics-acceleration',
        createdAt: ts(2),
        updatedAt: ts(1.9)
      },
      createdAt: ts(96),
      updatedAt: ts(1.9)
    },
    {
      id: 'job-growth-orders-cdc',
      tenantId: 'tenant-growth',
      jobType: 'cdc_yaml',
      name: '增长订单 CDC 入湖',
      runtimeName: 'growth-orders-cdc',
      sourceId: 'source-growth-mysql',
      sourceTableId: 'table-growth-orders',
      sourceCatalog: '',
      sourceDatabase: 'growth_app',
      sourceTable: 'orders',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'ods',
      targetTable: 'orders_cdc',
      syncMode: 'cdc',
      sqlMode: 'template',
      status: 'published',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '1000m',
        taskManagerMemory: '2048m',
        taskManagerReplicas: 2,
        parallelism: 2
      },
      clickHouseSink: { columnsSql: '' },
      incremental: { enabled: false, conditions: [] },
      cdc: {
        enabled: true,
        startupMode: 'initial',
        startupTimestampMillis: '',
        startupOffsetFile: '',
        startupOffsetPos: '',
        serverId: '6201-6204',
        serverTimeZone: 'Asia/Shanghai'
      },
      cdcYaml: {
        id: 'cdcyaml-growth-orders',
        jobId: 'job-growth-orders-cdc',
        sourceTableIds: ['table-growth-orders'],
        routeMode: 'same-name',
        schemaEvolution: 'lenient',
        icebergFormatVersion: '2',
        checkpointInterval: '60s',
        serverId: '6201-6204',
        startupTimestampMillis: '',
        transformFilterEnabled: false,
        transformFilter: '',
        transformPrimaryKeysEnabled: false,
        transformPrimaryKeys: [],
        transformPartitionKeysEnabled: false,
        transformPartitionKeys: [],
        transformPartitionExpressions: []
      },
      sqlOverride: '',
      lastRun: growthCdcRun,
      createdAt: ts(180),
      updatedAt: ts(0.25)
    },
    {
      id: 'job-growth-customer-dim',
      tenantId: 'tenant-growth',
      jobType: 'sql_sync',
      name: '增长客户维表',
      runtimeName: 'growth-customer-dim',
      sourceId: 'source-growth-mysql',
      sourceTableId: 'table-growth-customers',
      sourceCatalog: '',
      sourceDatabase: 'growth_app',
      sourceTable: 'customers',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'dim',
      targetTable: 'customers_dim',
      syncMode: 'overwrite',
      sqlMode: 'template',
      status: 'draft',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '500m',
        taskManagerMemory: '1024m',
        taskManagerReplicas: 1,
        parallelism: 1
      },
      clickHouseSink: { columnsSql: '' },
      incremental: { enabled: false, conditions: [] },
      createdAt: ts(200),
      updatedAt: ts(36)
    },
    {
      id: 'job-retail-trade-cdc',
      tenantId: 'tenant-retail',
      jobType: 'cdc_yaml',
      name: '零售交易 CDC 入湖',
      runtimeName: 'retail-trade-cdc',
      sourceId: 'source-retail-mysql',
      sourceTableId: 'table-retail-trade-order',
      sourceCatalog: '',
      sourceDatabase: 'retail_core',
      sourceTable: 'trade_order',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'ods',
      targetTable: 'trade_order',
      syncMode: 'cdc',
      sqlMode: 'template',
      status: 'published',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '1000m',
        taskManagerMemory: '2048m',
        taskManagerReplicas: 2,
        parallelism: 2
      },
      clickHouseSink: { columnsSql: '' },
      incremental: { enabled: false, conditions: [] },
      cdc: {
        enabled: true,
        startupMode: 'latest-offset',
        startupTimestampMillis: '',
        startupOffsetFile: '',
        startupOffsetPos: '',
        serverId: '6101-6104',
        serverTimeZone: 'Asia/Shanghai'
      },
      cdcYaml: {
        id: 'cdcyaml-retail-trade',
        jobId: 'job-retail-trade-cdc',
        sourceTableIds: ['table-retail-trade-order', 'table-retail-trade-order-item'],
        routeMode: 'same-name',
        schemaEvolution: 'lenient',
        icebergFormatVersion: '2',
        checkpointInterval: '60s',
        serverId: '6101-6104',
        startupTimestampMillis: '',
        transformFilterEnabled: false,
        transformFilter: '',
        transformPrimaryKeysEnabled: false,
        transformPrimaryKeys: [],
        transformPartitionKeysEnabled: false,
        transformPartitionKeys: [],
        transformPartitionExpressions: [],
        tableTransforms: [
          {
            sourceTableId: 'table-retail-trade-order',
            primaryKeys: ['store_id', 'id'],
            partitionKeys: ['dt'],
            partitionExpressions: [
              { field: 'dt', expression: "DATE_FORMAT(updated_at, 'yyyy-MM-dd')" }
            ],
            filter: 'pay_amount > 0'
          },
          {
            sourceTableId: 'table-retail-trade-order-item',
            primaryKeys: ['order_id', 'sku_id'],
            partitionKeys: ['updated_at']
          }
        ]
      },
      sqlOverride: '',
      lastRun: retailCdcRun,
      createdAt: ts(288),
      updatedAt: ts(0.5)
    },
    {
      id: 'job-retail-events-agg',
      tenantId: 'tenant-retail',
      jobType: 'sql_sync',
      name: '零售行为事件聚合',
      runtimeName: 'retail-events-agg',
      sourceId: 'source-retail-mongodb',
      sourceTableId: 'table-retail-app-events',
      sourceCatalog: '',
      sourceDatabase: 'retail_events',
      sourceTable: 'app_events',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'dwd',
      targetTable: 'app_events_agg',
      syncMode: 'overwrite',
      sqlMode: 'template',
      status: 'paused',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '500m',
        taskManagerMemory: '1024m',
        taskManagerReplicas: 1,
        parallelism: 1
      },
      clickHouseSink: { columnsSql: '' },
      incremental: { enabled: false, conditions: [] },
      lastRun: retailEventRun,
      createdAt: ts(140),
      updatedAt: ts(24)
    },
    {
      id: 'job-growth-orders-ods-backfill-20260710',
      tenantId: 'tenant-growth',
      jobType: 'sql_sync',
      name: '增长订单入湖（补数 2026-07-10）',
      runtimeName: 'growth-orders-ods-backfill-20260710',
      cloneSourceJobId: 'job-growth-orders-ods',
      cloneKind: 'manual_backfill',
      sourceId: 'source-growth-mysql',
      sourceTableId: 'table-growth-orders',
      sourceCatalog: '',
      sourceDatabase: 'growth_app',
      sourceTable: 'orders',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'ods',
      targetTable: 'orders_ods',
      syncMode: 'incremental',
      sqlMode: 'template',
      status: 'published',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '1000m',
        taskManagerMemory: '2048m',
        taskManagerReplicas: 2,
        parallelism: 2
      },
      clickHouseSink: { columnsSql: '' },
      incremental: {
        enabled: true,
        conditions: [{ field: 'updated_at', logic: 'AND' }]
      },
      lastRun: growthOrdersBackfillRunningRun,
      createdAt: ts(0.2),
      updatedAt: ts(0.1)
    },
    {
      id: 'job-growth-orders-ods-backfill-20260709',
      tenantId: 'tenant-growth',
      jobType: 'sql_sync',
      name: '增长订单入湖（补数 2026-07-09）',
      runtimeName: 'growth-orders-ods-backfill-20260709',
      cloneSourceJobId: 'job-growth-orders-ods',
      cloneKind: 'manual_backfill',
      sourceId: 'source-growth-mysql',
      sourceTableId: 'table-growth-orders',
      sourceCatalog: '',
      sourceDatabase: 'growth_app',
      sourceTable: 'orders',
      targetSourceId: LAKEHOUSE_SOURCE_ID,
      targetCatalog: 'lakehouse',
      targetDatabase: 'ods',
      targetTable: 'orders_ods',
      syncMode: 'incremental',
      sqlMode: 'template',
      status: 'published',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '500m',
        jobManagerMemory: '1024m',
        taskManagerCpu: '1000m',
        taskManagerMemory: '2048m',
        taskManagerReplicas: 2,
        parallelism: 2
      },
      clickHouseSink: { columnsSql: '' },
      incremental: {
        enabled: true,
        conditions: [{ field: 'updated_at', logic: 'AND' }]
      },
      lastRun: growthOrdersBackfillFailedRun,
      createdAt: ts(2.1),
      updatedAt: ts(2)
    }
  ]

  const jobRuns = [
    growthOrdersRun,
    growthMetricsRun,
    growthExportRun,
    growthCdcRun,
    retailCdcRun,
    retailEventRun,
    growthOrdersBackfillRunningRun,
    growthOrdersBackfillFailedRun
  ]

  memoryState = {
    version: MOCK_STATE_VERSION,
    tenants,
    users,
    sources,
    tables,
    jobs,
    jobRuns,
    jobReleases: [],
    dags: [],
    audits: [],
    artifacts: {}
  }

  const jobReleases: JobRelease[] = [
    buildRelease('release-growth-orders-v1', 'job-growth-orders-ods', 1, jobs[0], ts(72)),
    buildRelease('release-growth-orders-v2', 'job-growth-orders-ods', 2, jobs[0], ts(6)),
    buildRelease('release-growth-metrics-v1', 'job-growth-order-metrics', 1, jobs[1], ts(48)),
    buildRelease('release-growth-export-v1', 'job-growth-clickhouse-export', 1, jobs[2], ts(24)),
    buildRelease('release-retail-cdc-v1', 'job-retail-trade-cdc', 1, jobs[4], ts(12))
  ]

  const dags: MockDAG[] = [
    {
      id: 'dag-growth-core',
      tenantId: 'tenant-growth',
      name: '增长核心指标链路',
      description: '订单入湖 -> 指标汇总 -> ClickHouse 导出',
      status: 'active',
      schedule: { enabled: true, cron: '0 0 * * * *' },
      nodes: [
        buildDagNode('dagnode-growth-orders', 'dag-growth-core', 'job-growth-orders-ods', 140, 120, ts(120)),
        buildDagNode('dagnode-growth-metrics', 'dag-growth-core', 'job-growth-order-metrics', 460, 120, ts(120)),
        buildDagNode('dagnode-growth-export', 'dag-growth-core', 'job-growth-clickhouse-export', 780, 120, ts(120))
      ],
      edges: [
        buildDagEdge('dagedge-growth-1', 'dag-growth-core', 'dagnode-growth-orders', 'dagnode-growth-metrics', ts(120)),
        buildDagEdge('dagedge-growth-2', 'dag-growth-core', 'dagnode-growth-metrics', 'dagnode-growth-export', ts(120))
      ],
      lastRun: {
        id: 'dagrun-growth-last',
        dagId: 'dag-growth-core',
        resourceScope: 'tenant-growth',
        runKey: 'dagrun-growth-last',
        status: 'failed',
        triggeredAt: ts(4),
        startedAt: ts(4),
        finishedAt: ts(4),
        errorSummary: growthMetricsRun.errorSummary,
        createdAt: ts(4),
        updatedAt: ts(4)
      },
      lastNodeRuns: [
        buildDagNodeRun('dagnode-run-growth-orders', 'dagrun-growth-last', 'tenant-growth', 'dagnode-growth-orders', 'job-growth-orders-ods', 'success', ts(4), ''),
        buildDagNodeRun('dagnode-run-growth-metrics', 'dagrun-growth-last', 'tenant-growth', 'dagnode-growth-metrics', 'job-growth-order-metrics', 'failed', ts(4), growthMetricsRun.errorSummary ?? ''),
        buildDagNodeRun('dagnode-run-growth-export', 'dagrun-growth-last', 'tenant-growth', 'dagnode-growth-export', 'job-growth-clickhouse-export', 'skipped', ts(4), '')
      ],
      createdAt: ts(180),
      updatedAt: ts(4)
    },
    {
      id: 'dag-retail-sync',
      tenantId: 'tenant-retail',
      name: '零售交易入湖链路',
      description: '交易 CDC 与行为聚合作业',
      status: 'draft',
      schedule: { enabled: false, cron: '' },
      nodes: [
        buildDagNode('dagnode-retail-cdc', 'dag-retail-sync', 'job-retail-trade-cdc', 220, 140, ts(96)),
        buildDagNode('dagnode-retail-events', 'dag-retail-sync', 'job-retail-events-agg', 540, 140, ts(96))
      ],
      edges: [buildDagEdge('dagedge-retail-1', 'dag-retail-sync', 'dagnode-retail-cdc', 'dagnode-retail-events', ts(96))],
      createdAt: ts(96),
      updatedAt: ts(24)
    }
  ]

  const artifacts = Object.fromEntries(
    jobs.map((job) => [
      job.id,
      {
        ...buildArtifactPreview(job),
        updatedAt: job.updatedAt
      }
    ])
  ) satisfies Record<string, MockStoredArtifact>

  const audits: OperationAudit[] = [
    seedAudit('audit-1', 'POST', '/jobs/job-growth-orders-ods/release', 'release_job', 'job', 'job-growth-orders-ods', 'tenant-growth', 'user-admin', 'success', ts(6)),
    seedAudit('audit-2', 'PUT', '/jobs/job-growth-order-metrics/artifacts', 'update_job_artifacts', 'job', 'job-growth-order-metrics', 'tenant-growth', 'user-growth-admin', 'success', ts(10)),
    seedAudit('audit-3', 'POST', '/sources/source-growth-mysql/discover', 'discover_source', 'source', 'source-growth-mysql', 'tenant-growth', 'user-growth-admin', 'success', ts(12)),
    seedAudit('audit-4', 'POST', '/dags/dag-growth-core/run', 'run_dag_once', 'dag', 'dag-growth-core', 'tenant-growth', 'user-admin', 'failed', ts(4)),
    seedAudit('audit-5', 'POST', '/jobs/job-retail-trade-cdc/release', 'release_job', 'job', 'job-retail-trade-cdc', 'tenant-retail', 'user-admin', 'success', ts(12))
  ]

  memoryState = {
    version: MOCK_STATE_VERSION,
    tenants,
    users,
    sources,
    tables,
    jobs,
    jobRuns,
    jobReleases,
    dags,
    audits,
    artifacts
  }
  return memoryState
}

function buildLoginResponse(user: MockUser): LoginResponse {
  const context = buildAuthContext(user)
  return {
    token: `mock-token-${user.id}`,
    expiresAt: new Date(Date.now() + 7 * 24 * 60 * 60 * 1000).toISOString(),
    tokenType: 'Bearer',
    user: context.user,
    globalRole: context.globalRole,
    currentTenantId: context.currentTenantId,
    currentTenantCode: context.currentTenantCode,
    currentTenantName: context.currentTenantName,
    currentTenantRole: context.currentTenantRole,
    tenants: context.tenants
  }
}

function buildAuthContext(user: MockUser): AuthContext {
  const state = getState()
  const tenants = user.globalRole === 'super_admin' ? state.tenants.map(adminTenantOption) : user.memberships.map(toAuthTenant)
  const current = pickCurrentTenant(user, tenants)
  return {
    user: {
      id: user.id,
      username: user.username,
      displayName: user.displayName
    },
    globalRole: user.globalRole,
    currentTenantId: current.id,
    currentTenantCode: current.code,
    currentTenantName: current.name,
    currentTenantRole: current.role,
    tenants
  }
}

function pickCurrentTenant(user: MockUser, tenants: AuthTenant[]) {
  const preferredId = authState.currentTenantId
  const state = getState()
  if (preferredId) {
    const matched = tenants.find((tenant) => tenant.id === preferredId)
    if (matched) {
      return matched
    }
  }
  if (user.globalRole === 'super_admin') {
    return tenants[0] ?? adminTenantOption(state.tenants[0])
  }
  return tenants[0] ?? toAuthTenant({ tenantId: state.tenants[0]?.id ?? '', role: 'member' })
}

function adminTenantOption(tenant?: TenantSummary): AuthTenant {
  return {
    id: tenant?.id ?? '',
    code: tenant?.code ?? '',
    name: tenant?.name ?? '',
    role: 'admin'
  }
}

function toAuthTenant(membership: MockMembership): AuthTenant {
  const tenant = getState().tenants.find((item) => item.id === membership.tenantId)
  return {
    id: tenant?.id ?? membership.tenantId,
    code: tenant?.code ?? '',
    name: tenant?.name ?? membership.tenantId,
    role: membership.role
  }
}

function requireCurrentUser() {
  const state = getState()
  const userId =
    authState.user?.id ??
    (typeof window !== 'undefined' ? window.localStorage.getItem(MOCK_SESSION_STORAGE_KEY) ?? '' : '') ??
    ''
  const user = state.users.find((item) => item.id === userId) ?? state.users.find((item) => item.username === 'admin')
  if (!user) {
    throw new Error('当前 mock 会话未初始化')
  }
  return user
}

function currentTenantId() {
  return buildAuthContext(requireCurrentUser()).currentTenantId
}

function ensureSuperAdmin() {
  if (requireCurrentUser().globalRole !== 'super_admin') {
    throw new Error('当前账号没有平台管理权限')
  }
}

function decorateTenantSummary(tenant: TenantSummary, state = getState()): TenantSummary {
  const members = state.users.filter(
    (user) => user.globalRole === 'super_admin' || user.memberships.some((membership) => membership.tenantId === tenant.id)
  )
  return {
    ...tenant,
    memberCount: members.length,
    sourceCount: state.sources.filter((item) => item.tenantId === tenant.id).length,
    jobCount: state.jobs.filter((item) => item.tenantId === tenant.id).length
  }
}

function toManagedUser(user: MockUser, tenantId?: string): ManagedUser {
  const memberships = tenantId
    ? user.memberships.filter((membership) => membership.tenantId === tenantId)
    : user.memberships
  return {
    id: user.id,
    username: user.username,
    displayName: user.displayName,
    globalRole: user.globalRole,
    lastLoginAt: user.lastLoginAt,
    sessionNeverExpires: user.sessionNeverExpires || false,
    createdAt: user.createdAt,
    memberships: memberships.map((membership) => {
      const tenant = getState().tenants.find((item) => item.id === membership.tenantId)
      return {
        tenantId: membership.tenantId,
        tenantCode: tenant?.code ?? '',
        tenantName: tenant?.name ?? membership.tenantId,
        role: membership.role
      }
    })
  }
}

function sanitizeMemberships(
  memberships: Array<{ tenantId: string; role: TenantRole }>,
  currentUser: MockUser
): MockMembership[] {
  const tenantId = currentTenantId()
  const next = currentUser.globalRole === 'super_admin'
    ? memberships
        .map((membership) => ({
          tenantId: membership.tenantId.trim(),
          role: membership.role
        }))
        .filter((membership) => membership.tenantId)
    : [{ tenantId, role: memberships[0]?.role ?? 'member' }]
  if (next.length === 0) {
    throw new Error('至少需要选择一个租户成员关系')
  }
  return dedupeMemberships(next)
}

function dedupeMemberships(memberships: MockMembership[]) {
  const byTenant = new Map<string, MockMembership>()
  memberships.forEach((membership) => {
    byTenant.set(membership.tenantId, membership)
  })
  return [...byTenant.values()]
}

function listScopedSources() {
  return getState().sources
    .filter((source) => source.tenantId === currentTenantId())
    .map((source) => toSourceInstance(source))
}

function listScopedTables() {
  return getState().tables
    .filter((table) => table.tenantId === currentTenantId())
    .map((table) => toSourceTable(table))
}

function listScopedJobs() {
  return getState().jobs
    .filter((job) => job.tenantId === currentTenantId())
    .map((job) => toJob(job))
}

function listScopedJobReleases() {
  const state = getState()
  const jobs = state.jobs.filter((job) => job.tenantId === currentTenantId())
  return jobs.flatMap((job) => releasesForJob(state, job.id))
}

function listScopedDags() {
  return getState().dags
    .filter((dag) => dag.tenantId === currentTenantId())
    .map((dag) => toDag(dag))
}

function findScopedJob(id: string) {
  const job = getState().jobs.find((item) => item.id === id && item.tenantId === currentTenantId())
  if (!job) {
    throw new Error('任务不存在')
  }
  return toJob(job)
}

function findScopedDag(id: string) {
  const dag = getState().dags.find((item) => item.id === id && item.tenantId === currentTenantId())
  if (!dag) {
    throw new Error('DAG 不存在')
  }
  return toDag(dag)
}

function latestJobRun(jobId: string) {
  return getState().jobRuns
    .filter((run) => run.jobId === jobId)
    .sort((left, right) => right.triggeredAt.localeCompare(left.triggeredAt))[0]
}

function toSourceInstance(source: MockSource): SourceInstance {
  return {
    id: source.id,
    name: source.name,
    type: source.type,
    protocol: source.protocol,
    host: source.host,
    port: source.port,
    databaseName: source.databaseName,
    databases: source.databases,
    username: source.username,
    connectionOptions: source.connectionOptions,
    brokers: source.brokers,
    topic: source.topic,
    consumerGroup: source.consumerGroup,
    securityProtocol: source.securityProtocol,
    status: source.status,
    lastTestedAt: source.lastTestedAt,
    createdAt: source.createdAt
  }
}

function toSourceTable(table: MockTable): SourceTable {
  return {
    id: table.id,
    sourceId: table.sourceId,
    databaseName: table.databaseName,
    tableName: table.tableName,
    primaryKey: table.primaryKey,
    updateColumn: table.updateColumn,
    columns: clone(table.columns),
    indexes: clone(table.indexes),
    lastDiscoveredAt: table.lastDiscoveredAt
  }
}

function toJob(job: MockJob): SyncJob {
  return clone({
    ...job
  })
}

function toJobListSummary(job: SyncJob): SyncJob {
  const {
    clickHouseSink: _clickHouseSink,
    cdcYaml: _cdcYaml,
    sqlOverride: _sqlOverride,
    flinkDeploymentOverride: _flinkDeploymentOverride,
    cronJobOverride: _cronJobOverride,
    ...summary
  } = job
  return clone(summary)
}

function toDag(dag: MockDAG): DAGWorkflow {
  const jobsById = new Map(
    getState().jobs
      .filter((job) => job.tenantId === dag.tenantId)
      .map((job) => [job.id, toJob(job)])
  )
  return clone({
    ...dag,
    nodes: (dag.nodes ?? []).map((node) => ({
      ...node,
      job: jobsById.get(node.jobId)
    }))
  })
}

function toDagListSummary(dag: DAGWorkflow): DAGWorkflow {
  const {
    nodes: _nodes,
    edges: _edges,
    lastNodeRuns: _lastNodeRuns,
    ...summary
  } = dag
  return clone(summary)
}

function toDAGRuntimeSnapshot(dag: DAGWorkflow): DAGRuntimeSnapshot {
  const state = getState()
  return {
    dagId: dag.id,
    dagStatus: dag.status,
    runStatus: dag.lastRun?.status,
    nodes: (dag.nodes ?? []).map((node) => {
      const job = state.jobs.find((item) => item.id === node.jobId && item.tenantId === currentTenantId())
      const nodeRun = dag.lastNodeRuns?.find((item) => item.dagNodeId === node.id)
      const latestRun = latestJobRun(node.jobId)
      let runStatus = nodeRun?.status ?? latestRun?.status ?? job?.status ?? 'idle'
      if (nodeRun?.status === 'running' && nodeRun.jobRunId && latestRun?.id === nodeRun.jobRunId) {
        runStatus = latestRun.status
      }
      return {
        dagNodeId: node.id,
        jobId: node.jobId,
        jobStatus: job?.status,
        runStatus
      }
    })
  }
}

function toJobReleaseListSummary(release: JobRelease): JobRelease {
  const {
    sql: _sql,
    flinkDeploymentYaml: _flinkDeploymentYaml,
    cronJobYaml: _cronJobYaml,
    ...summary
  } = release
  return clone(summary)
}

function toOperationAuditListSummary(audit: OperationAudit): OperationAudit {
  const {
    queryJson: _queryJson,
    requestJson: _requestJson,
    userAgent: _userAgent,
    error: _error,
    ...summary
  } = audit
  return clone({
    ...summary,
    queryJson: '',
    requestJson: '',
    userAgent: ''
  })
}

function toSourceListSummary(source: SourceInstance): SourceInstance {
  const {
    username: _username,
    connectionOptions: _connectionOptions,
    ...summary
  } = source
  return clone(summary)
}

function buildLakehouseCatalogTables() {
  const tables = new Map<string, LakehouseCatalogTable>()
  getState()
    .jobs.filter((job) => job.tenantId === currentTenantId())
    .forEach((job) => {
      if (job.sourceId === LAKEHOUSE_SOURCE_ID) {
        const key = [job.sourceCatalog || 'lakehouse', job.sourceDatabase, job.sourceTable].join('.')
        tables.set(key, {
          catalog: job.sourceCatalog || 'lakehouse',
          database: job.sourceDatabase,
          table: job.sourceTable
        })
      }
      if (job.targetSourceId === LAKEHOUSE_SOURCE_ID) {
        const key = [job.targetCatalog || 'lakehouse', job.targetDatabase, job.targetTable].join('.')
        tables.set(key, {
          catalog: job.targetCatalog || 'lakehouse',
          database: job.targetDatabase,
          table: job.targetTable
        })
      }
    })
  return [...tables.values()].sort((left, right) =>
    [left.catalog, left.database, left.table].join('.').localeCompare([right.catalog, right.database, right.table].join('.'))
  )
}

function buildMockLakehouseTableStructure(catalog: string, database: string, table: string): LakehouseTableStructureDetail {
  const key = `${database.trim().toLowerCase()}.${table.trim().toLowerCase()}`
  const fields = key === 'ads.order_metrics'
    ? [
        { name: 'order_date', dataType: 'date', nullable: false, isPrimaryKey: true, isPartitionKey: true, partitionSpec: 'days' },
        { name: 'channel', dataType: 'string', nullable: false, isPrimaryKey: true, isPartitionKey: false },
        { name: 'order_count', dataType: 'long', nullable: false, isPrimaryKey: false, isPartitionKey: false },
        { name: 'total_amount', dataType: 'decimal(18,2)', nullable: true, isPrimaryKey: false, isPartitionKey: false },
        { name: 'updated_at', dataType: 'timestamp', nullable: false, isPrimaryKey: false, isPartitionKey: false }
      ]
    : key.endsWith('.collector')
      ? [
          { name: 'server', dataType: 'string', nullable: false, isPrimaryKey: true, isPartitionKey: false },
          { name: 'timestmp', dataType: 'timestamp', nullable: false, isPrimaryKey: true, isPartitionKey: true, partitionSpec: 'days' },
          { name: 'netsentspeed', dataType: 'double', nullable: true, isPrimaryKey: false, isPartitionKey: false },
          { name: 'netrecvspeed', dataType: 'double', nullable: true, isPrimaryKey: false, isPartitionKey: false }
        ]
      : [
          { name: 'id', dataType: 'long', nullable: false, isPrimaryKey: true, isPartitionKey: false },
          { name: 'name', dataType: 'string', nullable: true, isPrimaryKey: false, isPartitionKey: false },
          { name: 'updated_at', dataType: 'timestamp', nullable: false, isPrimaryKey: false, isPartitionKey: false },
          { name: 'dt', dataType: 'date', nullable: false, isPrimaryKey: false, isPartitionKey: true, partitionSpec: 'identity' }
        ]
  return {
    catalog: catalog.trim() || 'lakehouse',
    database: database.trim(),
    table: table.trim(),
    fields,
    identifierKeys: fields.filter((field) => field.isPrimaryKey).map((field) => field.name),
    partitionFields: fields
      .filter((field) => field.isPartitionKey)
      .map((field) => field.partitionSpec && field.partitionSpec !== 'identity' ? `${field.name} (${field.partitionSpec})` : field.name)
  }
}

function buildMockJobAccelerationDetail(
  job: SyncJob,
  asset: LakehouseAssetDetail,
  config: JobAccelerationConfig,
  recommendedConfig: JobAccelerationConfig
): JobAccelerationDetail {
  const preview = buildMockJobAccelerationPreview(asset, config)
  return {
    jobId: job.id,
    jobName: job.name,
    assetId: asset.id,
    catalog: asset.catalog,
    database: asset.database,
    table: asset.table,
    sourceName: asset.sourceName || job.name,
    fields: (asset.fields ?? []).map((field) => ({ ...field })),
    config: cloneMockJobAccelerationConfig(config),
    recommendedConfig: cloneMockJobAccelerationConfig(recommendedConfig),
    preview,
    status: buildMockJobAccelerationStatus(asset, config, preview),
    updatedAt: asset.latestWriteAt ?? job.updatedAt
  }
}

function buildMockJobAccelerationStatus(
  asset: LakehouseAssetDetail,
  config: JobAccelerationConfig,
  preview: JobAccelerationPreview
): JobAccelerationStatus {
  const acceleration = asset.acceleration
  const enabled = config.enabled
  const mode = config.engineMode === 'replacing_merge_tree' ? 'latest' : 'detail'
  return {
    enabled,
    status: enabled ? acceleration?.status || 'healthy' : 'unknown',
    statusTone: enabled ? acceleration?.status || 'healthy' : 'unknown',
    statusLabel: enabled ? acceleration?.statusLabel || '已开启' : '未开启',
    mode,
    modeLabel: mode === 'latest' ? '最新状态表' : '明细加速',
    targetCluster: preview.targetCluster,
    targetDatabase: preview.targetDatabase,
    targetTable: preview.targetTable,
    businessTimeField: config.versionField || '',
    engineStrategy: mode === 'latest' ? 'latest' : 'append',
    engineStrategyLabel: mode === 'latest' ? '主键合并' : '明细追加',
    enginePreview: preview.engineExpression,
    syncMethod: preview.syncModeLabel,
    syncIntervalValue: acceleration?.syncIntervalValue || 5,
    syncIntervalUnit: acceleration?.syncIntervalUnit || 'minute',
    initialLoadValue: acceleration?.initialLoadValue || 0,
    initialLoadUnit: acceleration?.initialLoadUnit || 'day',
    hotRetentionValue: config.ttlDays,
    hotRetentionUnit: 'day',
    partitionBy: preview.partitionBySql,
    orderBy: preview.orderByLabel,
    ttlExpression: preview.ttlSql,
    lastSyncAt: acceleration?.lastSyncAt,
    lastSyncDisplay: acceleration?.lastSyncDisplay || (enabled ? '尚未同步' : '未启用'),
    lagDisplay: acceleration?.lagDisplay || (enabled ? '等待首次同步' : '未启用'),
    lastSnapshotId: acceleration?.lastSnapshotId || (enabled ? '待启动' : '未启用'),
    ddlPreview: preview.ddl,
    recentRuns: acceleration?.recentRuns?.map((run) => ({
      ...run,
      status: run.statusTone
    })) || []
  }
}

function resolveMockJobAccelerationAsset(job: SyncJob): LakehouseAssetDetail {
  const summaries = listMockLakehouseAssets({}, buildLakehouseCatalogTables(), listScopedJobs())
  const summary = findMockJobAccelerationAssetSummary(summaries, job)
  if (summary) {
    return getMockLakehouseAsset(summary.id, buildLakehouseCatalogTables(), listScopedJobs())
  }
  return buildFallbackMockJobAccelerationAsset(job)
}

function findMockAccelerationJobForAsset(asset: LakehouseAssetDetail): SyncJob | null {
  const catalog = normalizeMockJobAccelerationName(asset.catalog || 'lakehouse')
  const database = normalizeMockJobAccelerationName(asset.database)
  const table = normalizeMockJobAccelerationName(asset.table)
  return listScopedJobs().find((job) =>
    job.jobType === 'acceleration' &&
    (job.sourceId || LAKEHOUSE_SOURCE_ID) === LAKEHOUSE_SOURCE_ID &&
    normalizeMockJobAccelerationName(job.sourceCatalog || 'lakehouse') === catalog &&
    normalizeMockJobAccelerationName(job.sourceDatabase) === database &&
    normalizeMockJobAccelerationName(job.sourceTable) === table
  ) ?? null
}

function findMockJobAccelerationAssetSummary(
  assets: LakehouseAssetSummary[],
  job: Pick<SyncJob, 'id' | 'targetDatabase' | 'targetTable'>
): LakehouseAssetSummary | null {
  const byPath = assets.find((asset) => matchesMockJobAccelerationAssetTarget(asset, job))
  if (byPath) {
    return byPath
  }
  return assets.find((asset) => asset.relatedTasks.some((task) => task.id === job.id)) ?? null
}

function matchesMockJobAccelerationAssetTarget(
  asset: Pick<LakehouseAssetSummary, 'database' | 'table'>,
  job: Pick<SyncJob, 'targetDatabase' | 'targetTable'>
) {
  return normalizeMockJobAccelerationName(asset.database) === normalizeMockJobAccelerationName(job.targetDatabase) &&
    normalizeMockJobAccelerationName(asset.table) === normalizeMockJobAccelerationName(job.targetTable)
}

function normalizeMockJobAccelerationName(value?: string | null) {
  return String(value ?? '')
    .trim()
    .toLowerCase()
}

function buildFallbackMockJobAccelerationAsset(job: SyncJob): LakehouseAssetDetail {
  const catalog = job.targetCatalog || 'lakehouse'
  const database = job.targetDatabase
  const table = job.targetTable
  const now = job.updatedAt || isoNow()
  return {
    id: `${catalog}.${database}.${table}`,
    catalog,
    database,
    table,
    path: `${database}.${table}`,
    sourceName: job.name,
    sourceModeLabel: job.jobType === 'cdc_yaml' ? 'CDC YAML' : job.syncMode === 'incremental' ? '增量同步' : job.syncMode === 'cdc' ? 'CDC 同步' : '批量入湖',
    latestWriteAt: now,
    latestWriteDisplay: '刚刚',
    rowCountDisplay: '未知',
    sizeDisplay: '未知',
    partitionKeys: [],
    partitionDisplay: '未配置',
    quality: 'unknown',
    qualityLabel: '未知',
    relatedTasks: [
      {
        id: job.id,
        name: job.name,
        modeLabel: job.jobType === 'cdc_yaml' ? 'CDC YAML' : job.syncMode === 'incremental' ? '增量同步' : job.syncMode === 'cdc' ? 'CDC 同步' : '批量入湖',
        statusLabel: job.status,
        statusTone: 'unknown',
        updatedAt: now
      }
    ],
    owner: '数据平台',
    domain: database,
    description: '用于任务加速配置的兜底资产视图。',
    checks: [],
    fields: [
      { name: 'id', type: 'bigint', isPrimaryKey: true },
      { name: 'updated_at', type: 'timestamp' }
    ],
    acceleration: null
  }
}

function buildMockJobAccelerationRecommendedConfig(asset: LakehouseAssetDetail): JobAccelerationConfig {
  const fields = asset.fields.length > 0 ? asset.fields : buildMockJobAccelerationFallbackFields(asset)
  const primaryKeys = fields.filter((field) => field.isPrimaryKey).map((field) => field.name)
  const engineMode: JobAccelerationEngineMode =
    primaryKeys.length > 0 ? 'replacing_merge_tree' : 'merge_tree'

  return {
    enabled: asset.acceleration?.enabled ?? false,
    targetSourceId: asset.acceleration?.targetSourceId || 'source-growth-clickhouse',
    targetCluster: JOB_ACCELERATION_CLUSTER_MACRO,
    engineMode,
    partitionEnabled: false,
    partitionExpression: '',
    ttlDays: 0
  }
}

function buildMockJobAccelerationCurrentConfig(asset: LakehouseAssetDetail): JobAccelerationConfig {
  const recommended = buildMockJobAccelerationRecommendedConfig(asset)
  if (!asset.acceleration) {
    return recommended
  }

  const partitionExpression = String(asset.acceleration.partitionBy ?? '').trim()
  return normalizeMockJobAccelerationConfig({
    enabled: asset.acceleration.enabled,
    targetSourceId: asset.acceleration.targetSourceId,
    targetCluster: asset.acceleration.targetCluster,
    engineMode: inferMockJobAccelerationEngineMode(asset),
    versionField: pickMockJobAccelerationVersionField(asset),
    partitionEnabled: Boolean(partitionExpression && partitionExpression !== 'tuple()'),
    partitionExpression: partitionExpression === 'tuple()' ? '' : partitionExpression,
    ttlDays: readMockJobAccelerationTTLDays(asset)
  }, asset)
}

function normalizeMockJobAccelerationConfig(
  input: Partial<JobAccelerationConfig>,
  asset: LakehouseAssetDetail
): JobAccelerationConfig {
  const recommended = buildMockJobAccelerationRecommendedConfig(asset)
  return {
    enabled: Boolean(input.enabled ?? recommended.enabled),
    targetSourceId: normalizeMockJobAccelerationOptionalString(input.targetSourceId) ?? recommended.targetSourceId,
    targetCluster: normalizeMockJobAccelerationCluster(input.targetCluster ?? recommended.targetCluster),
    engineMode: normalizeMockJobAccelerationEngineMode(input.engineMode ?? recommended.engineMode),
    versionField: normalizeMockJobAccelerationOptionalString(input.versionField),
    partitionEnabled: typeof input.partitionEnabled === 'boolean' ? input.partitionEnabled : recommended.partitionEnabled,
    partitionExpression: normalizeMockJobAccelerationOptionalString(input.partitionExpression) ?? '',
    ttlDays: normalizeMockJobAccelerationTTLDays(input.ttlDays ?? recommended.ttlDays)
  }
}

function cloneMockJobAccelerationConfig(config: JobAccelerationConfig): JobAccelerationConfig {
  return {
    ...config,
    targetSourceId: normalizeMockJobAccelerationOptionalString(config.targetSourceId) ?? '',
    partitionExpression: config.partitionExpression || '',
    versionField: normalizeMockJobAccelerationOptionalString(config.versionField)
  }
}

function readMockJobAccelerationConfig(assetId: string): JobAccelerationConfig | null {
  const state = readMockJobAccelerationConfigState()
  const value = state[assetId]
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    return null
  }
  return normalizeMockJobAccelerationConfig(value as Partial<JobAccelerationConfig>, {
    id: assetId,
    catalog: 'lakehouse',
    database: '',
    table: '',
    path: '',
    sourceName: '',
    sourceModeLabel: '',
    latestWriteDisplay: '',
    rowCountDisplay: '',
    sizeDisplay: '',
    partitionKeys: [],
    partitionDisplay: '',
    quality: 'unknown',
    qualityLabel: '',
    relatedTasks: [],
    owner: '',
    domain: '',
    description: '',
    checks: [],
    fields: [],
    acceleration: null
  })
}

function persistMockJobAccelerationConfig(assetId: string, config: JobAccelerationConfig) {
  if (typeof window === 'undefined') {
    return
  }
  const nextState = readMockJobAccelerationConfigState()
  nextState[assetId] = cloneMockJobAccelerationConfig(config) as unknown as Record<string, unknown>
  window.localStorage.setItem(JOB_ACCELERATION_STORAGE_KEY, JSON.stringify(nextState))
}

function readMockJobAccelerationConfigState(): Record<string, Record<string, unknown>> {
  if (typeof window === 'undefined') {
    return {}
  }
  const raw = window.localStorage.getItem(JOB_ACCELERATION_STORAGE_KEY)
  if (!raw) {
    return {}
  }
  try {
    const parsed = JSON.parse(raw) as Record<string, Record<string, unknown>>
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return {}
    }
    return parsed
  } catch {
    return {}
  }
}

function buildMockJobAccelerationPreview(
  asset: LakehouseAssetDetail,
  config: JobAccelerationConfig
): JobAccelerationPreview {
  const fields = asset.fields.length > 0 ? asset.fields : buildMockJobAccelerationFallbackFields(asset)
  const timeField = fields.find((field) => field.name === config.versionField)
    ?? fields.find((field) => field.name === pickMockJobAccelerationTimeField(fields))
  const orderKeys = resolveMockJobAccelerationOrderKeys(fields)
  const orderByLabel = orderKeys.join(', ')
  const engine = buildMockJobAccelerationEngine(config.engineMode, config.versionField, orderKeys)
  const partitionBySql = config.partitionEnabled
    ? normalizeMockJobAccelerationPartitionExpression(config.partitionExpression, timeField?.name)
    : 'tuple()'
  const partitionByLabel = config.partitionEnabled ? partitionBySql : '不分区'
  const ttlSql = config.ttlDays > 0 && timeField?.name ? `${timeField.name} + INTERVAL ${config.ttlDays} DAY` : ''
  const ttlLabel = config.ttlDays > 0 && ttlSql ? ttlSql : '不淘汰'
  const targetDatabase = sanitizeMockJobAccelerationIdentifier(asset.database) || 'lakehouse'
  const targetTable = sanitizeMockJobAccelerationIdentifier(asset.table) || 'accelerated_table'
  const resources = buildMockJobAccelerationResources(asset)
  const ddl = buildMockJobAccelerationDDL({
    targetCluster: config.targetCluster,
    targetDatabase,
    targetTable,
    fields,
    engineExpression: engine.expression,
    partitionBySql,
    orderByLabel,
    ttlSql
  })
  const flinkSql = buildMockJobAccelerationFlinkSQL(asset, targetDatabase, targetTable)
  const runnerConfigYaml = buildMockJobAccelerationRunnerConfig(
    asset,
    config,
    targetDatabase,
    targetTable
  )
  const flinkDeploymentYaml = buildMockJobAccelerationFlinkDeployment(resources)

  return {
    enabled: config.enabled,
    targetCluster: config.targetCluster,
    targetDatabase,
    targetTable,
    syncModeLabel: JOB_ACCELERATION_SYNC_MODE_LABEL,
    engineName: engine.name,
    engineLabel: config.engineMode === 'replacing_merge_tree' ? '主键合并' : '明细追加',
    engineExpression: engine.expression,
    engineDescription: engine.description,
    orderByLabel,
    partitionByLabel,
    partitionBySql,
    ttlLabel,
    ttlSql,
    ddl,
    flinkSql,
    runnerConfigYaml,
    flinkDeploymentYaml,
    resources,
    syncPolicies: [
      {
        label: '同步方式',
        value: JOB_ACCELERATION_SYNC_MODE_LABEL
      },
      {
        label: '写入链路',
        value: `${asset.sourceName} -> Flink 加速任务 -> ${targetDatabase}.${targetTable}`
      },
      {
        label: '保留策略',
        value: ttlLabel === '不淘汰' ? '默认长期保留，不自动淘汰数据' : `按 ${ttlLabel} 执行淘汰`
      }
    ]
  }
}

function buildMockJobAccelerationFlinkSQL(
  asset: LakehouseAssetDetail,
  targetDatabase: string,
  targetTable: string
) {
  const fields = asset.fields.length > 0 ? asset.fields : buildMockJobAccelerationFallbackFields(asset)
  const databaseName = sanitizeMockJobAccelerationIdentifier(asset.database) || 'default_database'
  const tableName = sanitizeMockJobAccelerationIdentifier(asset.table) || 'lakehouse_asset'
  const sinkName = `ck_${targetTable}_sink`
  return [
    "CREATE CATALOG lakehouse WITH ('type' = 'iceberg', 'catalog-type' = 'rest');",
    '',
    'USE CATALOG lakehouse;',
    `USE ${quoteMockFlinkIdentifier(databaseName)};`,
    '',
    `DROP TABLE IF EXISTS default_catalog.default_database.${quoteMockFlinkIdentifier(sinkName)};`,
    `CREATE TABLE default_catalog.default_database.${quoteMockFlinkIdentifier(sinkName)} (`,
    fields.map((field) => `  ${quoteMockFlinkIdentifier(field.name)} ${mockFlinkType(field.type)}`).join(',\n'),
    ') WITH (',
    "  'connector' = 'jdbc',",
    "  'url' = 'jdbc:clickhouse://lakehouse-ck-ha:8123/" + targetDatabase + "',",
    `  'table-name' = '${targetTable}',`,
    "  'driver' = 'com.clickhouse.jdbc.ClickHouseDriver',",
    "  'sink.buffer-flush.max-rows' = '10000',",
    "  'sink.buffer-flush.interval' = '5s'",
    ');',
    '',
    `INSERT INTO default_catalog.default_database.${quoteMockFlinkIdentifier(sinkName)}`,
    'SELECT',
    fields.map((field) => `  ${quoteMockFlinkIdentifier(field.name)}`).join(',\n'),
    `FROM ${quoteMockFlinkIdentifier('lakehouse')}.${quoteMockFlinkIdentifier(databaseName)}.${quoteMockFlinkIdentifier(tableName)};`
  ].join('\n')
}

function buildMockJobAccelerationRunnerConfig(
  asset: LakehouseAssetDetail,
  config: JobAccelerationConfig,
  targetDatabase: string,
  targetTable: string
) {
  return [
    'version: 1',
    'mode: "upsert_latest"',
    'sqlFile: "/rendered-sql/statements.sql"',
    'iceberg:',
    '  catalogName: "lakehouse"',
    '  catalogImpl: "org.apache.iceberg.rest.RESTCatalog"',
    `  database: "${escapeMockYamlString(asset.database)}"`,
    `  table: "${escapeMockYamlString(asset.table)}"`,
    '  properties:',
    '    uri: "http://amoro-rest:1630/api/iceberg/rest"',
    '    warehouse: "catalog-amoro"',
    'clickhouse:',
    `  jdbcUrl: "jdbc:clickhouse://lakehouse-ck-ha:8123/${escapeMockYamlString(targetDatabase)}?compress=0&decompress=0"`,
    `  database: "${escapeMockYamlString(targetDatabase)}"`,
    `  table: "${escapeMockYamlString(targetTable)}"`,
    `  localTable: "${escapeMockYamlString(`${targetTable}_local`)}"`,
    `  cluster: "${escapeMockYamlString(config.targetCluster)}"`,
    'sync:',
    `  id: "lakehouse.${escapeMockYamlString(asset.database)}.${escapeMockYamlString(asset.table)}.${escapeMockYamlString(targetDatabase)}.${escapeMockYamlString(targetTable)}"`,
    '  pollInterval: "30s"',
    '  startMode: "table_scan_then_incremental"',
    config.versionField ? `  versionField: "${escapeMockYamlString(config.versionField)}"` : '  versionField: ""',
    '  writeBatchSize: 10000',
    '  primaryKeys:',
    ...resolveMockJobAccelerationOrderKeys(asset.fields.length > 0 ? asset.fields : buildMockJobAccelerationFallbackFields(asset))
      .map((key) => `    - "${escapeMockYamlString(key)}"`),
    '  columns:',
    ...(asset.fields.length > 0 ? asset.fields : buildMockJobAccelerationFallbackFields(asset))
      .map((field) => `    - "${escapeMockYamlString(field.name)}"`),
  ].join('\n')
}

function buildMockJobAccelerationFlinkDeployment(resources: NonNullable<JobAccelerationPreview['resources']>) {
  return [
    'apiVersion: flink.apache.org/v1beta1',
    'kind: FlinkDeployment',
    'metadata:',
    `  name: ${resources.flinkDeploymentName || 'accel-mock-flink'}`,
    `  namespace: ${resources.namespace || 'lakehouse'}`,
    'spec:',
    '  job:',
    '    jarURI: local:///opt/flink/usrlib/lakehouse-acceleration-runner.jar',
    '    entryClass: com.lakehouse.flink.acceleration.AccelerationSqlRunner',
    '    args:',
    '      - /rendered-sql/config.yaml'
  ].join('\n')
}

function buildMockAccelerationArtifactPreview(job: SyncJob): ArtifactPreview {
  const asset = resolveMockJobAccelerationAsset(job)
  const detail = buildMockJobAccelerationDetail(
    job,
    asset,
    buildMockJobAccelerationCurrentConfig(asset),
    buildMockJobAccelerationRecommendedConfig(asset)
  )
  const expectedDeploymentName = detail.preview.resources?.flinkDeploymentName || ''
  const sqlOverride = looksLikeMockAccelerationRunnerConfig(job.sqlOverride?.trim() || '') ? job.sqlOverride?.trim() || '' : ''
  const deploymentOverride = matchesMockAccelerationDeploymentName(
    job.flinkDeploymentOverride?.trim() || '',
    expectedDeploymentName
  )
    ? job.flinkDeploymentOverride?.trim() || ''
    : ''
  return {
    sql: sqlOverride || detail.preview.runnerConfigYaml || '',
    flinkDeploymentYaml: deploymentOverride || detail.preview.flinkDeploymentYaml || '',
    cronJobYaml: '# acceleration runtime runs as a long-lived FlinkDeployment; CronJob disabled.',
    resources: {
      namespace: detail.preview.resources?.namespace || 'lakehouse',
      baseName: detail.preview.resources?.baseName || '',
      configMapName: detail.preview.resources?.configMapName || '',
      flinkDeploymentName: detail.preview.resources?.flinkDeploymentName || '',
      cronJobName: detail.preview.resources?.cronJobName || '',
      jobManagerPodPrefix: detail.preview.resources?.jobManagerPodPrefix || '',
      taskManagerPodPrefix: detail.preview.resources?.taskManagerPodPrefix || '',
      labelSelector: detail.preview.resources?.labelSelector || ''
    }
  }
}

function looksLikeMockAccelerationRunnerConfig(value: string) {
  return value.includes('version:') && value.includes('sqlFile:') && value.includes('iceberg:') && value.includes('clickhouse:') && value.includes('sync:')
}

function matchesMockAccelerationDeploymentName(value: string, expectedName: string) {
  if (!value || !expectedName) {
    return false
  }
  return value.includes('kind: FlinkDeployment') && value.includes(`name: ${expectedName}`)
}

function buildMockJobAccelerationFallbackFields(asset: LakehouseAssetDetail): LakehouseAssetField[] {
  if (asset.fields.length > 0) {
    return asset.fields.map((field) => ({ ...field }))
  }
  return [
    { name: 'id', type: 'bigint', isPrimaryKey: true },
    { name: 'updated_at', type: 'timestamp' }
  ]
}

function pickMockJobAccelerationTimeField(fields: LakehouseAssetField[]) {
  return fields.find((field) => /time|date|updated|created|version|ts/i.test(field.name))?.name
}

function pickMockJobAccelerationVersionField(asset: LakehouseAssetDetail) {
  const fields = asset.fields.length > 0 ? asset.fields : buildMockJobAccelerationFallbackFields(asset)
  const preferred = normalizeMockJobAccelerationOptionalString(asset.acceleration?.businessTimeField)
  if (preferred && fields.some((field) => field.name === preferred)) {
    return preferred
  }
  return pickMockJobAccelerationTimeField(fields)
}

function inferMockJobAccelerationEngineMode(asset: LakehouseAssetDetail): JobAccelerationEngineMode {
  const preview = String(asset.acceleration?.enginePreview ?? '').toLowerCase()
  if (preview.includes('replacingmergetree') || asset.acceleration?.engineStrategy === 'latest' || asset.acceleration?.mode === 'latest') {
    return 'replacing_merge_tree'
  }
  return 'merge_tree'
}

function readMockJobAccelerationTTLDays(asset: LakehouseAssetDetail) {
  const explicit = asset.acceleration?.hotRetentionUnit === 'day' ? asset.acceleration.hotRetentionValue : undefined
  if (typeof explicit === 'number' && Number.isFinite(explicit)) {
    return normalizeMockJobAccelerationTTLDays(explicit)
  }
  const ttl = String(asset.acceleration?.ttlExpression ?? '').match(/INTERVAL\s+(\d+)\s+DAY/i)
  if (!ttl) {
    return 0
  }
  return normalizeMockJobAccelerationTTLDays(Number(ttl[1]))
}

function normalizeMockJobAccelerationCluster(value: unknown) {
  return JOB_ACCELERATION_CLUSTER_MACRO
}

function normalizeMockJobAccelerationEngineMode(value: unknown): JobAccelerationEngineMode {
  return value === 'replacing_merge_tree' ? 'replacing_merge_tree' : 'merge_tree'
}

function normalizeMockJobAccelerationOptionalString(value: unknown) {
  const text = typeof value === 'string' ? value.trim() : value == null ? '' : String(value).trim()
  return text || undefined
}

function normalizeMockJobAccelerationTTLDays(value: unknown) {
  return Math.max(0, Number.isFinite(Number(value)) ? Math.floor(Number(value)) : 0)
}

function resolveMockJobAccelerationOrderKeys(fields: LakehouseAssetField[]) {
  const primaryKeys = fields.filter((field) => field.isPrimaryKey).map((field) => field.name)
  if (primaryKeys.length > 0) {
    return primaryKeys
  }
  const preferred = fields
    .filter((field) => /id|key|code|time|date|updated|created|version|ts/i.test(field.name))
    .map((field) => field.name)
  if (preferred.length > 0) {
    return preferred.slice(0, 3)
  }
  return fields.slice(0, 3).map((field) => field.name).filter(Boolean)
}

function buildMockJobAccelerationEngine(
  engineMode: JobAccelerationEngineMode,
  versionField: string | undefined,
  orderKeys: string[]
) {
  if (engineMode === 'replacing_merge_tree') {
    return {
      name: 'ReplacingMergeTree',
      expression: versionField ? `ReplacingMergeTree(${versionField})` : 'ReplacingMergeTree()',
      description: `按 ${versionField || orderKeys[0] || '主键'} 保留最新版本，适合最新态查询和维度覆盖。`
    }
  }
  return {
    name: 'MergeTree',
    expression: 'MergeTree()',
    description: `原样写入 ClickHouse，围绕 ${orderKeys.join(', ')} 组织排序键，适合直接加速查询。`
  }
}

function normalizeMockJobAccelerationPartitionExpression(value: string, timeField?: string) {
  const text = value.trim()
  if (text) {
    return text
  }
  if (timeField) {
    return `toYYYYMMDD(${timeField})`
  }
  return 'tuple()'
}

function buildMockJobAccelerationDDL(input: {
  targetCluster: string
  targetDatabase: string
  targetTable: string
  fields: LakehouseAssetField[]
  engineExpression: string
  partitionBySql: string
  orderByLabel: string
  ttlSql: string
}) {
  const columnLines = input.fields.map((field) => `  \`${sanitizeMockJobAccelerationIdentifier(field.name)}\` ${mapMockJobAccelerationFieldType(field.type)}`)
  const ttlLine = input.ttlSql ? `\nTTL ${input.ttlSql}` : ''
  const localTable = `${input.targetTable}_local`
  const orderBySql = input.orderByLabel || 'tuple()'
  const shardingSql = buildMockJobAccelerationShardingSQL(input.orderByLabel)
  return [
    `CREATE TABLE IF NOT EXISTS \`${input.targetDatabase}\`.\`${localTable}\``,
    `ON CLUSTER '${JOB_ACCELERATION_CLUSTER_MACRO}'`,
    '(',
    columnLines.join(',\n'),
    ')',
    `ENGINE = ${toMockReplicatedClickHouseEngine(input.engineExpression)}`,
    `PARTITION BY ${input.partitionBySql}`,
    `ORDER BY (${orderBySql})${ttlLine}`,
    'SETTINGS index_granularity = 8192;',
    '',
    `CREATE TABLE IF NOT EXISTS \`${input.targetDatabase}\`.\`${input.targetTable}\``,
    `ON CLUSTER '${JOB_ACCELERATION_CLUSTER_MACRO}'`,
    `AS \`${input.targetDatabase}\`.\`${localTable}\``,
    'ENGINE = Distributed(',
    `  '${escapeMockClickHouseString(JOB_ACCELERATION_CLUSTER_MACRO)}',`,
    `  '${escapeMockClickHouseString(input.targetDatabase)}',`,
    `  '${escapeMockClickHouseString(localTable)}',`,
    `  ${shardingSql}`,
    ');'
  ].join('\n')
}

function buildMockJobAccelerationResources(asset: LakehouseAssetDetail) {
  const database = sanitizeMockKubernetesName(asset.database || 'lakehouse')
  const table = sanitizeMockKubernetesName(asset.table || 'asset')
  const baseName = `accel-${database}-${table}`.slice(0, 52).replace(/-+$/g, '') || 'accel-lakehouse'
  return {
    namespace: 'lakehouse',
    baseName,
    configMapName: `${baseName}-artifacts`,
    flinkDeploymentName: `${baseName}-flink`,
    cronJobName: '',
    jobManagerPodPrefix: `${baseName}-jm`,
    taskManagerPodPrefix: `${baseName}-tm`,
    labelSelector: `app.kubernetes.io/part-of=lakehouse-platform,lakehouse-platform/acceleration-id=${database}-${table}`
  }
}

function toMockReplicatedClickHouseEngine(expression: string) {
  const path = "'/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}'"
  const replica = "'{replica}'"
  const replacing = expression.match(/ReplacingMergeTree\s*\(([^)]*)\)/i)
  if (replacing) {
    const versionField = replacing[1]?.trim()
    return versionField
      ? `ReplicatedReplacingMergeTree(${path}, ${replica}, \`${sanitizeMockJobAccelerationIdentifier(versionField)}\`)`
      : `ReplicatedReplacingMergeTree(${path}, ${replica})`
  }
  return `ReplicatedMergeTree(${path}, ${replica})`
}

function buildMockJobAccelerationShardingSQL(orderByLabel: string) {
  const keys = orderByLabel.split(',').map((item) => item.trim()).filter(Boolean)
  if (!keys.length || keys[0] === 'tuple()') {
    return 'rand()'
  }
  return `cityHash64(${keys.map((key) => `\`${sanitizeMockJobAccelerationIdentifier(key)}\``).join(', ')})`
}

function escapeMockClickHouseString(value: string) {
  return value.replace(/\\/g, '\\\\').replace(/'/g, "\\'")
}

function mapMockJobAccelerationFieldType(type: string) {
  const normalized = type.trim().toLowerCase()
  if (/bigint|int64|long/.test(normalized)) return 'Int64'
  if (/int|integer|smallint/.test(normalized)) return 'Int32'
  if (/double|float|decimal|number/.test(normalized)) return 'Float64'
  if (/bool/.test(normalized)) return 'UInt8'
  if (/timestamp|datetime/.test(normalized)) return 'DateTime64(3)'
  if (/date/.test(normalized)) return 'Date'
  return 'String'
}

function mockFlinkType(type: string) {
  const normalized = type.trim().toLowerCase()
  if (/bigint|int64|long/.test(normalized)) return 'BIGINT'
  if (/int|integer|smallint/.test(normalized)) return 'INT'
  if (/double|float|decimal|number/.test(normalized)) return 'DOUBLE'
  if (/bool/.test(normalized)) return 'BOOLEAN'
  if (/timestamp|datetime/.test(normalized)) return 'TIMESTAMP(3)'
  if (/date/.test(normalized)) return 'DATE'
  return 'STRING'
}

function quoteMockFlinkIdentifier(value: string) {
  return `\`${value.replace(/`/g, '``')}\``
}

function escapeMockYamlString(value: string) {
  return value.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
}

function sanitizeMockJobAccelerationIdentifier(value: string) {
  return value
    .trim()
    .replace(/[^a-zA-Z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '')
}

function sanitizeMockKubernetesName(value: string) {
  return sanitizeMockJobAccelerationIdentifier(value)
    .toLowerCase()
    .replace(/_/g, '-')
    .replace(/^-+|-+$/g, '') || 'lakehouse'
}

function releasesForJob(state: MockState, jobId: string) {
  const stored = state.jobReleases
    .filter((release) => release.jobId === jobId)
    .sort((left, right) => right.version - left.version)
  if (stored.length > 0) {
    return stored
  }
  return ensureStoredReleasesForJob(state, jobId)
}

function ensureStoredReleasesForJob(state: MockState, jobId: string) {
  const stored = state.jobReleases
    .filter((release) => release.jobId === jobId)
    .sort((left, right) => right.version - left.version)
  if (stored.length > 0) {
    return stored
  }
  const job = state.jobs.find((item) => item.id === jobId)
  if (!job || job.status !== 'published') {
    return []
  }
  const preview = buildArtifactPreview(job)
  const synthetic: JobRelease = {
    id: localId('release'),
    jobId,
    version: 1,
    sql: preview.sql,
    flinkDeploymentYaml: preview.flinkDeploymentYaml,
    cronJobYaml: preview.cronJobYaml,
    createdAt: job.updatedAt
  }
  state.jobReleases.push(synthetic)
  return [synthetic]
}

function normalizeSourceProtocol(
  type: CreateSourcePayload['type'] | UpdateSourcePayload['type'],
  protocol?: ClickHouseProtocol | MongoDBProtocol
) {
  if (type === 'clickhouse') {
    return (protocol as ClickHouseProtocol | undefined) ?? 'http'
  }
  if (type === 'mongodb') {
    return (protocol as MongoDBProtocol | undefined) ?? 'mongodb'
  }
  return undefined
}

function seedTablesForNewSource(state: MockState, source: MockSource) {
  if (state.tables.some((table) => table.sourceId === source.id)) {
    return
  }
  const baseDatabase = source.databaseName || slugify(source.name)
  const tenantId = source.tenantId
  const nextTables =
    source.type === 'kafka'
      ? [
          buildTable({
            id: localId('table'),
            sourceId: source.id,
            tenantId,
            databaseName: source.databaseName || 'kafka',
            tableName: source.topic || 'topic',
            primaryKey: 'message_key',
            updateColumn: 'event_time',
            columns: [
              column('message_key', 'string', true, false),
              column('event_time', 'timestamp'),
              column('payload', 'json')
            ]
          })
        ]
      : source.type === 'mongodb'
      ? [
          buildTable({
            id: localId('table'),
            sourceId: source.id,
            tenantId,
            databaseName: baseDatabase,
            tableName: 'app_events',
            primaryKey: '_id',
            updateColumn: 'updated_at',
            columns: [
              column('_id', 'objectId', true, false),
              column('event_name', 'string'),
              column('event_time', 'timestamp'),
              column('payload', 'json')
            ]
          })
        ]
      : [
          buildTable({
            id: localId('table'),
            sourceId: source.id,
            tenantId,
            databaseName: baseDatabase,
            tableName: 'orders',
            primaryKey: 'id',
            updateColumn: 'updated_at',
            columns: [
              column('id', 'bigint', true, false),
              column('updated_at', 'timestamp'),
              column('status', 'varchar(32)')
            ]
          }),
          buildTable({
            id: localId('table'),
            sourceId: source.id,
            tenantId,
            databaseName: baseDatabase,
            tableName: 'detail',
            primaryKey: 'id',
            updateColumn: 'updated_at',
            columns: [
              column('id', 'bigint', true, false),
              column('name', 'varchar(255)'),
              column('updated_at', 'timestamp')
            ]
          })
        ]
  state.tables.unshift(...nextTables)
}

function createExcelTables(source: MockSource, fileBase: string, tenantId: string) {
  const base = slugify(fileBase)
  return ['sheet1', 'sheet2'].map((name, index) =>
    buildTable({
      id: localId('table'),
      sourceId: source.id,
      tenantId,
      databaseName: base,
      tableName: `${base}_${name}`,
      primaryKey: 'row_id',
      updateColumn: '',
      columns: [
        column('row_id', 'bigint', true, false),
        column(index === 0 ? 'name' : 'metric', 'string'),
        column(index === 0 ? 'value' : 'amount', index === 0 ? 'string' : 'decimal(18,2)')
      ]
    })
  )
}

function buildArtifactPreview(job: SyncJob): ArtifactPreview {
  const stored = getState().artifacts[job.id]
  const resources = artifactResources(job)
  if (stored && job.sqlMode === 'custom') {
    return {
      sql: stored.sql,
      flinkDeploymentYaml: stored.flinkDeploymentYaml,
      cronJobYaml: stored.cronJobYaml,
      resources
    }
  }

  const sql = job.jobType === 'cdc_yaml' ? buildCdcPipeline(job) : buildDefaultSql(job)
  return {
    sql,
    flinkDeploymentYaml: job.flinkDeploymentOverride?.trim() || buildFlinkDeploymentYaml(job, resources),
    cronJobYaml: job.cronJobOverride?.trim() || buildCronJobYaml(job, resources),
    resources
  }
}

function artifactResources(job: Pick<SyncJob, 'id' | 'runtimeName' | 'name'>) {
  const baseName = slugify(job.runtimeName || job.name || job.id)
  return {
    namespace: 'lakehouse-platform',
    baseName,
    configMapName: `${baseName}-artifacts`,
    flinkDeploymentName: baseName,
    cronJobName: `${baseName}-scheduler`,
    jobManagerPodPrefix: `${baseName}-jm`,
    taskManagerPodPrefix: `${baseName}-tm`,
    labelSelector: `app.kubernetes.io/part-of=lakehouse-platform,lakehouse-platform/job-id=${job.id}`
  }
}

function buildDefaultSql(job: SyncJob) {
  if (job.sqlOverride?.trim()) {
    return job.sqlOverride.trim()
  }
  if (job.jobType === 'acceleration') {
    const sinkName = `ck_${slugify(job.targetTable).replace(/-/g, '_')}_sink`
    return [
      '-- lakehouse-platform bootstrap:start',
      'CREATE CATALOG lakehouse WITH (',
      "  'type' = 'iceberg'",
      ');',
      '',
      `CREATE TABLE default_catalog.default_database.${sinkName} (`,
      '  order_date STRING,',
      '  order_count BIGINT,',
      '  total_amount DECIMAL(18, 2)',
      ') WITH (',
      "  'connector' = 'jdbc',",
      `  'table-name' = '${job.targetTable}'`,
      ');',
      '-- lakehouse-platform bootstrap:end',
      '',
      `INSERT INTO default_catalog.default_database.${sinkName}`,
      'SELECT *',
      `FROM ${job.sourceCatalog || 'lakehouse'}.${job.sourceDatabase}.${job.sourceTable};`
    ].join('\n')
  }
  const sourceName = job.sourceId === LAKEHOUSE_SOURCE_ID
    ? `${job.sourceCatalog || 'lakehouse'}.${job.sourceDatabase}.${job.sourceTable}`
    : `${job.sourceDatabase}.${job.sourceTable}`
  const targetName = job.targetSourceId === LAKEHOUSE_SOURCE_ID
    ? `${job.targetCatalog || 'lakehouse'}.${job.targetDatabase}.${job.targetTable}`
    : `${job.targetDatabase}.${job.targetTable}`
  return [
    `INSERT INTO ${targetName}`,
    'SELECT *',
    `FROM ${sourceName};`
  ].join('\n')
}

function buildCdcPipeline(job: SyncJob) {
  if (job.sqlOverride?.trim()) {
    return job.sqlOverride.trim()
  }
  const source = getState().sources.find((item) => item.id === job.sourceId)
  const target = getState().sources.find((item) => item.id === job.targetSourceId)
  const sourceType = source?.type === 'mongodb' ? 'mongodb' : 'mysql'
  const targetType = job.targetSourceId === LAKEHOUSE_SOURCE_ID ? 'iceberg' : target?.type ?? 'mongodb'
  const sourceTables = resolveMockCdcYamlSourceTables(job)
  const sourceDatabase = sourceTables[0]?.databaseName || job.sourceDatabase
  const sourceNames = sourceTables.map((table) => table.tableName).filter(Boolean)
  const captureScope = job.cdcYaml?.captureScope === 'database' ? 'database' : 'table'
  const sourceSelector = captureScope === 'database'
    ? `${sourceDatabase}.\\.*`
    : sourceNames.length > 1
    ? `${sourceDatabase}.(${sourceNames.join('|')})`
    : `${sourceDatabase}.${sourceNames[0] || job.sourceTable}`
  const sinkSelector = captureScope === 'database' || sourceNames.length > 1
    ? `${job.targetDatabase}.<>`
    : `${job.targetDatabase}.${job.targetTable}`
  const transformLines = targetType === 'iceberg'
    ? buildMockCdcTransforms(job, sourceTables, sourceSelector, sourceType)
    : []
  const sourceLines = sourceType === 'mongodb'
    ? [
        'source:',
        '  type: mongodb',
        `  hosts: "${source?.host || 'mongodb.internal'}:${source?.port || 27017}"`,
        `  database: "${sourceDatabase}"`,
        `  collections: "${escapeMockYamlDoubleQuoted(sourceSelector)}"`,
        `  scan.startup.mode: "${job.cdc?.startupMode || 'initial'}"`
      ]
    : [
        'source:',
        '  type: mysql',
        `  tables: "${escapeMockYamlDoubleQuoted(sourceSelector)}"`,
        '  treat-tinyint1-as-boolean.enabled: "false"',
        `  scan.startup.mode: "${job.cdc?.startupMode || 'initial'}"`
      ]
  const sinkLines = targetType === 'iceberg'
    ? [
        'sink:',
        '  type: iceberg',
        `  catalog: ${job.targetCatalog || 'lakehouse'}`,
        `  database: ${job.targetDatabase}`
      ]
    : [
        'sink:',
        '  type: mongodb',
        `  hosts: "${target?.host || 'mongodb.internal'}:${target?.port || 27017}"`,
        `  database: "${job.targetDatabase}"`
      ]

  return [
    ...sourceLines,
    ...sinkLines,
    ...(transformLines.length > 0 ? ['transform:', ...transformLines] : []),
    'route:',
    `  - source-table: "${escapeMockYamlDoubleQuoted(sourceSelector)}"`,
    `    sink-table: "${sinkSelector}"`,
    ...(captureScope === 'database' || sourceNames.length > 1 ? ['    replace-symbol: "<>"'] : []),
    'pipeline:',
    `  name: "${job.name || job.id}"`,
    `  parallelism: ${job.resources.parallelism || 1}`
  ].join('\n')
}

function buildMockCdcTransforms(job: SyncJob, sourceTables: MockTable[], sourceSelector: string, sourceType: string) {
  const configuredRules = job.cdcYaml?.tableTransforms ?? []
  if (configuredRules.length === 0) {
    return buildMockLegacyCdcTransform(job, sourceTables, sourceSelector, sourceType)
  }

  const rules = new Map(configuredRules.map((rule) => [rule.sourceTableId, rule]))
  const lines: string[] = []
  for (const table of sourceTables) {
    const rule = rules.get(table.id)
    const primaryKeys = normalizeMockCdcFields(rule?.primaryKeys)
    const partitionKeys = normalizeMockCdcFields(rule?.partitionKeys)
    const expressions = normalizeMockCdcPartitionExpressions(rule?.partitionExpressions)
    const filter = rule?.filter?.trim() ?? ''

    lines.push(`  - source-table: "${table.databaseName}.${table.tableName}"`)
    lines.push(`    projection: "${escapeMockYamlDoubleQuoted(buildMockCdcProjection(table, expressions, false, sourceType))}"`)
    if (filter) {
      lines.push(`    filter: "${escapeMockYamlDoubleQuoted(filter)}"`)
    }
    if (primaryKeys.length > 0) {
      lines.push(`    primary-keys: "${primaryKeys.join(', ')}"`)
    }
    if (partitionKeys.length > 0) {
      lines.push(`    partition-keys: "${partitionKeys.join(', ')}"`)
    }
  }
  return lines
}

function buildMockLegacyCdcTransform(job: SyncJob, sourceTables: MockTable[], sourceSelector: string, sourceType: string) {
  const table = sourceTables[0]
  if (!table) return []
  const config = job.cdcYaml
  const expressions = config?.transformPartitionKeysEnabled
    ? normalizeMockCdcPartitionExpressions(config.transformPartitionExpressions)
    : []
  const lines = [
    `  - source-table: "${escapeMockYamlDoubleQuoted(sourceSelector)}"`,
    `    projection: "${escapeMockYamlDoubleQuoted(buildMockCdcProjection(table, expressions, sourceTables.length > 1, sourceType))}"`
  ]
  const filter = config?.transformFilterEnabled ? config.transformFilter?.trim() ?? '' : ''
  const primaryKeys = config?.transformPrimaryKeysEnabled ? normalizeMockCdcFields(config.transformPrimaryKeys) : []
  const partitionKeys = config?.transformPartitionKeysEnabled ? normalizeMockCdcFields(config.transformPartitionKeys) : []
  if (filter) lines.push(`    filter: "${escapeMockYamlDoubleQuoted(filter)}"`)
  if (primaryKeys.length > 0) lines.push(`    primary-keys: "${primaryKeys.join(', ')}"`)
  if (partitionKeys.length > 0) lines.push(`    partition-keys: "${partitionKeys.join(', ')}"`)
  return lines
}

function buildMockCdcProjection(
  table: MockTable,
  expressions: Array<{ field: string; expression: string }>,
  dynamicTable: boolean,
  sourceType: string
) {
  const dataSource = dynamicTable
    ? `'${escapeMockSqlString(sourceType)}.' || __namespace_name__ || '.' || __table_name__ AS data_source`
    : `'${escapeMockSqlString(`${sourceType}.${table.databaseName}.${table.tableName}`)}' AS data_source`
  return [
    '*',
    dataSource,
    'localtimestamp AS ingest_ts',
    "'CDC' AS cdc_op",
    'CAST(localtimestamp AS TIMESTAMP) AS cdc_op_ts',
    'CAST(NULL AS TIMESTAMP) AS window_start',
    'CAST(NULL AS TIMESTAMP) AS window_end',
    "DATE_FORMAT(localtimestamp, 'yyyyMMddHHmmss') AS batch_id",
    ...expressions.map((item) => `${item.expression} AS ${item.field}`)
  ].join(', ')
}

function normalizeMockCdcFields(values: string[] | undefined) {
  const seen = new Set<string>()
  const result: string[] = []
  for (const value of values ?? []) {
    const field = value.trim()
    const key = field.toLowerCase()
    if (!field || seen.has(key)) continue
    seen.add(key)
    result.push(field)
  }
  return result
}

function normalizeMockCdcPartitionExpressions(
  values: Array<{ field: string; expression: string }> | undefined
) {
  const seen = new Set<string>()
  const result: Array<{ field: string; expression: string }> = []
  for (const value of values ?? []) {
    const field = value.field.trim()
    const expression = value.expression.trim()
    const key = field.toLowerCase()
    if (!field || !expression || seen.has(key)) continue
    seen.add(key)
    result.push({ field, expression })
  }
  return result
}

function escapeMockYamlDoubleQuoted(value: string) {
  return value.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
}

function escapeMockSqlString(value: string) {
  return value.split("'").join("''")
}

function resolveMockCdcYamlSourceTables(job: SyncJob) {
  const selectedIds = job.cdcYaml?.sourceTableIds?.length
    ? job.cdcYaml.sourceTableIds
    : job.sourceTableId
      ? [job.sourceTableId]
      : []
  const allowed = getState().tables.filter((table) => table.sourceId === job.sourceId)
  if (job.cdcYaml?.captureScope === 'database') {
    return allowed.filter((table) => !job.sourceDatabase || table.databaseName === job.sourceDatabase)
  }
  const selected = selectedIds
    .map((id) => allowed.find((table) => table.id === id))
    .filter((table): table is MockTable => Boolean(table))
  if (selected.length > 0) {
    return selected
  }
  const fallback = allowed.find((table) => table.id === job.sourceTableId)
  return fallback ? [fallback] : []
}

function buildFlinkDeploymentYaml(job: SyncJob, resources: ArtifactPreview['resources']) {
  if (job.jobType === 'acceleration') {
    return [
      'apiVersion: flink.apache.org/v1beta1',
      'kind: FlinkDeployment',
      'metadata:',
      `  name: ${resources.flinkDeploymentName}`,
      `  namespace: ${resources.namespace}`,
      'spec:',
      '  image: mock/flink-sync:latest',
      '  serviceAccount: lakehouse-platform',
      '  flinkVersion: v1_20',
      '  flinkConfiguration:',
      `    parallelism.default: "${job.resources.parallelism}"`,
      `    table.exec.resource.default-parallelism: "${job.resources.parallelism}"`,
      '  jobManager:',
      `    resource: { cpu: "${job.resources.jobManagerCpu || '500m'}", memory: "${job.resources.jobManagerMemory}" }`,
      '  taskManager:',
      `    replicas: ${job.resources.taskManagerReplicas}`,
      `    resource: { cpu: "${job.resources.taskManagerCpu || '500m'}", memory: "${job.resources.taskManagerMemory}" }`,
      '  job:',
      `    parallelism: ${job.resources.parallelism}`,
      '    upgradeMode: savepoint',
      '    jarURI: local:///opt/flink/usrlib/flink-sql-runner-example.jar',
      '    entryClass: org.apache.flink.examples.SqlRunner',
      '    args:',
      '      - /rendered-sql/statements.sql'
    ].join('\n')
  }
  const upgradeMode = mockCDCUpgradeMode(job.cdc?.upgradeMode)
  return [
    'apiVersion: flink.apache.org/v1beta1',
    'kind: FlinkDeployment',
    'metadata:',
    `  name: ${resources.flinkDeploymentName}`,
    `  namespace: ${resources.namespace}`,
    'spec:',
    `  image: mock/flink-sync:${job.id}`,
    '  serviceAccount: lakehouse-platform',
    '  flinkVersion: v1_18',
    '  flinkConfiguration:',
    `    parallelism.default: "${job.resources.parallelism}"`,
    `    table.exec.resource.default-parallelism: "${job.resources.parallelism}"`,
    `    execution.checkpointing.interval: "${job.cdcYaml?.checkpointInterval || '60s'}"`,
    '  jobManager:',
    `    resource: { cpu: "${job.resources.jobManagerCpu || '500m'}", memory: "${job.resources.jobManagerMemory}" }`,
    '  taskManager:',
    `    replicas: ${job.resources.taskManagerReplicas}`,
    `    resource: { cpu: "${job.resources.taskManagerCpu || '500m'}", memory: "${job.resources.taskManagerMemory}" }`,
    '  job:',
    `    parallelism: ${job.resources.parallelism}`,
    `    upgradeMode: ${upgradeMode}`,
    `    jarURI: local:///opt/flink/jobs/${job.id}.jar`
  ].join('\n')
}

function mockCDCUpgradeMode(value?: string) {
  return value === 'last-state' || value === 'stateless' || value === 'savepoint'
    ? value
    : 'savepoint'
}

function buildCronJobYaml(job: SyncJob, resources: ArtifactPreview['resources']) {
  if (job.jobType === 'cdc_yaml' || job.jobType === 'acceleration' || !job.schedule.enabled) {
    return [
      'apiVersion: batch/v1',
      'kind: CronJob',
      'metadata:',
      `  name: ${resources.cronJobName}`,
      `  namespace: ${resources.namespace}`,
      'spec:',
      '  suspend: true'
    ].join('\n')
  }
  return [
    'apiVersion: batch/v1',
    'kind: CronJob',
    'metadata:',
    `  name: ${resources.cronJobName}`,
    `  namespace: ${resources.namespace}`,
    'spec:',
    `  schedule: "${job.schedule.cron}"`,
    '  suspend: false',
    '  jobTemplate:',
    '    spec:',
    '      template:',
    '        spec:',
    '          restartPolicy: Never'
  ].join('\n')
}

function buildRuntimeLogContent(job: SyncJob, run?: JobRun) {
  const status = run?.status ?? 'unknown'
  const lines = [
    `[${isoNow()}] INFO  Starting mock runtime log stream for ${job.name}`,
    `[${isoNow()}] INFO  Current status=${status}`,
    `[${isoNow()}] INFO  Source=${job.sourceDatabase}.${job.sourceTable}`,
    `[${isoNow()}] INFO  Target=${job.targetDatabase}.${job.targetTable}`
  ]
  if (status === 'failed') {
    lines.push(`[${isoNow()}] ERROR ${run?.errorSummary ?? 'Flink task failed during sink commit'}`)
    lines.push(`[${isoNow()}] ERROR Caused by: partition value validation failed for field order_date`)
  } else if (status === 'running') {
    lines.push(`[${isoNow()}] INFO  Streaming records continuously from source connector`)
  } else if (status === 'offline') {
    lines.push(`[${isoNow()}] WARN  Runtime resources have been cleaned up`)
  } else {
    lines.push(`[${isoNow()}] INFO  Job finished successfully and checkpoint state is healthy`)
  }
  return lines.join('\n')
}

function buildRuntimeLogAnalysis(job: SyncJob, payload: AnalyzeRuntimeLogsPayload): RuntimeLogAnalysis {
  const summary = [
    `任务「${job.name}」的运行日志已经做了 mock 分析。`,
    job.lastRun?.status === 'failed'
      ? `当前主要问题是：${job.lastRun.errorSummary || '下游写入阶段失败'}。`
      : '当前日志没有看到阻断级错误，任务整体更像是配置确认或资源巡检场景。',
    '建议先确认源表字段映射、分区字段是否允许为空、以及最近一次发布后的 SQL/YAML 是否发生了手工修改。',
    payload.userPrompt?.trim() ? `补充现象：${payload.userPrompt.trim()}` : ''
  ]
    .filter(Boolean)
    .join('\n')
  return {
    summary,
    analyzedAt: isoNow(),
    model: 'mock-runtime-analyzer',
    userPrompt: payload.userPrompt
  }
}

function buildDiagnosis(job: SyncJob, payload: AnalyzeRuntimeLogsPayload): RuntimeLogAnalysis {
  const summary = [
    `结论：任务「${job.name}」在 mock 环境下判定为 ${job.lastRun?.status === 'failed' ? '配置/产物问题' : '状态可恢复问题'}。`,
    job.lastRun?.status === 'failed'
      ? `最可能的直接原因是：${job.lastRun.errorSummary || '转换结果与目标表约束不一致'}。`
      : '最近一次运行没有看到硬性失败，更像是等待实例恢复或重新发布。',
    '优先建议：',
    '1. 重新生成预览产物，对比最近一次手改 SQL/YAML。',
    '2. 检查目标表分区字段、主键字段和 null 值处理逻辑。',
    '3. 如果是发布后立即失败，优先回滚到最近一个稳定版本。',
    payload.userPrompt?.trim() ? `补充上下文：${payload.userPrompt.trim()}` : ''
  ]
    .filter(Boolean)
    .join('\n')
  return {
    summary,
    analyzedAt: isoNow(),
    model: 'mock-diagnosis',
    userPrompt: payload.userPrompt
  }
}

async function streamContent(content: string, options: StreamOptions) {
  const parts = chunkText(content, 42)
  let aggregated = ''
  for (const part of parts) {
    if (options.signal?.aborted) {
      throw new DOMException('The operation was aborted.', 'AbortError')
    }
    await wait(45)
    aggregated += part
    options.onChunk?.(part)
  }
  return aggregated
}

function chunkText(content: string, size: number) {
  const parts: string[] = []
  for (let index = 0; index < content.length; index += size) {
    parts.push(content.slice(index, index + size))
  }
  return parts.length > 0 ? parts : ['']
}

function nextReleaseVersion(state: MockState, jobId: string) {
  return (
    state.jobReleases
      .filter((release) => release.jobId === jobId)
      .reduce((max, current) => Math.max(max, current.version), 0) + 1
  )
}

function upsertLatestRun(
  state: MockState,
  job: MockJob,
  status: JobRunStatus,
  options: { message: string }
) {
  const run = buildJobRun({
    id: localId('jobrun'),
    jobId: job.id,
    status,
    hoursAgo: 0,
    flinkJobName: job.runtimeName || job.id,
    errorSummary: status === 'failed' ? options.message : undefined,
    message: options.message
  })
  state.jobRuns.unshift(run)
  job.lastRun = run
}

function resolveDagRunNodeIds(dag: MockDAG, startNodeId?: string) {
  const nodes = dag.nodes ?? []
  if (!startNodeId) {
    return nodes.map((node) => node.id)
  }
  const selected = new Set<string>([startNodeId])
  const adjacency = new Map<string, string[]>()
  const reverse = new Map<string, string[]>()
  ;(dag.edges ?? []).forEach((edge) => {
    adjacency.set(edge.upstreamNodeId, [...(adjacency.get(edge.upstreamNodeId) ?? []), edge.downstreamNodeId])
    reverse.set(edge.downstreamNodeId, [...(reverse.get(edge.downstreamNodeId) ?? []), edge.upstreamNodeId])
  })
  const walk = (map: Map<string, string[]>, seed: string) => {
    const queue = [seed]
    while (queue.length > 0) {
      const current = queue.shift()
      if (!current) continue
      for (const next of map.get(current) ?? []) {
        if (selected.has(next)) continue
        selected.add(next)
        queue.push(next)
      }
    }
  }
  walk(adjacency, startNodeId)
  walk(reverse, startNodeId)
  return nodes.filter((node) => selected.has(node.id)).map((node) => node.id)
}

function scopedTenants() {
  const activeIds = new Set(listScopedJobs().map((job) => readTenantIdFromJob(job)))
  return getState().tenants
    .filter((tenant) => activeIds.has(tenant.id) || tenant.id === currentTenantId())
    .map((tenant) => ({
      id: tenant.id,
      code: tenant.code,
      name: tenant.name
    }))
}

function readTenantIdFromJob(job: SyncJob) {
  const current = getState().jobs.find((item) => item.id === job.id)
  return current?.tenantId ?? currentTenantId()
}

function recordAudit(
  state: MockState,
  options: {
    method: string
    path: string
    action: string
    resourceType: string
    resourceId: string
    request?: unknown
    platformLevel?: boolean
  }
) {
  const user = requireCurrentUser()
  const context = buildAuthContext(user)
  const tenant = state.tenants.find((item) => item.id === context.currentTenantId)
  const item: OperationAudit = {
    id: localId('audit'),
    tenantId: context.currentTenantId,
    tenantCode: context.currentTenantCode,
    tenantName: context.currentTenantName,
    resourceScope: options.platformLevel ? 'platform_internal' : 'tenant_private',
    userId: user.id,
    username: user.username,
    displayName: user.displayName,
    globalRole: user.globalRole,
    method: options.method,
    path: options.path,
    route: options.path,
    action: options.action,
    resourceType: options.resourceType,
    resourceId: options.resourceId,
    queryJson: '{}',
    requestJson: JSON.stringify(options.request ?? {}),
    statusCode: 200,
    success: true,
    clientIp: '127.0.0.1',
    userAgent: 'lakehouse-platform-mock',
    latencyMs: 12,
    createdAt: isoNow()
  }
  if (!tenant && state.tenants[0]) {
    item.tenantId = state.tenants[0].id
    item.tenantCode = state.tenants[0].code
    item.tenantName = state.tenants[0].name
  }
  state.audits.unshift(item)
  state.audits = state.audits.slice(0, 120)
}

function seedAudit(
  id: string,
  method: string,
  path: string,
  action: string,
  resourceType: string,
  resourceId: string,
  tenantId: string,
  userId: string,
  outcome: 'success' | 'failed',
  createdAt: string
): OperationAudit {
  const state = memoryState
  if (!state) {
    throw new Error('mock state is not initialized')
  }
  const user = state.users.find((item) => item.id === userId) ?? state.users[0]
  const tenant = state.tenants.find((item) => item.id === tenantId) ?? state.tenants[0]
  return {
    id,
    tenantId: tenant.id,
    tenantCode: tenant.code,
    tenantName: tenant.name,
    resourceScope: 'tenant_private',
    userId: user.id,
    username: user.username,
    displayName: user.displayName,
    globalRole: user.globalRole,
    method,
    path,
    route: path,
    action,
    resourceType,
    resourceId,
    queryJson: '{}',
    requestJson: '{}',
    statusCode: outcome === 'success' ? 200 : 500,
    success: outcome === 'success',
    error: outcome === 'success' ? '' : 'mock error',
    clientIp: '127.0.0.1',
    userAgent: 'lakehouse-platform-mock',
    latencyMs: outcome === 'success' ? 15 : 63,
    createdAt
  }
}

function buildRelease(id: string, jobId: string, version: number, job: SyncJob, createdAt: string) {
  const preview = buildArtifactPreview(job)
  return {
    id,
    jobId,
    version,
    sql: preview.sql,
    flinkDeploymentYaml: preview.flinkDeploymentYaml,
    cronJobYaml: preview.cronJobYaml,
    createdAt
  } satisfies JobRelease
}

function buildTable(input: {
  id: string
  sourceId: string
  tenantId: string
  databaseName: string
  tableName: string
  primaryKey: string
  updateColumn: string
  columns: SourceColumn[]
}): MockTable {
  return {
    id: input.id,
    sourceId: input.sourceId,
    tenantId: input.tenantId,
    databaseName: input.databaseName,
    tableName: input.tableName,
    primaryKey: input.primaryKey,
    updateColumn: input.updateColumn,
    columns: input.columns,
    indexes: [
      {
        name: `${input.tableName}_pk`,
        type: 'btree',
        columns: [input.primaryKey],
        unique: true
      }
    ] satisfies SourceIndex[],
    lastDiscoveredAt: isoNow()
  }
}

function column(name: string, dataType: string, isPrimaryKey = false, nullable = true): SourceColumn {
  return {
    name,
    dataType,
    nullable,
    isPrimaryKey
  }
}

function buildJobRun(input: {
  id: string
  jobId: string
  status: JobRunStatus
  hoursAgo: number
  flinkJobName: string
  errorSummary?: string
  message: string
}): JobRun {
  const createdAt = new Date(Date.now() - input.hoursAgo * 60 * 60 * 1000).toISOString()
  const event: JobRunEvent = {
    id: `${input.id}-event`,
    jobRunId: input.id,
    jobId: input.jobId,
    runKey: `${input.jobId}-${Math.floor(Date.now() / 1000)}`,
    toStatus: input.status,
    source: 'mock',
    message: input.message,
    flinkJobName: input.flinkJobName,
    observedAt: createdAt,
    createdAt
  }
  return {
    id: input.id,
    jobId: input.jobId,
    runKey: `${input.jobId}-${Math.floor(Date.now() / 1000)}`,
    status: input.status,
    triggeredAt: createdAt,
    startedAt: createdAt,
    finishedAt: input.status === 'running' ? undefined : createdAt,
    flinkJobId: `flink-${slugify(input.jobId)}`,
    flinkJobName: input.flinkJobName,
    kubernetesJobName: `${slugify(input.jobId)}-job`,
    errorSummary: input.errorSummary,
    events: [event],
    createdAt,
    updatedAt: createdAt
  }
}

function buildDagNode(id: string, dagId: string, jobId: string, x: number, y: number, createdAt: string): DAGNode {
  return {
    id,
    dagId,
    jobId,
    x,
    y,
    createdAt,
    updatedAt: createdAt
  }
}

function buildDagEdge(
  id: string,
  dagId: string,
  upstreamNodeId: string,
  downstreamNodeId: string,
  createdAt: string
) {
  return {
    id,
    dagId,
    upstreamNodeId,
    downstreamNodeId,
    createdAt,
    updatedAt: createdAt
  }
}

function buildDagNodeRun(
  id: string,
  dagRunId: string,
  resourceScope: string,
  dagNodeId: string,
  jobId: string,
  status: DAGNodeRun['status'],
  createdAt: string,
  errorSummary: string
): DAGNodeRun {
  return {
    id,
    dagRunId,
    resourceScope,
    dagNodeId,
    jobId,
    status,
    startedAt: createdAt,
    finishedAt: status === 'running' ? undefined : createdAt,
    errorSummary,
    createdAt,
    updatedAt: createdAt
  }
}

function pageSlice<T>(items: T[], page: number, pageSize: number): {
  items: T[]
  total: number
  page: number
  pageSize: number
} {
  const safePage = Math.max(page, 1)
  const safePageSize = Math.max(pageSize, 1)
  const start = (safePage - 1) * safePageSize
  const paged = items.slice(start, start + safePageSize)
  return {
    items: paged,
    total: items.length,
    page: safePage,
    pageSize: safePageSize
  }
}

function localId(prefix: string) {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return `${prefix}-${crypto.randomUUID()}`
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(16).slice(2, 10)}`
}

function slugify(value: string) {
  return value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48) || 'mock-item'
}

function isoNow() {
  return new Date().toISOString()
}

function clone<T>(value: T): T {
  if (typeof structuredClone === 'function') {
    try {
      return structuredClone(value)
    } catch {
      // Vue reactive proxies are JSON-serializable but cannot be structured-cloned.
    }
  }
  return JSON.parse(JSON.stringify(value)) as T
}

async function wait(duration = DEFAULT_LATENCY_MS) {
  await new Promise<void>((resolve) => {
    window.setTimeout(resolve, duration)
  })
}
