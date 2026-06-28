import type {
  AISQLSuggestion,
  ArtifactPreview,
  ClickHouseProtocol,
  MongoDBProtocol,
  DAGEdge,
  DAGNode,
  DAGRun,
  DashboardSummary,
  DAGWorkflow,
  JobMonitor,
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
import type { OperationAuditPage, OperationAuditQuery } from '../types/audit'
import { clearSession, authState, type AuthContext } from '../auth'
import { isMockApiEnabled, mockApi } from './mock'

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

export interface CreateSourcePayload {
  name: string
  type: 'mysql' | 'clickhouse' | 'mongodb'
  protocol?: ClickHouseProtocol | MongoDBProtocol
  host: string
  port: number
  databaseName: string
  username: string
  password: string
  connectionUri?: string
  connectionOptions?: string
}

export interface UpdateSourcePayload {
  name: string
  type: 'mysql' | 'clickhouse' | 'mongodb'
  protocol?: ClickHouseProtocol | MongoDBProtocol
  host: string
  port: number
  databaseName: string
  username: string
  password?: string
  connectionUri?: string
  connectionOptions?: string
}

export interface DiscoverSourcePayload {
  databaseNames?: string[]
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
  memberships: MembershipPayload[]
}

export interface UpdateUserPayload {
  displayName: string
  password?: string
  globalRole: 'user' | 'super_admin'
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
  lastRunStatus?: JobRun['status']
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

async function parseRequestError(response: Response, path: string): Promise<Error> {
  const body = (await response.json().catch(() => ({ error: response.statusText }))) as {
    error?: string
  }
  if (response.status === 401 && path !== '/auth/login') {
    clearSession()
    if (window.location.pathname !== '/login') {
      window.location.href = '/login'
    }
  }
  return new Error(body.error ?? 'Request failed')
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
  listSources() {
    if (isMockApiEnabled) {
      return mockApi.listSources()
    }
    return request<SourceInstance[]>('/sources')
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
    return request<SourceTable[]>(`/sources/${id}/discover`, {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  listSourceTables(id: string) {
    if (isMockApiEnabled) {
      return mockApi.listSourceTables(id)
    }
    return request<SourceTable[]>(`/sources/${id}/tables`)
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
    if (query.lastRunStatus) {
      params.set('lastRunStatus', query.lastRunStatus)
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
  listJobMonitors() {
    if (isMockApiEnabled) {
      return mockApi.listJobMonitors()
    }
    return request<JobMonitor[]>('/jobs/monitors')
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
  getJobMonitor(id: string) {
    if (isMockApiEnabled) {
      return mockApi.getJobMonitor(id)
    }
    return request<JobMonitor>(`/jobs/${id}/monitor`)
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
