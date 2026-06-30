import type { LakehouseCatalogTable } from '../../api/client'
import type { JobRunStatus, JobStatus, JobType, SyncJob, SyncMode } from '../../types/domain'

export type LakehouseAssetQuality = 'healthy' | 'observing' | 'error' | 'unknown'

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
}

export interface LakehouseAssetDetail extends LakehouseAssetSummary {
  owner: string
  domain: string
  description: string
  checks: LakehouseAssetCheck[]
  fields: LakehouseAssetField[]
}

type MaybeRecord = Record<string, unknown>

export function buildLakehouseAssetSummaries(
  tables: LakehouseCatalogTable[],
  jobs: SyncJob[]
): LakehouseAssetSummary[] {
  return tables
    .map((table) => {
      const relatedJobs = jobs
        .filter((job) => matchTarget(job, table))
        .sort((left, right) => newestTimestamp(right).localeCompare(newestTimestamp(left)))

      const relatedTasks = relatedJobs.map(toRelatedTask)
      const sourceTask = relatedTasks[0]
      const quality = deriveQuality(relatedJobs)
      const latestWriteAt = relatedJobs
        .map((job) => newestTimestamp(job))
        .find((value) => value)

      return {
        id: `${table.catalog}.${table.database}.${table.table}`,
        catalog: table.catalog,
        database: table.database,
        table: table.table,
        path: `${table.database}.${table.table}`,
        sourceName: sourceTask?.name ?? '未关联任务',
        sourceModeLabel: sourceTask?.modeLabel ?? '待补充',
        latestWriteAt,
        latestWriteDisplay: formatRelativeTime(latestWriteAt),
        rowCountDisplay: '未知',
        sizeDisplay: '未知',
        partitionKeys: [],
        partitionDisplay: '未配置',
        quality,
        qualityLabel: qualityLabel(quality),
        relatedTasks
      } satisfies LakehouseAssetSummary
    })
    .sort((left, right) => left.path.localeCompare(right.path))
}

export function buildFallbackLakehouseAssetDetail(summary: LakehouseAssetSummary): LakehouseAssetDetail {
  return {
    ...summary,
    owner: '数据平台',
    domain: summary.database,
    description: '围绕湖仓表的生产状态、来源任务和基础质量信息。',
    checks: [
      {
        key: 'task-status',
        label: '任务状态',
        value: summary.qualityLabel,
        level: summary.quality,
        updatedAt: summary.latestWriteDisplay
      },
      {
        key: 'latest-write',
        label: '写入新鲜度',
        value: summary.latestWriteDisplay,
        level: summary.quality === 'error' ? 'observing' : 'healthy',
        updatedAt: summary.latestWriteDisplay
      },
      {
        key: 'partition',
        label: '分区配置',
        value: summary.partitionDisplay,
        level: summary.partitionDisplay === '未配置' ? 'observing' : 'healthy',
        updatedAt: summary.latestWriteDisplay
      }
    ],
    fields: []
  }
}

export function normalizeLakehouseAssetSummaries(input: unknown): LakehouseAssetSummary[] {
  const rawItems = Array.isArray(input)
    ? input
    : isRecord(input) && Array.isArray(input.items)
      ? input.items
      : []
  return rawItems.map((item) => normalizeLakehouseAssetSummary(item)).sort((left, right) => left.path.localeCompare(right.path))
}

export function normalizeLakehouseAssetDetail(
  input: unknown,
  fallback?: LakehouseAssetSummary
): LakehouseAssetDetail {
  const summary = normalizeLakehouseAssetSummary(input, fallback)
  const record = isRecord(input) ? input : {}
  const fields = markPartitionFields(readFieldArray(record.fields ?? record.columns), summary.partitionKeys ?? [])
  const checks = readCheckArray(record.checks ?? record.qualityChecks)

  return {
    ...buildFallbackLakehouseAssetDetail(summary),
    owner: readString(record.owner, fallback ? '数据平台' : '数据平台'),
    domain: readString(record.domain, summary.database),
    description: readString(record.description, '围绕湖仓表的生产状态、来源任务和基础质量信息。'),
    checks: checks.length ? checks : buildFallbackLakehouseAssetDetail(summary).checks,
    fields
  }
}

