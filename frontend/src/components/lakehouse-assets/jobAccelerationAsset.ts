import type { SyncJob } from '../../types/domain'
import type { JobAccelerationDetail } from '../../types/job-acceleration'
import type { LakehouseAssetDetail, LakehouseAssetSummary } from './lakehouseAssetPresentation'
import {
  buildFallbackLakehouseAssetDetail,
  buildLocalMockLakehouseAssetDetail,
  buildLocalMockLakehouseAssets
} from './lakehouseAssetPresentation'

type JobTargetRef = Pick<
  SyncJob,
  'id' | 'name' | 'status' | 'updatedAt' | 'targetCatalog' | 'targetDatabase' | 'targetTable' | 'syncMode' | 'jobType'
>

export function findLakehouseAssetSummaryForJob(
  assets: LakehouseAssetSummary[],
  job: JobTargetRef
): LakehouseAssetSummary | null {
  const byPath = assets.find((asset) => matchesAssetTarget(asset, job))
  if (byPath) {
    return byPath
  }
  return assets.find((asset) => asset.relatedTasks.some((task) => task.id === job.id)) ?? null
}

export function resolveLocalMockJobAccelerationAsset(job: JobTargetRef): LakehouseAssetDetail {
  const summary = findLakehouseAssetSummaryForJob(buildLocalMockLakehouseAssets(), job)
  if (summary) {
    return buildLocalMockLakehouseAssetDetail(summary.id) ?? buildFallbackLakehouseAssetDetail(summary)
  }
  return buildFallbackJobAccelerationAsset(job)
}

export function buildFallbackJobAccelerationAsset(job: JobTargetRef): LakehouseAssetDetail {
  const path = `${job.targetDatabase}.${job.targetTable}`
  return {
    id: `${job.targetCatalog || 'lakehouse'}.${job.targetDatabase}.${job.targetTable}`,
    catalog: job.targetCatalog || 'lakehouse',
    database: job.targetDatabase,
    table: job.targetTable,
    path,
    sourceName: job.name,
    sourceModeLabel: job.jobType === 'cdc_yaml' ? 'CDC YAML 入湖' : job.syncMode === 'incremental' ? '增量同步' : job.syncMode === 'cdc' ? 'CDC 同步' : '批量入湖',
    latestWriteAt: job.updatedAt,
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
        modeLabel: job.jobType === 'cdc_yaml' ? 'CDC YAML 入湖' : job.syncMode === 'incremental' ? '增量同步' : job.syncMode === 'cdc' ? 'CDC 同步' : '批量入湖',
        statusLabel: job.status,
        statusTone: 'unknown',
        updatedAt: job.updatedAt
      }
    ],
    owner: '数据平台',
    domain: job.targetDatabase,
    description: '用于任务加速配置的兜底资产视图。',
    checks: [],
    fields: [
      { name: 'id', type: 'bigint', isPrimaryKey: true },
      { name: 'updated_at', type: 'timestamp' }
    ],
    acceleration: null
  }
}

export function buildAssetDetailFromJobAcceleration(detail: JobAccelerationDetail): LakehouseAssetDetail {
  const path = `${detail.database}.${detail.table}`
  return {
    id: detail.assetId || `${detail.catalog}.${detail.database}.${detail.table}`,
    catalog: detail.catalog || 'lakehouse',
    database: detail.database,
    table: detail.table,
    path,
    sourceName: detail.sourceName || detail.jobName,
    sourceModeLabel: '数据加速',
    latestWriteAt: detail.updatedAt,
    latestWriteDisplay: detail.status?.lastSyncDisplay || '待回传',
    rowCountDisplay: '未知',
    sizeDisplay: '未知',
    partitionKeys: [],
    partitionDisplay: '未配置',
    quality: detail.status?.statusTone as LakehouseAssetDetail['quality'] ?? 'unknown',
    qualityLabel: detail.status?.statusLabel || '未知',
    relatedTasks: detail.jobId ? [{
      id: detail.jobId,
      name: detail.jobName,
      modeLabel: '数据加速',
      statusLabel: detail.status?.statusLabel || '待回传',
      statusTone: (detail.status?.statusTone as LakehouseAssetDetail['relatedTasks'][number]['statusTone']) ?? 'unknown',
      updatedAt: detail.updatedAt
    }] : [],
    owner: '数据平台',
    domain: detail.database,
    description: '用于数据加速任务配置的资产视图。',
    checks: [],
    fields: detail.fields.map((field) => ({
      name: field.name,
      type: field.type,
      isPrimaryKey: field.isPrimaryKey
    })),
    acceleration: null
  }
}

function matchesAssetTarget(asset: LakehouseAssetSummary, job: JobTargetRef) {
  return normalizeName(asset.database) === normalizeName(job.targetDatabase) &&
    normalizeName(asset.table) === normalizeName(job.targetTable)
}

function normalizeName(value?: string | null) {
  return String(value ?? '')
    .trim()
    .toLowerCase()
}
