export type ManualBackfillTargetType = 'job' | 'dag'
export type ManualBackfillBatchStatus = 'queued' | 'running' | 'success' | 'failed' | 'canceled'
export type ManualBackfillInstanceStatus = 'queued' | 'dispatching' | 'running' | 'success' | 'failed' | 'canceled'
export type ManualBackfillGranularity = 'day' | 'hour' | 'month'
export type ManualBackfillSelectionMode = 'specific' | 'range'

export interface ManualBackfillTargetSummary {
  id: string
  type: ManualBackfillTargetType
  name: string
  description: string
  targetLabel: string
  nodeCount: number
}

export interface ManualBackfillTarget extends ManualBackfillTargetSummary {
  runtimeVariables?: Record<string, string>
}

export interface ManualBackfillDraft {
  targetType: ManualBackfillTargetType
  targetId: string
  selectionMode: ManualBackfillSelectionMode
  granularity: ManualBackfillGranularity
  start: string
  end: string
  specificValue: string
  specificValues: string[]
  concurrency: number
}

export interface ManualBackfillSubmission {
  draft: ManualBackfillDraft
  target: ManualBackfillTarget
  instanceCount: number
}

export interface ManualBackfillBatch {
  id: string
  targetType: ManualBackfillTargetType
  targetId: string
  targetName: string
  targetLabel: string
  rangeLabel: string
  granularity: ManualBackfillGranularity
  concurrency?: number
  instanceCount: number
  completedCount: number
  queuedCount?: number
  successCount?: number
  failedCount?: number
  canceledCount?: number
  runningCount?: number
  status: ManualBackfillBatchStatus
  submittedBy: string
  submittedAt: string
  startedAt?: string
  finishedAt?: string
  errorSummary?: string
}

export interface ManualBackfillRelatedTask {
  type: ManualBackfillTargetType
  id: string
  name: string
  runtimeName?: string
  runStatus?: string
}

export interface ManualBackfillInstance {
  id: string
  sequence: number
  partitionValue: string
  backfillTime?: string
  windowStart?: string
  windowEnd?: string
  status: ManualBackfillInstanceStatus
  attempt: number
  relatedTask?: ManualBackfillRelatedTask
  errorSummary?: string
  startedAt?: string
  finishedAt?: string
  updatedAt: string
}

export interface ManualBackfillBatchDetail {
  batch: ManualBackfillBatch
  instances: ManualBackfillInstance[]
}

export interface ManualBackfillTargetPage {
  items: ManualBackfillTargetSummary[]
  total: number
  page: number
  pageSize: number
}

export interface ManualBackfillBatchPage {
  items: ManualBackfillBatch[]
  total: number
  page: number
  pageSize: number
}

export interface ManualBackfillTargetQuery {
  query?: string
}

export interface ManualBackfillBatchQuery {
  status?: ManualBackfillBatchStatus | ''
  targetType?: ManualBackfillTargetType | ''
  query?: string
}

export interface CreateManualBackfillBatchPayload {
  targetType: ManualBackfillTargetType
  targetId: string
  selectionMode: ManualBackfillSelectionMode
  granularity: ManualBackfillGranularity
  start: string
  end: string
  specificValues: string[]
  concurrency: number
  requestKey?: string
}
