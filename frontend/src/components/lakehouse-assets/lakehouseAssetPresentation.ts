import type { LakehouseCatalogTable } from '../../api/client'
import type { JobRunStatus, JobStatus, JobType, SyncJob, SyncMode } from '../../types/domain'
import type {
  LakehouseAssetAcceleration,
  LakehouseAssetAccelerationBuild,
  LakehouseAssetAccelerationEngineStrategy,
  LakehouseAssetAccelerationMode,
  LakehouseAssetAccelerationRun,
  LakehouseAssetAccelerationVersion,
  LakehouseAssetAccelerationWindowUnit,
  LakehouseAssetCheck,
  LakehouseAssetDetail,
  LakehouseAssetField,
  LakehouseAssetQuality,
  LakehouseAssetSummary,
  LakehouseAssetTask
} from '../../types/lakehouse-assets'

export type {
  LakehouseAssetAcceleration,
  LakehouseAssetAccelerationBuild,
  LakehouseAssetAccelerationEngineStrategy,
  LakehouseAssetAccelerationMode,
  LakehouseAssetAccelerationRun,
  LakehouseAssetAccelerationVersion,
  LakehouseAssetAccelerationWindowUnit,
  LakehouseAssetCheck,
  LakehouseAssetDetail,
  LakehouseAssetField,
  LakehouseAssetQuality,
  LakehouseAssetSummary,
  LakehouseAssetTask
} from '../../types/lakehouse-assets'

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
    fields,
    acceleration: readAcceleration(readAccelerationSource(record, summary.acceleration))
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
      ],
      acceleration: buildLocalMockAcceleration('lakehouse.mysql_sync_sample.collector')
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
      ],
      acceleration: buildLocalMockAcceleration('lakehouse.mysql_sync_sample.business_group')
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
      ],
      acceleration: buildLocalMockAcceleration('lakehouse.mysql_sync_sample.aggcollector_real_isp')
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
  const fallback = buildFallbackLakehouseAssetDetail(summary)
  return {
    ...fallback,
    description: '围绕湖仓表的生产与质量状态',
    acceleration: buildLocalMockAcceleration(summary.id),
    fields: buildLocalMockFields(summary.id)
  }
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
    relatedTasks,
    acceleration: readAcceleration(readAccelerationSource(record, fallback?.acceleration))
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
  const tones = jobs.map(deriveTaskTone)
  if (tones.includes('healthy')) return 'healthy'
  if (tones.includes('observing')) return 'observing'
  if (tones.includes('error')) return 'error'
  return 'unknown'
}