export function buildLocalMockLakehouseAssets(): LakehouseAssetSummary[] {
  return [
    {
      id: 'lakehouse.mysql_sync_sample.collector',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'collector',
      path: 'mysql_sync_sample.collector',
      sourceName: 'ods-mysql-sample-sync-collector-cdc',
      sourceModeLabel: 'CDC YAML 入湖',
      latestWriteAt: new Date(Date.now() - 2 * 60 * 1000).toISOString(),
      latestWriteDisplay: '刚刚',
      rowCountDisplay: '8.14亿',
      sizeDisplay: '26.0 GB',
      partitionKeys: ['dt'],
      partitionDisplay: 'dt',
      quality: 'observing',
      qualityLabel: '观察中',
      relatedTasks: [
        {
          id: 'job-collector-cdc',
          name: 'ods-mysql-sample-sync-collector-cdc',
          modeLabel: 'CDC YAML 入湖',
          statusLabel: 'published',
          statusTone: 'healthy',
          updatedAt: new Date(Date.now() - 2 * 60 * 1000).toISOString()
        }
      ]
    },
    {
      id: 'lakehouse.mysql_sync_sample.business_group',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'business_group',
      path: 'mysql_sync_sample.business_group',
      sourceName: 'mysql-sample-sync-business_group',
      sourceModeLabel: '批量入湖',
      latestWriteAt: new Date(Date.now() - 8 * 60 * 1000).toISOString(),
      latestWriteDisplay: '8分钟前',
      rowCountDisplay: '未知',
      sizeDisplay: '未知',
      partitionKeys: [],
      partitionDisplay: '未配置',
      quality: 'healthy',
      qualityLabel: '正常',
      relatedTasks: [
        {
          id: 'job-business-group',
          name: 'mysql-sample-sync-business_group',
          modeLabel: '批量入湖',
          statusLabel: 'published',
          statusTone: 'healthy',
          updatedAt: new Date(Date.now() - 8 * 60 * 1000).toISOString()
        }
      ]
    },
    {
      id: 'lakehouse.mysql_sync_sample.aggcollector_real_isp',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'aggcollector_real_isp',
      path: 'mysql_sync_sample.aggcollector_real_isp',
      sourceName: 'ods-mysql-sample-sync-aggcollector_real_isp-cdc',
      sourceModeLabel: 'CDC YAML 入湖',
      latestWriteAt: new Date(Date.now() - 5 * 60 * 1000).toISOString(),
      latestWriteDisplay: '5分钟前',
      rowCountDisplay: '5506万',
      sizeDisplay: '917 MB',
      partitionKeys: [],
      partitionDisplay: '未分区',
      quality: 'observing',
      qualityLabel: '观察中',
      relatedTasks: [
        {
          id: 'job-aggcollector-real-isp',
          name: 'ods-mysql-sample-sync-aggcollector_real_isp-cdc',
          modeLabel: 'CDC YAML 入湖',
          statusLabel: 'running',
          statusTone: 'observing',
          updatedAt: new Date(Date.now() - 5 * 60 * 1000).toISOString()
        }
      ]
    },
    {
      id: 'lakehouse.default_database.collector',
      catalog: 'lakehouse',
      database: 'default_database',
      table: 'collector',
      path: 'default_database.collector',
      sourceName: '测试触发',
      sourceModeLabel: '批量入湖',
      latestWriteAt: new Date(Date.now() - 8 * 60 * 60 * 1000).toISOString(),
      latestWriteDisplay: '8小时前',
      rowCountDisplay: '未知',
      sizeDisplay: '未知',
      partitionKeys: [],
      partitionDisplay: '未配置',
      quality: 'error',
      qualityLabel: '异常',
      relatedTasks: [
        {
          id: 'job-default-collector',
          name: '测试触发',
          modeLabel: '批量入湖',
          statusLabel: 'failed',
          statusTone: 'error',
          updatedAt: new Date(Date.now() - 8 * 60 * 60 * 1000).toISOString()
        }
      ]
    }
  ]
}

export function buildLocalMockLakehouseAssetDetail(id: string): LakehouseAssetDetail | null {
  const summary = buildLocalMockLakehouseAssets().find((item) => item.id === id)
  if (!summary) {
    return null
  }
  return normalizeLakehouseAssetDetail(
    {
      ...summary,
      owner: '数据平台',
      domain: summary.database,
      description: '围绕湖仓表的生产与质量状态',
      fields: [
        { name: 'id', type: 'bigint', isPrimaryKey: true },
        { name: 'name', type: 'varchar(50)' },
        { name: 'updated_at', type: 'timestamp' },
        { name: 'dt', type: 'string', isPartitionKey: true }
      ]
    },
    summary
  )
}

export function qualityLabel(value: LakehouseAssetQuality) {
  if (value === 'healthy') return '正常'
  if (value === 'observing') return '观察中'
  if (value === 'error') return '异常'
  return '未知'
}

export function qualityColor(value: LakehouseAssetQuality) {
  if (value === 'healthy') return 'green'
  if (value === 'observing') return 'gold'
  if (value === 'error') return 'red'
  return 'default'
}

