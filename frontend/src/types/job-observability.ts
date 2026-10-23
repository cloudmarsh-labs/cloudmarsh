export type FlinkJobState =
  | 'INITIALIZING'
  | 'CREATED'
  | 'RUNNING'
  | 'FAILING'
  | 'FAILED'
  | 'CANCELLING'
  | 'CANCELED'
  | 'FINISHED'
  | 'RESTARTING'
  | 'SUSPENDED'
  | 'RECONCILING'

export interface FlinkCheckpointPoint {
  at: string
  durationMs: number
  sizeBytes: number
}

export interface FlinkCheckpointSummary {
  completed: number
  failed: number
  inProgress: number
  lastDurationMs: number | null
  lastSizeBytes: number | null
  lastCompletedAt: string | null
  history: FlinkCheckpointPoint[]
}

export interface FlinkCommitSummary {
  pending: number
  successful: number
  failed: number
  retried: number
}

export interface FlinkErrorSummary {
  source: number
  sinkWrite: number
  send: number
  schemaFailed: number
  schemaIgnored: number
}

export interface FlinkOperatorSummary {
  name: string
  parallelism: number
  recordsIn: number
  recordsOut: number
  busyPercent: number
  backpressurePercent: number
}

export interface FlinkJobSummary {
  flinkJobId: string
  jobName: string
  status: FlinkJobState
  startedAt: string | null
  uptimeSeconds: number
  parallelism: number
  taskManagers: number
  slotsTotal: number
  slotsAvailable: number
  throughputInPerSecond: number
  throughputOutPerSecond: number
  sourceLagSeconds: number | null
  emitLagSeconds: number | null
  sourceIdleSeconds: number | null
  restarts: number
  checkpoints: FlinkCheckpointSummary
  commits: FlinkCommitSummary
  errors: FlinkErrorSummary
  lagHistory: number[]
  throughputHistory: number[]
  operators: FlinkOperatorSummary[]
}

export interface GrafanaDashboardRef {
  title: string
  dashboardUid: string
  dashboardSlug: string
  orgId: number
  jobName: string
  from: string
  to: string
  refresh: string
  timezone: string
  /** Grafana 相对路径，已带上 var-job_name 等查询参数 */
  path: string
  /** 直连 Grafana 的完整地址 */
  url: string
}

export interface JobObservability {
  jobId: string
  /** 是否属于实时任务，只有实时任务展示 Flink / Grafana 看板 */
  streamCapable: boolean
  flink: FlinkJobSummary | null
  grafana: GrafanaDashboardRef | null
  generatedAt: string
}

export interface GrafanaEmbedURL {
  url: string
  expiresAt: string
}

export interface FlinkRuntimeSummary {
  flinkJobId: string
  jobName?: string
  state?: string
  startedAt?: string
  uptimeSeconds: number
  checkpoint: {
    completed: number
    failed: number
    inProgress: number
    lastDurationMs?: number
    lastCompletedAt?: string
  }
}
