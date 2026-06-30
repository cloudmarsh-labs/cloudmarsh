import type { JobRunStatus, JobStatus, JobType, SyncJob, SyncMode } from '../types/domain'
import type {
  LakehouseAssetDetail,
  LakehouseAssetListQuery,
  LakehouseAssetQuality,
  LakehouseAssetSummary,
  LakehouseAssetTableRef,
  LakehouseAssetTask
} from '../types/lakehouse-assets'

const LOCAL_MOCK_LAKEHOUSE_ASSETS: LakehouseAssetDetail[] = [
  {
    id: 'lakehouse.mysql_sync_sample.collector',
    catalog: 'lakehouse',
    database: 'mysql_sync_sample',
    table: 'collector',
    path: 'mysql_sync_sample.collector',
    sourceName: 'ods-mysql-sample-sync-collector-cdc',
    sourceModeLabel: 'CDC YAML 入湖',
    latestWriteAt: shiftNow(2 * 60 * 1000),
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
        updatedAt: shiftNow(2 * 60 * 1000)
      }
    ],
    owner: '数据平台',
    domain: 'mysql_sync_sample',
    description: '围绕湖仓表的生产状态、来源任务和基础质量信息。',
    checks: [
      { key: 'freshness', label: '写入新鲜度', value: '刚刚', level: 'healthy', updatedAt: shiftNow(2 * 60 * 1000) },
      { key: 'task', label: '任务状态', value: '观察中', level: 'observing', updatedAt: shiftNow(2 * 60 * 1000) },
      { key: 'partition', label: '分区配置', value: 'dt', level: 'healthy', updatedAt: shiftNow(2 * 60 * 1000) }
    ],
    fields: [
      { name: 'collector_id', type: 'bigint', isPrimaryKey: true },
      { name: 'isp', type: 'string' },
      { name: 'dt', type: 'date', isPartitionKey: true }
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
    latestWriteAt: shiftNow(8 * 60 * 1000),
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
        updatedAt: shiftNow(8 * 60 * 1000)
      }
    ],
    owner: '增长数据组',
    domain: 'mysql_sync_sample',
    description: '围绕湖仓表的生产状态、来源任务和基础质量信息。',
    checks: [
      { key: 'freshness', label: '写入新鲜度', value: '8分钟前', level: 'healthy', updatedAt: shiftNow(8 * 60 * 1000) },
      { key: 'task', label: '任务状态', value: '正常', level: 'healthy', updatedAt: shiftNow(8 * 60 * 1000) },
      { key: 'partition', label: '分区配置', value: '未配置', level: 'observing', updatedAt: shiftNow(8 * 60 * 1000) }
    ],
    fields: [
      { name: 'id', type: 'bigint', isPrimaryKey: true },
      { name: 'group_name', type: 'string' },
      { name: 'updated_at', type: 'timestamp' }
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
    latestWriteAt: shiftNow(5 * 60 * 1000),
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
        updatedAt: shiftNow(5 * 60 * 1000)
      }
    ],
    owner: '网络质量组',
    domain: 'mysql_sync_sample',
    description: '围绕湖仓表的生产状态、来源任务和基础质量信息。',
    checks: [
      { key: 'freshness', label: '写入新鲜度', value: '5分钟前', level: 'healthy', updatedAt: shiftNow(5 * 60 * 1000) },
      { key: 'task', label: '任务状态', value: '观察中', level: 'observing', updatedAt: shiftNow(5 * 60 * 1000) },
      { key: 'partition', label: '分区配置', value: '未分区', level: 'observing', updatedAt: shiftNow(5 * 60 * 1000) }
    ],
    fields: [
      { name: 'collector_id', type: 'bigint', isPrimaryKey: true },
      { name: 'isp_name', type: 'string' },
      { name: 'stat_time', type: 'timestamp' }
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
    latestWriteAt: shiftNow(8 * 60 * 60 * 1000),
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
        updatedAt: shiftNow(8 * 60 * 60 * 1000)
      }
    ],
    owner: '测试环境',
    domain: 'default_database',
    description: '围绕湖仓表的生产状态、来源任务和基础质量信息。',
    checks: [
      { key: 'freshness', label: '写入新鲜度', value: '8小时前', level: 'observing', updatedAt: shiftNow(8 * 60 * 60 * 1000) },
      { key: 'task', label: '任务状态', value: '异常', level: 'error', updatedAt: shiftNow(8 * 60 * 60 * 1000) },
      { key: 'partition', label: '分区配置', value: '未配置', level: 'observing', updatedAt: shiftNow(8 * 60 * 60 * 1000) }
    ],
    fields: [
      { name: 'id', type: 'bigint', isPrimaryKey: true },
      { name: 'name', type: 'string' },
      { name: 'updated_at', type: 'timestamp' }
    ]
  }
]

export function listMockLakehouseAssets(
  query: LakehouseAssetListQuery = {},
  tables: LakehouseAssetTableRef[] = [],
  jobs: SyncJob[] = []
): LakehouseAssetSummary[] {
  const derivedAssets = buildDerivedLakehouseAssets(tables, jobs)
  const source = derivedAssets.length > 0 ? derivedAssets : LOCAL_MOCK_LAKEHOUSE_ASSETS
  const items = source.map((item) => toSummary(item))
  return filterLakehouseAssets(items, query.keyword)
}

