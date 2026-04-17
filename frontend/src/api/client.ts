import type {
  AISQLSuggestion,
  ArtifactPreview,
  ClickHouseProtocol,
  DashboardSummary,
  JobMonitor,
  JobRelease,
  RuntimeLogSnapshot,
  SourceInstance,
  SourceTable,
  SyncJob
} from '../types/domain'
import { clearSession, type AuthUser, authState } from '../auth'

export interface CreateSourcePayload {
  name: string
  type: 'mysql' | 'clickhouse'
  protocol?: ClickHouseProtocol
  host: string
  port: number
  databaseName: string
  username: string
  password: string
}

export interface UpdateSourcePayload {
  name: string
  type: 'mysql' | 'clickhouse'
  protocol?: ClickHouseProtocol
  host: string
  port: number
  databaseName: string
  username: string
  password?: string
}

export interface LoginPayload {
  username: string
  password: string
}

export interface LoginResponse {
  token: string
  expiresAt: string
  user: AuthUser
  tokenType: string
}

export interface UpdateArtifactsPayload {
  sql: string
  flinkDeploymentYaml: string
  cronJobYaml: string
}

export interface ApplyAISQLPayload {
  sql: string
}

export interface UpdateJobPayload {
  name: string
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  syncMode: SyncJob['syncMode']
  schedule: SyncJob['schedule']
  resources: SyncJob['resources']
}

const API_BASE = '/api/v1'

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers ?? {})
  if (!headers.has('Content-Type') && options?.body) {
    headers.set('Content-Type', 'application/json')
  }
  if (authState.token) {
    headers.set('Authorization', `Bearer ${authState.token}`)
  }

  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers
  })

  if (!response.ok) {
    const body = (await response.json().catch(() => ({ error: response.statusText }))) as {
      error?: string
    }
    if (response.status === 401 && path !== '/auth/login') {
      clearSession()
      if (window.location.pathname !== '/login') {
        window.location.href = '/login'
      }
    }
    throw new Error(body.error ?? 'Request failed')
  }

  if (response.status === 204) {
    return undefined as T
  }

  return (await response.json()) as T
}

export const api = {
  login(payload: LoginPayload) {
    return request<LoginResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  currentUser() {
    return request<AuthUser>('/auth/me')
  },
  getDashboard() {
    return request<DashboardSummary>('/dashboard')
  },
  listSources() {
    return request<SourceInstance[]>('/sources')
  },
  createSource(payload: CreateSourcePayload) {
    return request<SourceInstance>('/sources', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  updateSource(id: string, payload: UpdateSourcePayload) {
    return request<SourceInstance>(`/sources/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  deleteSource(id: string) {
    return request<void>(`/sources/${id}`, {
      method: 'DELETE'
    })
  },
  testSource(id: string) {
    return request<SourceInstance>(`/sources/${id}/test`, {
      method: 'POST'
    })
  },
  discoverSource(id: string) {
    return request<SourceTable[]>(`/sources/${id}/discover`, {
      method: 'POST'
    })
  },
  listSourceTables(id: string) {
    return request<SourceTable[]>(`/sources/${id}/tables`)
  },
  listJobs() {
    return request<SyncJob[]>('/jobs')
  },
  listJobMonitors() {
    return request<JobMonitor[]>('/jobs/monitors')
  },
  createJob(payload: Partial<SyncJob>) {
    return request<SyncJob>('/jobs', {
      method: 'POST',
      body: JSON.stringify(payload)
    })
  },
  getJob(id: string) {
    return request<SyncJob>(`/jobs/${id}`)
  },
  getJobMonitor(id: string) {
    return request<JobMonitor>(`/jobs/${id}/monitor`)
  },
  jobRuntimeLogs(id: string) {
    return request<RuntimeLogSnapshot>(`/jobs/${id}/runtime-logs`)
  },
  deleteJob(id: string) {
    return request<void>(`/jobs/${id}`, {
      method: 'DELETE'
    })
  },
  updateJob(id: string, payload: UpdateJobPayload) {
    return request<SyncJob>(`/jobs/${id}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  updateJobArtifacts(id: string, payload: UpdateArtifactsPayload) {
    return request<ArtifactPreview>(`/jobs/${id}/artifacts`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  resetJobArtifacts(id: string) {
    return request<ArtifactPreview>(`/jobs/${id}/artifacts`, {
      method: 'DELETE'
    })
  },
  generateJobAISQL(id: string) {
    return request<AISQLSuggestion>(`/jobs/${id}/ai-sql`, {
      method: 'POST'
    })
  },
  applyJobAISQL(id: string, payload: ApplyAISQLPayload) {
    return request<ArtifactPreview>(`/jobs/${id}/ai-sql`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    })
  },
  previewJob(id: string) {
    return request<ArtifactPreview>(`/jobs/${id}/preview`, {
      method: 'POST'
    })
  },
  releaseJob(id: string) {
    return request<JobRelease>(`/jobs/${id}/release`, {
      method: 'POST'
    })
  },
  syncJobSchedule(id: string) {
    return request<ArtifactPreview>(`/jobs/${id}/schedule/sync`, {
      method: 'POST'
    })
  },
  deleteJobRuntime(id: string) {
    return request<void>(`/jobs/${id}/runtime`, {
      method: 'DELETE'
    })
  },
  listJobReleases(id: string) {
    return request<JobRelease[]>(`/jobs/${id}/releases`)
  },
  rollbackJobRelease(id: string, releaseId: string) {
    return request<JobRelease>(`/jobs/${id}/releases/${releaseId}/rollback`, {
      method: 'POST'
    })
  },
  deleteJobRelease(id: string, releaseId: string) {
    return request<void>(`/jobs/${id}/releases/${releaseId}`, {
      method: 'DELETE'
    })
  }
}
