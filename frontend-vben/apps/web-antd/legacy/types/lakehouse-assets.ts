export type LakehouseAssetQuality = 'healthy' | 'observing' | 'error' | 'unknown'
export type LakehouseAssetAccelerationMode = 'detail' | 'latest'
export type LakehouseAssetAccelerationEngineStrategy = 'auto' | 'append' | 'latest'
export type LakehouseAssetAccelerationWindowUnit = 'minute' | 'hour' | 'day' | 'month'

export interface LakehouseAssetField {
  name: string
  type: string
  isPrimaryKey?: boolean
  isPartitionKey?: boolean
}

export interface LakehouseAssetCheck {
  key: string
  label: string
  value: string
  level: LakehouseAssetQuality
  updatedAt?: string
}

export interface LakehouseAssetTask {
  id: string
  name: string
  modeLabel: string
  statusLabel: string
  statusTone: LakehouseAssetQuality
  updatedAt?: string
}

export interface LakehouseAssetAccelerationRun {
  id: string
  label: string
  statusLabel: string
  statusTone: LakehouseAssetQuality
  finishedAt?: string
  rowsDisplay: string
  lagDisplay: string
  snapshotId: string
}

export interface LakehouseAssetAccelerationVersion {
  id: string
  label: string
  statusLabel: string
  statusTone: LakehouseAssetQuality
  snapshotId: string
  switchedAt?: string
  distributedTable: string
  localTable: string
  deploymentName?: string
}

export interface LakehouseAssetAccelerationBuild {
  id: string
  label: string
  statusLabel: string
  statusTone: LakehouseAssetQuality
  snapshotId: string
  rowsDisplay: string
  startedAt?: string
  finishedAt?: string
  versionId?: string
  message?: string
}

export interface LakehouseAssetAcceleration {
  jobId?: string
  enabled: boolean
  status: LakehouseAssetQuality
  statusLabel: string
  mode: LakehouseAssetAccelerationMode
  modeLabel: string
  targetSourceId: string
  targetCluster: string
  targetDatabase: string
  targetTable: string
  businessTimeField: string
  engineStrategy: LakehouseAssetAccelerationEngineStrategy
  engineStrategyLabel: string
  enginePreview: string
  syncMethod: string
  syncIntervalValue: number
  syncIntervalUnit: LakehouseAssetAccelerationWindowUnit
  initialLoadValue: number
  initialLoadUnit: LakehouseAssetAccelerationWindowUnit
  hotRetentionValue: number
  hotRetentionUnit: LakehouseAssetAccelerationWindowUnit
  partitionBy: string
  orderBy: string
  ttlExpression: string
  lastSyncAt?: string
  lastSyncDisplay: string
  lagDisplay: string
  lastSnapshotId: string
  ddlPreview: string
  recentRuns: LakehouseAssetAccelerationRun[]
  onlineVersion?: string
  onlineDistributedTable?: string
  onlineLocalTable?: string
  onlineSwitchedAt?: string
  deploymentName?: string
  previousVersion?: string
  versions?: LakehouseAssetAccelerationVersion[]
  buildHistory?: LakehouseAssetAccelerationBuild[]
}

export interface LakehouseAssetSummary {
  id: string
  catalog: string
  database: string
  table: string
  path: string
  sourceName: string
  sourceModeLabel: string
  latestWriteAt?: string
  latestWriteDisplay: string
  rowCountDisplay: string
  sizeDisplay: string
  partitionKeys?: string[]
  partitionDisplay: string
  quality: LakehouseAssetQuality
  qualityLabel: string
  relatedTasks: LakehouseAssetTask[]
  acceleration?: LakehouseAssetAcceleration | null
}

export interface LakehouseAssetDetail extends LakehouseAssetSummary {
  owner: string
  domain: string
  description: string
  checks: LakehouseAssetCheck[]
  fields: LakehouseAssetField[]
  acceleration?: LakehouseAssetAcceleration | null
}

export interface LakehouseAssetListQuery {
  keyword?: string
  quality?: LakehouseAssetQuality | ''
  sourceMode?: string
  partition?: string
  page?: number
  pageSize?: number
  refresh?: boolean
}

export interface LakehouseAssetListResult {
  items: LakehouseAssetSummary[]
  total: number
  page: number
  pageSize: number
}

export interface LakehouseAssetOverview {
  totalRows: number
  tableCount: number
  todayIncrement: number
  errorTableCount: number
}

export interface LakehouseAssetTableRef {
  catalog: string
  database: string
  table: string
}