export function formatRelativeTime(value?: string) {
  if (!value) {
    return '未知'
  }
  const target = new Date(value).getTime()
  if (Number.isNaN(target)) {
    return value
  }
  const delta = Date.now() - target
  if (delta < 60 * 1000) return '刚刚'
  if (delta < 60 * 60 * 1000) return `${Math.max(1, Math.floor(delta / (60 * 1000)))}分钟前`
  if (delta < 24 * 60 * 60 * 1000) return `${Math.max(1, Math.floor(delta / (60 * 60 * 1000)))}小时前`
  return `${Math.max(1, Math.floor(delta / (24 * 60 * 60 * 1000)))}天前`
}

function normalizeLakehouseAssetSummary(input: unknown, fallback?: LakehouseAssetSummary): LakehouseAssetSummary {
  const record = isRecord(input) ? input : {}
  const catalog = readString(record.catalog, fallback?.catalog ?? 'lakehouse')
  const database = readString(record.database ?? record.databaseName, fallback?.database ?? 'unknown')
  const table = readString(record.table ?? record.tableName, fallback?.table ?? 'unknown')
  const path = readString(record.path ?? record.tablePath, fallback?.path ?? `${database}.${table}`)
  const latestWriteAt = readOptionalString(record.latestWriteAt ?? record.latestWriteTime, fallback?.latestWriteAt)
  const latestWriteDisplay =
    readOptionalString(record.latestWriteDisplay ?? record.latestWriteLabel) ?? formatRelativeTime(latestWriteAt)
  const relatedTasks = readTaskArray(record.relatedTasks ?? record.tasks, fallback?.relatedTasks ?? [])
  const quality = readQuality(record.quality ?? record.status, fallback?.quality ?? 'unknown')
  const partitionKeys = readStringArray(record.partitionKeys ?? record.partitions, fallback?.partitionKeys ?? [])
  const normalizedPartitionKeys = partitionKeys.length
    ? partitionKeys
    : inferPartitionKeysFromDisplay(
        readString(record.partitionDisplay ?? record.partition ?? record.partitionKey, fallback?.partitionDisplay ?? '未配置')
      )

  return {
    id: readString(record.id, fallback?.id ?? `${catalog}.${database}.${table}`),
    catalog,
    database,
    table,
    path,
    sourceName: readString(
      record.sourceName ?? record.sourceJobName ?? record.sourceTaskName,
      fallback?.sourceName ?? relatedTasks[0]?.name ?? '未关联任务'
    ),
    sourceModeLabel: readString(
      record.sourceModeLabel ?? record.sourceMode ?? record.jobModeLabel,
      fallback?.sourceModeLabel ?? relatedTasks[0]?.modeLabel ?? '待补充'
    ),
    latestWriteAt,
    latestWriteDisplay,
    rowCountDisplay: readString(record.rowCountDisplay ?? record.rowCount ?? record.rows, fallback?.rowCountDisplay ?? '未知'),
    sizeDisplay: readString(record.sizeDisplay ?? record.size, fallback?.sizeDisplay ?? '未知'),
    partitionKeys: normalizedPartitionKeys,
    partitionDisplay: readString(
      record.partitionDisplay ?? record.partition ?? record.partitionKey,
      fallback?.partitionDisplay ?? '未配置'
    ),
    quality,
    qualityLabel: readString(record.qualityLabel ?? record.statusLabel, fallback?.qualityLabel ?? qualityLabel(quality)),
    relatedTasks
  }
}

function matchTarget(job: SyncJob, table: LakehouseCatalogTable) {
  return (
    normalize(job.targetCatalog || 'lakehouse') === normalize(table.catalog) &&
    normalize(job.targetDatabase) === normalize(table.database) &&
    normalize(job.targetTable) === normalize(table.table)
  )
}

function normalize(value?: string) {
  return (value ?? '').trim().toLowerCase()
}

function toRelatedTask(job: SyncJob): LakehouseAssetTask {
  const tone = deriveTaskTone(job)
  return {
    id: job.id,
    name: job.name,
    modeLabel: jobModeLabel(job.jobType, job.syncMode),
    statusLabel: taskStatusLabel(job.status, job.lastRun?.status),
    statusTone: tone,
    updatedAt: newestTimestamp(job)
  }
}

function deriveQuality(jobs: SyncJob[]): LakehouseAssetQuality {
  if (!jobs.length) return 'unknown'
  if (jobs.some((job) => ['failed', 'offline', 'canceled'].includes(job.lastRun?.status ?? ''))) return 'error'
  if (jobs.some((job) => ['running', 'deploying'].includes(job.lastRun?.status ?? ''))) return 'observing'
  if (jobs.some((job) => job.status === 'paused')) return 'observing'
  if (jobs.some((job) => job.status === 'published')) return 'healthy'
  return 'unknown'
}