function deriveTaskTone(job: SyncJob): LakehouseAssetQuality {
  if (['failed', 'offline', 'canceled'].includes(job.lastRun?.status ?? '')) return 'error'
  if (job.lastRun?.status === 'running') {
    return job.jobType === 'cdc_yaml' || job.syncMode === 'cdc' ? 'healthy' : 'observing'
  }
  if (job.lastRun?.status === 'deploying') return 'observing'
  if (job.lastRun?.status === 'success') return 'healthy'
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

function readAcceleration(value: unknown): LakehouseAssetAcceleration | null | undefined {
  if (value === null) {
    return null
  }
  if (!isRecord(value)) {
    return undefined
  }

  const status = readQuality(value.status ?? value.state, 'unknown')
  const enabled = readBoolean(value.enabled ?? value.isEnabled, inferAccelerationEnabled(String(value.status ?? value.state ?? '')))
  const enginePreview = readString(
    value.enginePreview ?? value.engine ?? value.engineExpression ?? value.modePreview ?? value.writeModePreview,
    ''
  )
  const targetDatabase = readString(value.targetDatabase ?? value.targetDb ?? value.ckDatabase ?? value.database, '')
  const targetTable = readString(value.targetTable ?? value.targetTbl ?? value.ckTable ?? value.table, '')
  const businessTimeField = readString(
    value.businessTimeField ?? value.businessTimeColumn ?? value.timeField ?? value.partitionField,
    ''
  )
  const hotRetentionValue = readNumber(
    value.hotRetentionValue ?? value.hotDataRetentionValue ?? value.ttlValue ?? value.retentionValue,
    0
  )
  const hotRetentionUnit = readWindowUnit(
    value.hotRetentionUnit ?? value.hotDataRetentionUnit ?? value.ttlUnit ?? value.retentionUnit,
    'day'
  )
  const syncIntervalValue = readNumber(value.syncIntervalValue ?? value.intervalValue ?? value.syncInterval, 0)
  const syncIntervalUnit = readWindowUnit(value.syncIntervalUnit ?? value.intervalUnit, 'minute')
  const initialLoadValue = readNumber(value.initialLoadValue ?? value.backfillValue ?? value.initLoadValue, 0)
  const initialLoadUnit = readWindowUnit(value.initialLoadUnit ?? value.backfillUnit, 'day')

  return {
    jobId: readOptionalString(value.jobId ?? value.jobID ?? value.job),
    enabled,
    status,
    statusLabel: readString(value.statusLabel ?? value.stateLabel, enabled ? '已开启' : '未开启'),
    mode: readAccelerationMode(value.mode ?? value.writeMode, 'detail'),
    modeLabel: readString(value.modeLabel ?? value.modePreview ?? value.writeModePreview, enabled ? '已配置' : '未启用'),
    targetSourceId: readString(value.targetSourceId ?? value.targetSourceID ?? value.targetSource, ''),
    targetCluster: readString(value.targetCluster ?? value.cluster ?? value.clusterName, ''),
    targetDatabase,
    targetTable,
    businessTimeField,
    engineStrategy: readEngineStrategy(value.engineStrategy ?? value.engineMode, 'auto'),
    engineStrategyLabel: readString(value.engineStrategyLabel ?? value.engineModeLabel ?? value.engineLabel, ''),
    enginePreview,
    syncMethod: readString(value.syncMethod ?? value.syncStrategy ?? value.strategy ?? value.syncMode, ''),
    syncIntervalValue,
    syncIntervalUnit,
    initialLoadValue,
    initialLoadUnit,
    hotRetentionValue,
    hotRetentionUnit,
    partitionBy: readString(value.partitionBy ?? value.partition, ''),
    orderBy: readString(value.orderBy ?? value.order, ''),
    ttlExpression: readString(value.ttlExpression ?? value.ttl ?? value.hotRetention ?? value.retentionExpression, ''),
    lastSyncAt: readOptionalString(value.lastSyncAt ?? value.latestSyncAt),
    lastSyncDisplay: readString(
      value.lastSyncDisplay ?? value.latestSyncDisplay ?? value.lastSyncLabel ?? value.frequency,
      enabled ? '未知' : '未启动'
    ),
    lagDisplay: readString(value.lagDisplay ?? value.lag, enabled ? '未知' : '未启用'),
    lastSnapshotId: readString(value.lastSnapshotId ?? value.snapshotId, enabled ? '未知' : '未启动'),
    ddlPreview: readString(value.ddlPreview ?? value.ddl ?? value.createTableSql, ''),
    recentRuns: readAccelerationSyncArray(value.recentRuns ?? value.recentSyncs ?? value.syncRecords ?? value.latestSyncRecords),
    onlineVersion: readOptionalString(value.onlineVersion ?? value.currentVersion),
    onlineDistributedTable: readOptionalString(value.onlineDistributedTable ?? value.distributedTable ?? value.onlineTable),
    onlineLocalTable: readOptionalString(value.onlineLocalTable ?? value.localTable),
    onlineSwitchedAt: readOptionalString(value.onlineSwitchedAt ?? value.lastSwitchAt),
    deploymentName: readOptionalString(value.deploymentName ?? value.flinkDeploymentName),
    previousVersion: readOptionalString(value.previousVersion),
    versions: readAccelerationVersionArray(value.versions ?? value.versionHistory),
    buildHistory: readAccelerationBuildArray(value.buildHistory ?? value.builds ?? value.buildRecords)
  }
}

function readAccelerationSource(
  record: MaybeRecord,
  fallback?: LakehouseAssetAcceleration | null
): unknown {
  if ('acceleration' in record) {
    return record.acceleration
  }
  if ('accelerationInfo' in record) {
    return record.accelerationInfo
  }
  if ('accelerationDetail' in record) {
    return record.accelerationDetail
  }
  if ('accelerationConfig' in record) {
    return record.accelerationConfig
  }
  return fallback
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

function readBoolean(value: unknown, fallback = false) {
  if (typeof value === 'boolean') {
    return value
  }
  if (typeof value === 'number') {
    return value !== 0
  }
  const text = String(value ?? '').trim().toLowerCase()
  if (!text) {
    return fallback
  }
  if (['true', '1', 'yes', 'y', 'enabled', 'on'].includes(text)) return true
  if (['false', '0', 'no', 'n', 'disabled', 'off'].includes(text)) return false
  return fallback
}

function readNumber(value: unknown, fallback: number) {
  const next = Number(value)
  if (!Number.isFinite(next)) {
    return fallback
  }
  return Math.max(0, Math.floor(next))
}

function readWindowUnit(
  value: unknown,
  fallback: LakehouseAssetAccelerationWindowUnit
): LakehouseAssetAccelerationWindowUnit {
  const text = String(value ?? '').trim().toLowerCase()
  if (['minute', 'minutes', 'min', 'm'].includes(text)) return 'minute'
  if (['hour', 'hours', 'h'].includes(text)) return 'hour'
  if (['month', 'months'].includes(text)) return 'month'
  if (['day', 'days', 'd'].includes(text)) return 'day'
  return fallback
}

function readAccelerationMode(value: unknown, fallback: LakehouseAssetAccelerationMode): LakehouseAssetAccelerationMode {
  const text = String(value ?? '').trim().toLowerCase()
  if (text === 'latest') return 'latest'
  if (text === 'detail') return 'detail'
  return fallback
}

function readEngineStrategy(
  value: unknown,
  fallback: LakehouseAssetAccelerationEngineStrategy
): LakehouseAssetAccelerationEngineStrategy {
  const text = String(value ?? '').trim().toLowerCase()
  if (text === 'append') return 'append'
  if (text === 'latest') return 'latest'
  if (text === 'auto') return 'auto'
  return fallback
}

function readQualityMaybe(value: unknown): LakehouseAssetQuality | undefined {
  const text = String(value ?? '').trim()
  if (!text) {
    return undefined
  }
  return readQuality(text)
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

function inferAccelerationEnabled(status?: string) {
  const text = String(status ?? '').trim().toLowerCase()
  if (!text) {
    return false
  }
  return !['disabled', 'off', 'closed', 'stopped'].includes(text)
}

function readAccelerationSyncArray(value: unknown): LakehouseAssetAccelerationRun[] {
  if (!Array.isArray(value)) {
    return []
  }
  return value
    .filter(isRecord)
    .map((item, index) => ({
      id: readString(item.id, `acc-sync-${index}`),
      label: readString(item.label, `同步记录 ${index + 1}`),
      statusLabel: readString(item.statusLabel ?? item.statusText ?? item.status, '未知'),
      statusTone: readQualityMaybe(item.statusTone ?? item.level ?? item.status) ?? 'unknown',
      finishedAt: readOptionalString(item.finishedAt ?? item.endTime),
      snapshotId: readString(item.snapshotId ?? item.snapshot, 'unknown'),
      rowsDisplay: readString(item.rowsDisplay ?? item.rowsSyncedDisplay ?? item.rowsWritten ?? item.rows, '未知'),
      lagDisplay: readString(item.lagDisplay ?? item.duration ?? item.delay, '未知')
    }))
}

function readAccelerationVersionArray(value: unknown): LakehouseAssetAccelerationVersion[] {
  if (!Array.isArray(value)) {
    return []
  }
  return value
    .filter(isRecord)
    .map((item, index) => ({
      id: readString(item.id, `acc-version-${index}`),
      label: readString(item.label, `版本 ${index + 1}`),
      statusLabel: readString(item.statusLabel ?? item.status, '未知'),
      statusTone: readQualityMaybe(item.statusTone ?? item.level ?? item.status) ?? 'unknown',
      snapshotId: readString(item.snapshotId ?? item.snapshot, 'unknown'),
      switchedAt: readOptionalString(item.switchedAt ?? item.finishedAt ?? item.updatedAt),
      distributedTable: readString(item.distributedTable ?? item.onlineTable ?? item.table, '-'),
      localTable: readString(item.localTable ?? item.tableLocal ?? item.local, '-'),
      deploymentName: readOptionalString(item.deploymentName ?? item.flinkDeploymentName)
    }))
}

function readAccelerationBuildArray(value: unknown): LakehouseAssetAccelerationBuild[] {
  if (!Array.isArray(value)) {
    return []
  }
  return value
    .filter(isRecord)
    .map((item, index) => ({
      id: readString(item.id, `acc-build-${index}`),
      label: readString(item.label, `构建 ${index + 1}`),
      statusLabel: readString(item.statusLabel ?? item.status, '未知'),
      statusTone: readQualityMaybe(item.statusTone ?? item.level ?? item.status) ?? 'unknown',
      snapshotId: readString(item.snapshotId ?? item.snapshot, 'unknown'),
      rowsDisplay: readString(item.rowsDisplay ?? item.rows ?? item.rowsSyncedDisplay, '未知'),
      startedAt: readOptionalString(item.startedAt),
      finishedAt: readOptionalString(item.finishedAt ?? item.endedAt),
      versionId: readOptionalString(item.versionId ?? item.version),
      message: readOptionalString(item.message ?? item.summary)
    }))
}

function buildLocalMockAcceleration(id: string): LakehouseAssetAcceleration | undefined {
  if (id === 'lakehouse.mysql_sync_sample.collector') {
    return {
      jobId: 'job-collector-cdc',
      enabled: true,
      status: 'healthy',
      statusLabel: '已开启',
      mode: 'latest',
      modeLabel: '最新态加速',
      targetSourceId: 'source-growth-clickhouse',
      targetCluster: 'ck-hot-cluster',
      targetDatabase: 'mysql_sync_sample',
      targetTable: 'collector',
      businessTimeField: 'timestmp',
      engineStrategy: 'auto',
      engineStrategyLabel: '主键合并',
      enginePreview: 'ReplicatedReplacingMergeTree(_version, _is_deleted)',
      syncMethod: 'Iceberg snapshot 增量感知',
      syncIntervalValue: 5,
      syncIntervalUnit: 'minute',
      initialLoadValue: 30,
      initialLoadUnit: 'day',
      hotRetentionValue: 30,
      hotRetentionUnit: 'day',
      partitionBy: 'toYYYYMM(dt)',
      orderBy: '(server, timestmp)',
      ttlExpression: 'dt + INTERVAL 30 DAY',
      lastSyncAt: new Date(Date.now() - 2 * 60 * 1000).toISOString(),
      lastSyncDisplay: '2 分钟前',
      lagDisplay: '2 分钟',
      lastSnapshotId: '9003991755415082745',
      onlineVersion: 'v20260703_014500',
      onlineDistributedTable: 'mysql_sync_sample.collector',
      onlineLocalTable: 'mysql_sync_sample.collector_local',
      onlineSwitchedAt: new Date(Date.now() - 2 * 60 * 1000).toISOString(),
      deploymentName: 'accel-mysql-sync-sample-collector',
      previousVersion: 'v20260703_010000',
      ddlPreview: [
        'CREATE TABLE mysql_sync_sample.collector',
        '(',
        '  server String,',
        '  timestmp DateTime64(3),',
        '  netsentspeed Float64,',
        '  netrecvspeed Float64,',
        '  dt Date,',
        '  _version UInt64,',
        '  _is_deleted UInt8 DEFAULT 0,',
        '  _snapshot_id UInt64,',
        '  _synced_at DateTime DEFAULT now()',
        ')',
        'ENGINE = ReplicatedReplacingMergeTree(_version, _is_deleted)',
        'PARTITION BY toYYYYMM(dt)',
        'ORDER BY (server, timestmp)',
        'TTL dt + INTERVAL 30 DAY;'
      ].join('\n'),
      recentRuns: [
        {
          id: 'collector-sync-20260630-0845',
          label: '最近一次同步',
          statusLabel: '同步中',
          statusTone: 'observing',
          finishedAt: new Date(Date.now() - 2 * 60 * 1000).toISOString(),
          snapshotId: '9003991755415082745',
          rowsDisplay: '38.2万',
          lagDisplay: '2 分钟'
        },
        {
          id: 'collector-sync-20260630-0830',
          label: '历史回填',
          statusLabel: '成功',
          statusTone: 'healthy',
          finishedAt: new Date(Date.now() - 16 * 60 * 1000).toISOString(),
          snapshotId: '9003991755415082712',
          rowsDisplay: '124.6万',
          lagDisplay: '15 分钟'
        }
      ],
      versions: [
        {
          id: 'collector-version-online',
          label: 'v20260703_014500',
          statusLabel: '在线',
          statusTone: 'healthy',
          snapshotId: '9003991755415082745',
          switchedAt: new Date(Date.now() - 2 * 60 * 1000).toISOString(),
          distributedTable: 'mysql_sync_sample.collector',
          localTable: 'mysql_sync_sample.collector_local',
          deploymentName: 'accel-mysql-sync-sample-collector'
        },
        {
          id: 'collector-version-prev',
          label: 'v20260703_010000',
          statusLabel: '可回滚',
          statusTone: 'observing',
          snapshotId: '9003991755415082712',
          switchedAt: new Date(Date.now() - 36 * 60 * 1000).toISOString(),
          distributedTable: 'mysql_sync_sample.collector_prev',
          localTable: 'mysql_sync_sample.collector_prev_local'
        }
      ],
      buildHistory: [
        {
          id: 'collector-build-online',
          label: '构建 v20260703_014500',
          statusLabel: '已切换',
          statusTone: 'healthy',
          snapshotId: '9003991755415082745',
          rowsDisplay: '38.2万',
          startedAt: new Date(Date.now() - 4 * 60 * 1000).toISOString(),
          finishedAt: new Date(Date.now() - 2 * 60 * 1000).toISOString(),
          versionId: 'v20260703_014500',
          message: '校验通过，已切换在线分布式表'
        },
        {
          id: 'collector-build-prev',
          label: '构建 v20260703_010000',
          statusLabel: '已保留',
          statusTone: 'observing',
          snapshotId: '9003991755415082712',
          rowsDisplay: '124.6万',
          startedAt: new Date(Date.now() - 40 * 60 * 1000).toISOString(),
          finishedAt: new Date(Date.now() - 36 * 60 * 1000).toISOString(),
          versionId: 'v20260703_010000',
          message: '保留上一版本用于快速回滚'
        }
      ]
    }
  }

  if (id === 'lakehouse.mysql_sync_sample.aggcollector_real_isp') {
    return {
      jobId: 'job-aggcollector-real-isp',
      enabled: true,
      status: 'healthy',
      statusLabel: '已开启',
      mode: 'detail',
      modeLabel: '明细加速',
      targetSourceId: 'source-growth-clickhouse',
      targetCluster: 'ck-hot-cluster',
      targetDatabase: 'mysql_sync_sample',
      targetTable: 'aggcollector_real_isp',
      businessTimeField: 'timestmp',
      engineStrategy: 'append',
      engineStrategyLabel: '明细追加',
      enginePreview: 'ReplicatedMergeTree',
      syncMethod: 'Iceberg snapshot 增量感知',
      syncIntervalValue: 15,
      syncIntervalUnit: 'minute',
      initialLoadValue: 7,
      initialLoadUnit: 'day',
      hotRetentionValue: 30,
      hotRetentionUnit: 'day',
      partitionBy: 'toYYYYMM(timestmp)',
      orderBy: '(business, carrier, timestmp)',
      ttlExpression: 'timestmp + INTERVAL 30 DAY',
      lastSyncAt: new Date(Date.now() - 9 * 60 * 1000).toISOString(),
      lastSyncDisplay: '9 分钟前',
      lagDisplay: '9 分钟',
      lastSnapshotId: '9003991755415082621',
      onlineVersion: 'v20260703_013000',
      onlineDistributedTable: 'mysql_sync_sample.aggcollector_real_isp',
      onlineLocalTable: 'mysql_sync_sample.aggcollector_real_isp_local',
      onlineSwitchedAt: new Date(Date.now() - 9 * 60 * 1000).toISOString(),
      deploymentName: 'accel-mysql-sync-sample-aggcollector-real-isp',
      previousVersion: 'v20260703_000500',
      ddlPreview: [
        'CREATE TABLE mysql_sync_sample.aggcollector_real_isp',
        '(',
        '  business Int64,',
        '  carrier String,',
        '  timestmp DateTime64(3),',
        '  netsentspeed Float64,',
        '  netrecvspeed Float64,',
        '  _snapshot_id UInt64,',
        '  _synced_at DateTime DEFAULT now()',
        ')',
        'ENGINE = ReplicatedMergeTree',
        'PARTITION BY toYYYYMM(timestmp)',
        'ORDER BY (business, carrier, timestmp)',
        'TTL timestmp + INTERVAL 30 DAY;'
      ].join('\n'),
      recentRuns: [
        {
          id: 'aggcollector-real-isp-sync-1',
          label: '最近一次同步',
          statusLabel: '成功',
          statusTone: 'healthy',
          finishedAt: new Date(Date.now() - 9 * 60 * 1000).toISOString(),
          snapshotId: '9003991755415082621',
          rowsDisplay: '76.3万',
          lagDisplay: '9 分钟'
        }
      ],
      versions: [
        {
          id: 'aggcollector-version-online',
          label: 'v20260703_013000',
          statusLabel: '在线',
          statusTone: 'healthy',
          snapshotId: '9003991755415082621',
          switchedAt: new Date(Date.now() - 9 * 60 * 1000).toISOString(),
          distributedTable: 'mysql_sync_sample.aggcollector_real_isp',
          localTable: 'mysql_sync_sample.aggcollector_real_isp_local',
          deploymentName: 'accel-mysql-sync-sample-aggcollector-real-isp'
        },
        {
          id: 'aggcollector-version-prev',
          label: 'v20260703_000500',
          statusLabel: '可回滚',
          statusTone: 'observing',
          snapshotId: '9003991755415082508',
          switchedAt: new Date(Date.now() - 3 * 60 * 60 * 1000).toISOString(),
          distributedTable: 'mysql_sync_sample.aggcollector_real_isp_prev',
          localTable: 'mysql_sync_sample.aggcollector_real_isp_prev_local'
        }
      ],
      buildHistory: [
        {
          id: 'aggcollector-build-online',
          label: '构建 v20260703_013000',
          statusLabel: '已切换',
          statusTone: 'healthy',
          snapshotId: '9003991755415082621',
          rowsDisplay: '76.3万',
          startedAt: new Date(Date.now() - 12 * 60 * 1000).toISOString(),
          finishedAt: new Date(Date.now() - 9 * 60 * 1000).toISOString(),
          versionId: 'v20260703_013000',
          message: '构建完成后切换到在线版本'
        }
      ]
    }
  }

  if (id === 'lakehouse.mysql_sync_sample.business_group') {
    return {
      enabled: false,
      status: 'unknown',
      statusLabel: '未开启',
      mode: 'detail',
      modeLabel: '明细加速',
      targetSourceId: 'source-growth-clickhouse',
      targetCluster: 'ck-hot-cluster',
      targetDatabase: 'mysql_sync_sample',
      targetTable: 'business_group',
      businessTimeField: 'updated_at',
      engineStrategy: 'auto',
      engineStrategyLabel: '明细追加',
      enginePreview: 'ReplicatedMergeTree',
      syncMethod: 'Iceberg snapshot 增量感知',
      syncIntervalValue: 30,
      syncIntervalUnit: 'minute',
      initialLoadValue: 90,
      initialLoadUnit: 'day',
      hotRetentionValue: 90,
      hotRetentionUnit: 'day',
      partitionBy: 'toYYYYMM(updated_at)',
      orderBy: '(id, updated_at)',
      ttlExpression: 'updated_at + INTERVAL 90 DAY',
      lastSyncDisplay: '未启动',
      lagDisplay: '未启用',
      lastSnapshotId: '未启动',
      ddlPreview: [
        'CREATE TABLE mysql_sync_sample.business_group',
        '(',
        '  id Int64,',
        '  group_name String,',
        '  updated_at DateTime64(3),',
        '  _snapshot_id UInt64,',
        '  _synced_at DateTime DEFAULT now()',
        ')',
        'ENGINE = ReplicatedMergeTree',
        'PARTITION BY toYYYYMM(updated_at)',
        'ORDER BY (id, updated_at)',
        'TTL updated_at + INTERVAL 90 DAY;'
      ].join('\n'),
      recentRuns: []
    }
  }

  return undefined
}

function buildLocalMockFields(id: string): LakehouseAssetField[] {
  if (id === 'lakehouse.mysql_sync_sample.collector') {
    return [
      { name: 'server', type: 'string', isPrimaryKey: true },
      { name: 'timestmp', type: 'timestamp' },
      { name: 'netsentspeed', type: 'double' },
      { name: 'netrecvspeed', type: 'double' },
      { name: 'dt', type: 'date', isPartitionKey: true }
    ]
  }

  if (id === 'lakehouse.mysql_sync_sample.aggcollector_real_isp') {
    return [
      { name: 'business', type: 'bigint', isPrimaryKey: true },
      { name: 'carrier', type: 'string', isPrimaryKey: true },
      { name: 'timestmp', type: 'timestamp' },
      { name: 'netsentspeed', type: 'double' },
      { name: 'netrecvspeed', type: 'double' }
    ]
  }

  if (id === 'lakehouse.mysql_sync_sample.business_group') {
    return [
      { name: 'id', type: 'bigint', isPrimaryKey: true },
      { name: 'group_name', type: 'string' },
      { name: 'updated_at', type: 'timestamp' }
    ]
  }

  return [
    { name: 'id', type: 'bigint', isPrimaryKey: true },
    { name: 'name', type: 'varchar(50)' },
    { name: 'updated_at', type: 'timestamp' },
    { name: 'dt', type: 'date', isPartitionKey: true }
  ]
}

function cryptoSafeId() {
  return `task-${Math.random().toString(36).slice(2, 10)}`
}
