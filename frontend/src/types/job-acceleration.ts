import type { LakehouseAssetField } from './lakehouse-assets'

export type JobAccelerationEngineMode = 'merge_tree' | 'replacing_merge_tree'
export type JobAccelerationWindowUnit = 'minute' | 'hour' | 'day' | 'month'

export interface JobAccelerationConfig {
  enabled: boolean
  targetSourceId: string
  targetCluster: string
  engineMode: JobAccelerationEngineMode
  versionField?: string
  partitionEnabled: boolean
  partitionExpression: string
  ttlDays: number
}

export interface JobAccelerationPreviewPolicy {
  label: string
  value: string
}

export interface JobAccelerationResourceRefs {
  namespace?: string
  baseName?: string
  configMapName?: string
  flinkDeploymentName?: string
  cronJobName?: string
  jobManagerPodPrefix?: string
  taskManagerPodPrefix?: string
  labelSelector?: string
}

export interface JobAccelerationArtifact {
  key: 'ck-ddl' | 'flink-sql' | 'runner-config' | 'flink-deployment'
  label: string
  language: 'sql' | 'yaml'
  content: string
  description?: string
}

export interface JobAccelerationPreview {
  enabled: boolean
  targetCluster: string
  targetDatabase: string
  targetTable: string
  syncModeLabel: string
  engineName: string
  engineLabel: string
  engineExpression: string
  engineDescription: string
  orderByLabel: string
  partitionByLabel: string
  partitionBySql: string
  ttlLabel: string
  ttlSql: string
  ddl: string
  flinkSql?: string
  runnerConfigYaml?: string
  flinkDeploymentYaml?: string
  resources?: JobAccelerationResourceRefs
  artifacts?: JobAccelerationArtifact[]
  syncPolicies: JobAccelerationPreviewPolicy[]
}

export interface JobAccelerationRun {
  id: string
  label: string
  status: string
  statusLabel: string
  statusTone: string
  finishedAt?: string
  snapshotId: string
  rowsDisplay: string
  lagDisplay: string
}

export interface JobAccelerationStatus {
  enabled: boolean
  status: string
  statusTone?: string
  statusLabel: string
  mode: string
  modeLabel: string
  targetCluster: string
  targetDatabase: string
  targetTable: string
  businessTimeField?: string
  engineStrategy: string
  engineStrategyLabel: string
  enginePreview: string
  syncMethod: string
  syncIntervalValue: number
  syncIntervalUnit: JobAccelerationWindowUnit
  initialLoadValue: number
  initialLoadUnit: JobAccelerationWindowUnit
  hotRetentionValue: number
  hotRetentionUnit: JobAccelerationWindowUnit
  partitionBy: string
  orderBy: string
  ttlExpression: string
  lastSyncAt?: string
  lastSyncDisplay: string
  lagDisplay: string
  lastSnapshotId: string
  ddlPreview: string
  recentRuns: JobAccelerationRun[]
}

export interface JobAccelerationDetail {
  jobId: string
  jobName: string
  assetId: string
  catalog: string
  database: string
  table: string
  sourceName: string
  fields: LakehouseAssetField[]
  config: JobAccelerationConfig
  recommendedConfig: JobAccelerationConfig
  preview: JobAccelerationPreview
  status?: JobAccelerationStatus
  runtime?: JobAccelerationStatus
  targetSource?: {
    id: string
    name: string
    type: string
    protocol?: string
    host?: string
    port?: number
    databaseName?: string
  }
  warnings?: string[]
  updatedAt?: string
}

export type JobAccelerationPreviewPayload = JobAccelerationConfig

export type UpdateJobAccelerationPayload = JobAccelerationConfig