function deriveTaskTone(job: SyncJob): LakehouseAssetQuality {
  if (['failed', 'offline', 'canceled'].includes(job.lastRun?.status ?? '')) return 'error'
  if (['running', 'deploying'].includes(job.lastRun?.status ?? '')) return 'observing'
  if (job.status === 'published') return 'healthy'
  if (job.status === 'paused') return 'observing'
  return 'unknown'
}

function newestTimestamp(job: SyncJob) {
  return job.lastRun?.finishedAt || job.lastRun?.startedAt || job.lastRun?.triggeredAt || job.updatedAt || ''
}

function jobModeLabel(jobType?: JobType, syncMode?: SyncMode) {
  if (jobType === 'cdc_yaml' || syncMode === 'cdc') return 'CDC YAML 入湖'
  return '批量入湖'
}

function taskStatusLabel(status: JobStatus, runStatus?: JobRunStatus) {
  if (runStatus) {
    return runStatus
  }
  return status
}

function readTaskArray(value: unknown, fallback: LakehouseAssetTask[] = []): LakehouseAssetTask[] {
  if (!Array.isArray(value)) {
    return fallback
  }
  return value
    .filter(isRecord)
    .map((item) => ({
      id: readString(item.id, readString(item.jobId, cryptoSafeId())),
      name: readString(item.name, readString(item.jobName, '未命名任务')),
      modeLabel: readString(item.modeLabel ?? item.mode, '批量入湖'),
      statusLabel: readString(item.statusLabel ?? item.status, 'unknown'),
      statusTone: readQuality(item.statusTone ?? item.level ?? item.status, 'unknown'),
      updatedAt: readOptionalString(item.updatedAt)
    }))
}

function readFieldArray(value: unknown): LakehouseAssetField[] {
  if (!Array.isArray(value)) {
    return []
  }
  return value
    .filter(isRecord)
    .map((item) => ({
      name: readString(item.name, 'unknown'),
      type: readString(item.type ?? item.dataType, 'unknown'),
      isPrimaryKey: Boolean(item.isPrimaryKey ?? item.primaryKey),
      isPartitionKey: Boolean(item.isPartitionKey ?? item.partitionKey)
    }))
}

function markPartitionFields(fields: LakehouseAssetField[], partitionKeys: string[]) {
  if (!partitionKeys.length) {
    return fields
  }
  const partitionSet = new Set(partitionKeys.map((item) => item.trim().toLowerCase()).filter(Boolean))
  return fields.map((field) => ({
    ...field,
    isPartitionKey: field.isPartitionKey || partitionSet.has(field.name.trim().toLowerCase())
  }))
}

function readCheckArray(value: unknown): LakehouseAssetCheck[] {
  if (!Array.isArray(value)) {
    return []
  }
  return value
    .filter(isRecord)
    .map((item, index) => ({
      key: readString(item.key, `check-${index}`),
      label: readString(item.label, '检查项'),
      value: readString(item.value, '未知'),
      level: readQuality(item.level ?? item.status, 'unknown'),
      updatedAt: readOptionalString(item.updatedAt)
    }))
}

function readQuality(value: unknown, fallback: LakehouseAssetQuality = 'unknown'): LakehouseAssetQuality {
  const text = String(value ?? '').trim().toLowerCase()
  if (['healthy', 'success', 'normal', 'published', 'green'].includes(text)) return 'healthy'
  if (['observing', 'running', 'warning', 'gold', 'paused'].includes(text)) return 'observing'
  if (['error', 'failed', 'red', 'offline'].includes(text)) return 'error'
  return fallback
}

function isRecord(value: unknown): value is MaybeRecord {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function readString(value: unknown, fallback: string) {
  const text = typeof value === 'string' ? value.trim() : value == null ? '' : String(value).trim()
  return text || fallback
}

function readOptionalString(value: unknown, fallback?: string) {
  const text = typeof value === 'string' ? value.trim() : value == null ? '' : String(value).trim()
  return text || fallback
}

function readStringArray(value: unknown, fallback: string[] = []) {
  if (!Array.isArray(value)) {
    return [...fallback]
  }
  return value
    .map((item) => String(item ?? '').trim())
    .filter(Boolean)
}

function inferPartitionKeysFromDisplay(value: string) {
  const text = value.trim()
  if (!text || ['未配置', '未分区', 'unknown', '未知'].includes(text)) {
    return []
  }
  return text
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

function cryptoSafeId() {
  return `task-${Math.random().toString(36).slice(2, 10)}`
}