export function getMockLakehouseAsset(
  id: string,
  tables: LakehouseAssetTableRef[] = [],
  jobs: SyncJob[] = []
): LakehouseAssetDetail {
  const derivedAssets = buildDerivedLakehouseAssets(tables, jobs)
  const source = derivedAssets.length > 0 ? derivedAssets : LOCAL_MOCK_LAKEHOUSE_ASSETS
  const match = source.find((item) => item.id === id.trim())
  if (!match) {
    throw new Error('湖仓资产不存在')
  }
  return cloneDetail(match)
}

function buildDerivedLakehouseAssets(tables: LakehouseAssetTableRef[], jobs: SyncJob[]) {
  return tables
    .map((table) => {
      const relatedJobs = jobs
        .filter((job) => matchTarget(job, table))
        .sort((left, right) => newestTimestamp(right).localeCompare(newestTimestamp(left)))

      const relatedTasks = relatedJobs.map(toRelatedTask)
      const leadTask = relatedTasks[0]
      const latestWriteAt = relatedJobs.map((job) => newestTimestamp(job)).find(Boolean)
      const quality = deriveQuality(relatedJobs)
      const latestWriteDisplay = formatRelativeTime(latestWriteAt)

      return {
        id: `${table.catalog}.${table.database}.${table.table}`,
        catalog: table.catalog,
        database: table.database,
        table: table.table,
        path: `${table.database}.${table.table}`,
        sourceName: leadTask?.name ?? '未关联任务',
        sourceModeLabel: leadTask?.modeLabel ?? '待补充',
        latestWriteAt,
        latestWriteDisplay,
        rowCountDisplay: '未知',
        sizeDisplay: '未知',
        partitionDisplay: inferPartitionDisplay(table.table),
        quality,
        qualityLabel: qualityLabel(quality),
        relatedTasks,
        owner: '数据平台',
        domain: table.database,
        description: '围绕湖仓表的生产状态、来源任务和基础质量信息。',
        checks: [
          {
            key: 'task-status',
            label: '任务状态',
            value: qualityLabel(quality),
            level: quality,
            updatedAt: latestWriteAt
          },
          {
            key: 'freshness',
            label: '写入新鲜度',
            value: latestWriteDisplay,
            level: quality === 'error' ? 'observing' : 'healthy',
            updatedAt: latestWriteAt
          },
          {
            key: 'partition',
            label: '分区配置',
            value: inferPartitionDisplay(table.table),
            level: inferPartitionDisplay(table.table) === '未配置' ? 'observing' : 'healthy',
            updatedAt: latestWriteAt
          }
        ],
        fields: []
      } satisfies LakehouseAssetDetail
    })
    .sort((left, right) => left.path.localeCompare(right.path))
}

function filterLakehouseAssets(items: LakehouseAssetSummary[], keyword?: string) {
  const text = keyword?.trim().toLowerCase()
  if (!text) {
    return items.map(cloneSummary)
  }
  return items
    .filter((item) =>
      [item.catalog, item.database, item.table, item.path, item.sourceName, item.sourceModeLabel]
        .some((value) => value.toLowerCase().includes(text))
    )
    .map(cloneSummary)
}

function inferPartitionDisplay(tableName: string) {
  if (/(^|_)(dt|day|date)(_|$)/i.test(tableName)) {
    return 'dt'
  }
  return '未配置'
}

function matchTarget(job: SyncJob, table: LakehouseAssetTableRef) {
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
  const statusTone = deriveTaskTone(job)
  return {
    id: job.id,
    name: job.name,
    modeLabel: jobModeLabel(job.jobType, job.syncMode),
    statusLabel: taskStatusLabel(job.status, job.lastRun?.status),
    statusTone,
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
  return runStatus || status
}

function qualityLabel(value: LakehouseAssetQuality) {
  if (value === 'healthy') return '正常'
  if (value === 'observing') return '观察中'
  if (value === 'error') return '异常'
  return '未知'
}

function formatRelativeTime(value?: string) {
  if (!value) return '未知'
  const target = new Date(value).getTime()
  if (Number.isNaN(target)) return value
  const delta = Date.now() - target
  if (delta < 60 * 1000) return '刚刚'
  if (delta < 60 * 60 * 1000) return `${Math.max(1, Math.floor(delta / (60 * 1000)))}分钟前`
  if (delta < 24 * 60 * 60 * 1000) return `${Math.max(1, Math.floor(delta / (60 * 60 * 1000)))}小时前`
  return `${Math.max(1, Math.floor(delta / (24 * 60 * 60 * 1000)))}天前`
}

function shiftNow(delta: number) {
  return new Date(Date.now() - delta).toISOString()
}

function toSummary(detail: LakehouseAssetDetail): LakehouseAssetSummary {
  return cloneSummary(detail)
}

function cloneSummary(item: LakehouseAssetSummary): LakehouseAssetSummary {
  return {
    ...item,
    relatedTasks: item.relatedTasks.map((task) => ({ ...task }))
  }
}

function cloneDetail(item: LakehouseAssetDetail): LakehouseAssetDetail {
  return {
    ...item,
    relatedTasks: item.relatedTasks.map((task) => ({ ...task })),
    checks: item.checks.map((check) => ({ ...check })),
    fields: item.fields.map((field) => ({ ...field }))
  }
}
