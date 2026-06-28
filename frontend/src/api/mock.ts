import { authState, type AuthContext, type AuthTenant, type GlobalRole, type TenantRole } from '../auth'
import type { OperationAudit, OperationAuditPage, OperationAuditQuery } from '../types/audit'
import type {
  AISQLSuggestion,
  ArtifactPreview,
  ClickHouseProtocol,
  DAGNode,
  DAGNodeRun,
  DAGRun,
  DAGWorkflow,
  DashboardSummary,
  JobMonitor,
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
  LineageMapQuery,
  LoginPayload,
  LoginResponse,
  ManagedUser,
  RunDAGPayload,
  SaveDAGGraphPayload,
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
const MOCK_STATE_VERSION = 2
const DEFAULT_LATENCY_MS = 120

let memoryState: MockState | null = null

export const isMockApiEnabled = resolveMockMode()

export const mockApi = {
  async login(payload: LoginPayload) {
    const cleanUsername = payload.username.trim().toLowerCase()
    const user = getState().users.find((item) => item.username.toLowerCase() === cleanUsername)
    await wait()
    if (!user || user.password !== payload.password) {
      throw new Error('账号或密码错误')
    }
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
    return clone(pageSlice(items, page, pageSize))
  },

  async listSources() {
    await wait()
    return clone(listScopedSources())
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
    const tables = mutateState((state) => {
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
          return toSourceTable(table)
        })
      recordAudit(state, {
        method: 'POST',
        path: `/sources/${id}/discover`,
        action: 'discover_source',
        resourceType: 'source',
        resourceId: id,
        request: { databaseNames: cleanDatabases }
      })
      return nextTables
    })
    await wait()
    return clone(tables)
  },

  async listSourceTables(id: string) {
    await wait()
    return clone(
      listScopedTables()
        .filter((table) => table.sourceId === id)
        .sort((left, right) => left.tableName.localeCompare(right.tableName))
    )
  },

  async listJobs() {
    await wait()
    return clone(listScopedJobs().sort((left, right) => right.updatedAt.localeCompare(left.updatedAt)))
  },

  async listJobsPage(page = 1, pageSize = 20, query: JobPageQuery = {}) {
    await wait()
    let items = listScopedJobs()
    const keyword = query.query?.trim().toLowerCase()
    if (keyword) {
      items = items.filter((job) =>
        [job.id, job.name, job.sourceDatabase, job.sourceTable, job.targetDatabase, job.targetTable]
          .some((value) => value.toLowerCase().includes(keyword))
      )
    }
    if (query.lastRunStatus) {
      items = items.filter((job) => job.lastRun?.status === query.lastRunStatus)
    }
    items.sort((left, right) => right.updatedAt.localeCompare(left.updatedAt))
    return clone(pageSlice(items, page, pageSize))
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

  async listJobMonitors() {
    await wait()
    return clone(
      listScopedJobs()
        .filter((job) => job.status === 'published')
        .map((job) => toJobMonitor(job))
    )
  },

  async getJobMonitor(id: string) {
    await wait()
    const job = findScopedJob(id)
    return clone(toJobMonitor(job))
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
      upsertLatestRun(state, current, 'success', {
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
    return clone(releasesForJob(state, jobId))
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
      current.status = 'published'
      current.sqlMode = 'custom'
      current.sqlOverride = release.sql
      current.flinkDeploymentOverride = release.flinkDeploymentYaml
      current.cronJobOverride = release.cronJobYaml
      current.updatedAt = isoNow()
      state.artifacts[jobId] = {
        sql: release.sql,
        flinkDeploymentYaml: release.flinkDeploymentYaml,
        cronJobYaml: release.cronJobYaml,
        resources: artifactResources(current),
        updatedAt: isoNow()
      }
      const publishedRelease: JobRelease = {
        id: localId('release'),
        jobId,
        version: nextReleaseVersion(state, jobId),
        sql: release.sql,
        flinkDeploymentYaml: release.flinkDeploymentYaml,
        cronJobYaml: release.cronJobYaml,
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
    return clone(listScopedDags().sort((left, right) => right.updatedAt.localeCompare(left.updatedAt)))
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

  async runDAGOnce(id: string, payload?: RunDAGPayload) {
    const run = mutateState((state) => {
      const dag = state.dags.find((item) => item.id === id && item.tenantId === currentTenantId())
      if (!dag) {
        throw new Error('DAG 不存在')
      }
      if (dag.status !== 'active') {
        throw new Error('只有启用状态的 DAG 才能运行')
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

function resolveMockMode() {
  const envValue = normalizeToggleValue(import.meta.env.VITE_USE_MOCK)
  if (typeof window === 'undefined') {
    return envValue ?? false
  }
  const params = new URLSearchParams(window.location.search)
  const queryValue = normalizeToggleValue(params.get('mock') ?? params.get('mockApi') ?? params.get('useMockApi'))
  if (queryValue !== null) {
    window.localStorage.setItem(MOCK_MODE_STORAGE_KEY, queryValue ? '1' : '0')
    return queryValue
  }
  const storedValue = normalizeToggleValue(window.localStorage.getItem(MOCK_MODE_STORAGE_KEY))
  if (storedValue !== null) {
    return storedValue
  }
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
      createdAt: ts(720),
      memberships: []
    },
    {
      id: 'user-growth-admin',
      username: 'growth_admin',
      displayName: '增长管理员',
      password: 'admin',
      globalRole: 'user',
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
        transformPartitionExpressions: []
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
    }
  ]

  const jobRuns = [growthOrdersRun, growthMetricsRun, growthExportRun, retailCdcRun, retailEventRun]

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
    source.type === 'mongodb'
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
  if (stored) {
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
    configMapName: `${baseName}-config`,
    flinkDeploymentName: `${baseName}-flink`,
    cronJobName: `${baseName}-cron`,
    jobManagerPodPrefix: `${baseName}-jm`,
    taskManagerPodPrefix: `${baseName}-tm`,
    labelSelector: `app.kubernetes.io/name=${baseName}`
  }
}

function buildDefaultSql(job: SyncJob) {
  if (job.sqlOverride?.trim()) {
    return job.sqlOverride.trim()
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
  const sourceTables = resolveMockCdcYamlSourceTables(job)
  const sourceDatabase = sourceTables[0]?.databaseName || job.sourceDatabase
  const sourceNames = sourceTables.map((table) => table.tableName).filter(Boolean)
  const sourceSelector = sourceNames.length > 1
    ? `${sourceDatabase}.(${sourceNames.join('|')})`
    : `${sourceDatabase}.${sourceNames[0] || job.sourceTable}`
  const sinkSelector = sourceNames.length > 1
    ? `${job.targetDatabase}.<>`
    : `${job.targetDatabase}.${job.targetTable}`

  return [
    'source:',
    '  type: mysql',
    `  tables: "${sourceSelector}"`,
    'sink:',
    '  type: iceberg',
    `  catalog: ${job.targetCatalog || 'lakehouse'}`,
    `  database: ${job.targetDatabase}`,
    'route:',
    `  - source-table: "${sourceSelector}"`,
    `    sink-table: "${sinkSelector}"`,
    ...(sourceNames.length > 1 ? ['    replace-symbol: "<>"'] : [])
  ].join('\n')
}

function resolveMockCdcYamlSourceTables(job: SyncJob) {
  const selectedIds = job.cdcYaml?.sourceTableIds?.length
    ? job.cdcYaml.sourceTableIds
    : job.sourceTableId
      ? [job.sourceTableId]
      : []
  const allowed = getState().tables.filter((table) => table.sourceId === job.sourceId)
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
    '  jobManager:',
    `    resource: { cpu: "${job.resources.jobManagerCpu || '500m'}", memory: "${job.resources.jobManagerMemory}" }`,
    '  taskManager:',
    `    replicas: ${job.resources.taskManagerReplicas}`,
    `    resource: { cpu: "${job.resources.taskManagerCpu || '500m'}", memory: "${job.resources.taskManagerMemory}" }`,
    '  job:',
    `    parallelism: ${job.resources.parallelism}`,
    '    upgradeMode: savepoint',
    `    jarURI: local:///opt/flink/jobs/${job.id}.jar`
  ].join('\n')
}

function buildCronJobYaml(job: SyncJob, resources: ArtifactPreview['resources']) {
  if (job.jobType === 'cdc_yaml' || !job.schedule.enabled) {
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

function toJobMonitor(job: SyncJob): JobMonitor {
  const resources = artifactResources(job)
  return {
    jobId: job.id,
    jobName: job.name,
    status: job.status,
    namespace: resources.namespace,
    serviceName: `${resources.flinkDeploymentName}-rest`,
    serviceUrl: `https://mock.local/jobs/${job.id}/dashboard`,
    available: job.status === 'published' && job.lastRun?.status !== 'offline',
    schedule: clone(job.schedule),
    updatedAt: job.updatedAt
  }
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
    return structuredClone(value)
  }
  return JSON.parse(JSON.stringify(value)) as T
}

async function wait(duration = DEFAULT_LATENCY_MS) {
  await new Promise<void>((resolve) => {
    window.setTimeout(resolve, duration)
  })
}
